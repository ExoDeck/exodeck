package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ExoDeck/exodeck/internal/config"
	"github.com/ExoDeck/exodeck/internal/handlers"
	"github.com/ExoDeck/exodeck/internal/mcp"
	"github.com/ExoDeck/exodeck/internal/models"
	"github.com/ExoDeck/exodeck/internal/storage"
	"github.com/ExoDeck/exodeck/internal/updater"
	"github.com/ExoDeck/exodeck/internal/vault"
)

// ResolveConfigDir determines the working directory for configuration, data, and cache.
// If explicit is non-empty (e.g. from -cl / --config-location), it is cleaned and returned.
// Otherwise, it returns ~/.exodeck ($HOME/.exodeck on Unix/macOS, %USERPROFILE%\.exodeck on Windows).
func ResolveConfigDir(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Clean(explicit), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determining user home directory: %w", err)
	}
	return filepath.Join(home, ".exodeck"), nil
}

func main() {
	var configLocation string
	var mcpMode bool
	flag.StringVar(&configLocation, "cl", "", "Directory for config.json, cache, and data/ (defaults to ~/.exodeck or $HOME/.exodeck)")
	flag.StringVar(&configLocation, "config-location", "", "Directory for config.json, cache, and data/ (defaults to ~/.exodeck or $HOME/.exodeck)")
	flag.BoolVar(&mcpMode, "mcp", false, "Run ExoDeck as an MCP server over stdio (stdin/stdout)")
	flag.Parse()

	updater.CleanupOldBinary()

	if flag.NArg() > 0 && flag.Arg(0) == "update" {
		if err := runUpdateCommand(Version, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Update failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if mcpMode {
		log.SetOutput(os.Stderr)
	}

	var err error
	configLocation, err = ResolveConfigDir(configLocation)
	if err != nil {
		log.Fatalf("could not determine configuration directory: %v", err)
	}

	if err := os.MkdirAll(configLocation, 0755); err != nil {
		log.Fatalf("creating configuration directory: %v", err)
	}

	defaultDataDir := filepath.Join(configLocation, "data")
	if err := os.MkdirAll(defaultDataDir, 0755); err != nil {
		log.Fatalf("creating default data directory: %v", err)
	}

	// First-run: create config.json if absent
	if err := config.EnsureDefaults(configLocation); err != nil {
		log.Fatalf("initialising defaults: %v", err)
	}

	// Load configuration
	cfg, err := config.Load(configLocation)
	if err != nil {
		log.Fatalf("loading config: %v", err)
	}

	// Setup logging
	defaultOut := io.Writer(os.Stdout)
	if mcpMode {
		defaultOut = os.Stderr
	}
	logFile := setupLoggerWithOptions(cfg, configLocation, defaultOut, !mcpMode && isColorEnabled(defaultOut))
	if logFile != nil {
		defer func() {
			_ = logFile.Close()
		}()
	}

	// Initialise storage
	locs, order, err := storage.ParseWorkspaces(cfg.Workspaces, defaultDataDir, configLocation)
	if err != nil {
		slog.Error("parsing workspaces", "error", err)
		os.Exit(1)
	}

	store := storage.New(DocsFS, configLocation)
	store.SetWorkspaces(locs, order)

	if mcpMode {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		mcpSrv := mcp.NewServer(store, configLocation, nil, Version)
		if err := mcpSrv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("mcp stdio server error", "error", err)
			os.Exit(1)
		}
		return
	}

	// Build HTTP server
	srv := &handlers.Server{
		Store:      store,
		Vault:      vault.New(time.Duration(cfg.VaultTimeoutMinutes) * time.Minute),
		ConfigDir:  configLocation,
		FrontendFS: FrontendFS,
	}

	router := handlers.NewRouter(srv)
	addr := listenAddr(cfg.Port)

	printBanner(Version)
	slog.Info("ExoDeck listening", "url", fmt.Sprintf("http://localhost:%d", cfg.Port), "addr", addr)

	go checkForUpdatesAsync(Version, updater.NewClient())

	httpSrv := &http.Server{Addr: addr, Handler: router}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	serverErr := make(chan error, 1)
	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		errStr := err.Error()
		if strings.Contains(errStr, "bind") || strings.Contains(errStr, "address already in use") || strings.Contains(errStr, "Only one usage of each socket address") {
			slog.Error(fmt.Sprintf("Port %d is already in use. Another instance of ExoDeck may already be running, or another program is using this port", cfg.Port), "error", err)
			os.Exit(1)
		}
		slog.Error("server error", "error", err)
		os.Exit(1)
	case sig := <-stop:
		slog.Warn("Received signal, shutting down ExoDeck gracefully...", "signal", sig.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("server shutdown error", "error", err)
		}
		slog.Info("ExoDeck stopped.")
	}
}

func listenAddr(port int) string {
	return fmt.Sprintf("127.0.0.1:%d", port)
}

func runUpdateCommand(version string, out io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ctx, timeoutCancel := context.WithTimeout(ctx, 2*time.Minute)
	defer timeoutCancel()

	_, err := updater.NewClient().Update(ctx, version, out)
	return err
}

func checkForUpdatesAsync(version string, client *updater.Client) {
	if !updater.ShouldCheckVersion(version) || client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	res, err := client.CheckLatest(ctx, version)
	if err != nil {
		slog.Debug("startup update check failed", "error", err)
		return
	}
	if res.UpdateAvailable {
		slog.Info("A new version of ExoDeck is available — run 'xd update' to upgrade",
			"current", "v"+strings.TrimPrefix(version, "v"),
			"latest", res.LatestTag,
			"url", res.ReleaseURL,
		)
	}
}

func printBanner(version string) {
	printBannerTo(os.Stdout, version, isColorEnabled(os.Stdout))
}

func setupLogger(cfg models.ConfigModel, configDir string) *os.File {
	return setupLoggerWithDefault(cfg, configDir, os.Stdout)
}

func setupLoggerWithDefault(cfg models.ConfigModel, configDir string, defaultOut io.Writer) *os.File {
	return setupLoggerWithOptions(cfg, configDir, defaultOut, isColorEnabled(defaultOut))
}

func setupLoggerWithOptions(cfg models.ConfigModel, configDir string, defaultOut io.Writer, enableColor bool) *os.File {
	var level slog.Level
	switch strings.ToLower(cfg.LogLevel) {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{
		Level: level,
	}

	var consoleHandler slog.Handler
	if enableColor {
		consoleHandler = newColorConsoleHandler(defaultOut, level)
	} else {
		consoleHandler = slog.NewTextHandler(defaultOut, opts)
	}

	handler := consoleHandler
	var logFile *os.File

	if cfg.LogFile != "" {
		logPath := cfg.LogFile
		if !filepath.IsAbs(logPath) {
			logPath = filepath.Join(configDir, logPath)
		}
		if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
			log.Fatalf("error creating log directory: %v", err)
		}
		f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			log.Fatalf("error opening log file %s: %v", logPath, err)
		}
		logFile = f
		fileHandler := slog.NewTextHandler(f, opts)
		handler = newMultiHandler(consoleHandler, fileHandler)
	}

	logger := slog.New(handler)
	slog.SetDefault(logger)
	slog.Debug("Logger initialized", "level", cfg.LogLevel)
	return logFile
}
