package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ExoDeck/exodeck/internal/models"
)

var ansiEscapePattern = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func stripANSI(s string) string {
	return ansiEscapePattern.ReplaceAllString(s, "")
}

func TestFormatBanner(t *testing.T) {
	plain := formatBanner("1.2.3", false)
	if strings.Contains(plain, "\x1b") {
		t.Fatalf("plain banner should not contain ANSI escape codes, got %q", plain)
	}
	for _, want := range []string{"ExoDeck - Version 1.2.3", "+", "#", "*"} {
		if !strings.Contains(plain, want) {
			t.Errorf("plain banner missing %q", want)
		}
	}

	colored := formatBanner("1.2.3", true)
	for _, wantCode := range []string{ansiCyan, ansiIndigo, ansiLightIndigo, ansiReset} {
		if !strings.Contains(colored, wantCode) {
			t.Errorf("colored banner missing ANSI code %q", wantCode)
		}
	}

	if got := stripANSI(colored); got != plain {
		t.Errorf("stripANSI(colored) != plain\ngot:  %q\nwant: %q", got, plain)
	}

	var buf bytes.Buffer
	printBannerTo(&buf, "1.2.3", false)
	if buf.String() != plain {
		t.Errorf("printBannerTo output = %q, want %q", buf.String(), plain)
	}
}

func TestColorConsoleHandler(t *testing.T) {
	var buf bytes.Buffer
	base := newColorConsoleHandler(&buf, slog.LevelDebug)

	if base.Enabled(context.Background(), slog.LevelDebug-1) {
		t.Errorf("expected level below Debug to be disabled")
	}
	if !base.Enabled(context.Background(), slog.LevelDebug) {
		t.Errorf("expected Debug level to be enabled")
	}

	infoOnly := newColorConsoleHandler(&buf, slog.LevelInfo)
	if infoOnly.Enabled(context.Background(), slog.LevelDebug) {
		t.Errorf("expected Debug level to be disabled when min level is Info")
	}

	logger := slog.New(base).
		With(slog.String("component", "http")).
		WithGroup("server")

	logger.Debug("starting up", slog.String("note", "hello world"))
	logger.Info("ExoDeck listening", slog.String("url", "http://localhost:8000"), slog.Int("port", 8000))
	logger.Warn("slow response", slog.String("status", "degraded"))
	logger.Error("listen failed", slog.Any("error", errors.New("port busy")))

	out := buf.String()
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 log lines, got %d:\n%s", len(lines), out)
	}

	// DEBUG line: gray level, grouped key, quoted string with spaces
	if !strings.Contains(lines[0], ansiGray+"DEBUG"+ansiReset) {
		t.Errorf("DEBUG line missing colored level: %q", lines[0])
	}
	if !strings.Contains(lines[0], ansiLightIndigo+"component"+ansiGray+"=") {
		t.Errorf("DEBUG line missing pre-attached attr: %q", lines[0])
	}
	if !strings.Contains(lines[0], ansiLightIndigo+"server.note"+ansiGray+"="+ansiReset+`"hello world"`) {
		t.Errorf("DEBUG line missing grouped/quoted attr: %q", lines[0])
	}

	// INFO line: bold green level, cyan URL, grouped port
	if !strings.Contains(lines[1], ansiBold+ansiGreen+"INFO "+ansiReset) {
		t.Errorf("INFO line missing colored level: %q", lines[1])
	}
	if !strings.Contains(lines[1], ansiLightIndigo+"server.url"+ansiGray+"="+ansiCyan+"http://localhost:8000"+ansiReset) {
		t.Errorf("INFO line missing cyan URL: %q", lines[1])
	}
	if !strings.Contains(lines[1], ansiLightIndigo+"server.port"+ansiGray+"="+ansiReset+"8000") {
		t.Errorf("INFO line missing grouped port: %q", lines[1])
	}

	// WARN line: bold yellow level & yellow message
	if !strings.Contains(lines[2], ansiBold+ansiYellow+"WARN "+ansiReset) || !strings.Contains(lines[2], ansiYellow+"slow response"+ansiReset) {
		t.Errorf("WARN line missing yellow styling: %q", lines[2])
	}

	// ERROR line: bold red level, red message, red error attr
	if !strings.Contains(lines[3], ansiBold+ansiRed+"ERROR"+ansiReset) || !strings.Contains(lines[3], ansiRed+"listen failed"+ansiReset) {
		t.Errorf("ERROR line missing red styling: %q", lines[3])
	}
	if !strings.Contains(lines[3], ansiLightIndigo+"server.error"+ansiGray+"="+ansiRed+`"port busy"`+ansiReset) {
		t.Errorf("ERROR line missing red error attr: %q", lines[3])
	}
}

func TestSetupLoggerWithOptions_FileHasNoANSI(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() {
		slog.SetDefault(prev)
	})

	configDir := t.TempDir()
	logPath := filepath.Join(configDir, "exodeck.log")
	var consoleBuf bytes.Buffer

	f := setupLoggerWithOptions(models.ConfigModel{
		LogLevel: "info",
		LogFile:  logPath,
	}, configDir, &consoleBuf, true)
	if f == nil {
		t.Fatalf("expected non-nil log file")
	}

	slog.Info("server started", "url", "http://localhost:8000")
	slog.Warn("cache miss", "key", "abc")
	slog.Error("failed", "error", "boom")

	if err := f.Close(); err != nil {
		t.Fatalf("closing log file: %v", err)
	}

	consoleOut := consoleBuf.String()
	if !strings.Contains(consoleOut, "\x1b[") {
		t.Errorf("expected console output to contain ANSI codes, got %q", consoleOut)
	}
	if !strings.Contains(stripANSI(consoleOut), "server started") {
		t.Errorf("console output missing message, got %q", consoleOut)
	}

	fileBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	fileOut := string(fileBytes)
	if strings.Contains(fileOut, "\x1b[") {
		t.Errorf("log file must not contain ANSI escape sequences, got %q", fileOut)
	}
	for _, want := range []string{"server started", "cache miss", "failed"} {
		if !strings.Contains(fileOut, want) {
			t.Errorf("log file missing %q; content:\n%s", want, fileOut)
		}
	}
}

func TestIsColorEnabled_NoColorAndNonFile(t *testing.T) {
	var buf bytes.Buffer
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("FORCE_COLOR", "1")
	if isColorEnabled(&buf) {
		t.Errorf("expected non-*os.File writer to disable color even with FORCE_COLOR=1")
	}

	if !isColorEnabled(os.Stdout) {
		t.Errorf("expected FORCE_COLOR=1 to enable color for os.Stdout")
	}

	tmpFile, err := os.CreateTemp(t.TempDir(), "non-tty-*")
	if err != nil {
		t.Fatalf("CreateTemp: %v", err)
	}
	t.Cleanup(func() {
		_ = tmpFile.Close()
	})

	if !isColorEnabled(tmpFile) {
		t.Errorf("expected FORCE_COLOR=1 to enable color for *os.File")
	}

	t.Setenv("FORCE_COLOR", "0")
	if isColorEnabled(tmpFile) {
		t.Errorf("expected FORCE_COLOR=0 not to force color for non-TTY file")
	}

	t.Setenv("FORCE_COLOR", "1")
	t.Setenv("NO_COLOR", "1")
	if isColorEnabled(os.Stdout) {
		t.Errorf("expected NO_COLOR=1 to override FORCE_COLOR=1 and disable color")
	}

	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	if isColorEnabled(os.Stdout) {
		t.Errorf("expected TERM=dumb to disable color")
	}
}
