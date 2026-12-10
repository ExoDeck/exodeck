package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ExoDeck/exodeck/internal/models"
	"github.com/ExoDeck/exodeck/internal/storage"
	"github.com/ExoDeck/exodeck/internal/updater"
)

func TestPrintBanner(t *testing.T) {
	printBanner("1.2.3")
}

func TestListenAddr(t *testing.T) {
	if got := listenAddr(8000); got != "127.0.0.1:8000" {
		t.Errorf("listenAddr(8000) = %q, want %q", got, "127.0.0.1:8000")
	}
}

func TestResolveConfigDir(t *testing.T) {
	// Explicit path should be cleaned and returned as-is
	customDir := filepath.Join("custom", "config", "path")
	resolved, err := ResolveConfigDir(customDir)
	if err != nil {
		t.Fatalf("ResolveConfigDir(customDir): %v", err)
	}
	if resolved != filepath.Clean(customDir) {
		t.Errorf("ResolveConfigDir got %q, want %q", resolved, filepath.Clean(customDir))
	}

	// Empty string should default to ~/.exodeck
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	defaultDir, err := ResolveConfigDir("")
	if err != nil {
		t.Fatalf("ResolveConfigDir(\"\"): %v", err)
	}
	wantDefault := filepath.Join(home, ".exodeck")
	if defaultDir != wantDefault {
		t.Errorf("ResolveConfigDir(\"\") got %q, want %q", defaultDir, wantDefault)
	}
}

func TestSetupLogger(t *testing.T) {
	configDir := t.TempDir()

	// Console logger with various levels
	levels := []string{"debug", "info", "warn", "error", "unknown"}
	for _, lvl := range levels {
		f := setupLogger(models.ConfigModel{LogLevel: lvl}, configDir)
		if f != nil {
			t.Errorf("expected nil file for console logger")
		}
	}

	// Absolute log file path
	absLogPath := filepath.Join(configDir, "abs_test.log")
	f := setupLogger(models.ConfigModel{LogLevel: "debug", LogFile: absLogPath}, configDir)
	if f == nil {
		t.Fatalf("expected non-nil file for absolute log file")
	}
	_ = f.Close()

	// Relative log file path (should resolve inside configDir)
	relLogFile := filepath.Join("logs", "rel_test.log")
	fRel := setupLogger(models.ConfigModel{LogLevel: "info", LogFile: relLogFile}, configDir)
	if fRel == nil {
		t.Fatalf("expected non-nil file for relative log file")
	}
	_ = fRel.Close()

	expectedPath := filepath.Join(configDir, relLogFile)
	if _, err := os.Stat(expectedPath); err != nil {
		t.Errorf("expected relative log file at %s: %v", expectedPath, err)
	}
}

func TestEmbeddedHelpGrid(t *testing.T) {
	var foundHelpGrid bool
	var foundManifest bool
	mdFiles := map[string]string{}
	err := fs.WalkDir(DocsFS, "docs", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		switch {
		case p == "docs/help.grid":
			foundHelpGrid = true
		case p == "docs/.exodeck.json":
			foundManifest = true
		case strings.EqualFold(filepath.Ext(d.Name()), ".md"):
			content, readErr := fs.ReadFile(DocsFS, p)
			if readErr != nil {
				return readErr
			}
			mdFiles[p] = string(content)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir(DocsFS, docs): %v", err)
	}
	if !foundHelpGrid {
		t.Fatalf("expected docs/help.grid in embedded DocsFS")
	}
	if !foundManifest {
		t.Fatalf("expected docs/.exodeck.json in embedded DocsFS")
	}
	if len(mdFiles) != 9 {
		t.Fatalf("expected 9 embedded help markdown files, got %d", len(mdFiles))
	}

	rawManifest, err := fs.ReadFile(DocsFS, "docs/.exodeck.json")
	if err != nil {
		t.Fatalf("fs.ReadFile(DocsFS, docs/.exodeck.json): %v", err)
	}
	var manifest storage.WorkspaceManifest
	if err := json.Unmarshal(rawManifest, &manifest); err != nil {
		t.Fatalf("json.Unmarshal(.exodeck.json): %v", err)
	}
	if manifest.Startpage != "help" {
		t.Errorf("manifest.Startpage = %q, want %q", manifest.Startpage, "help")
	}

	raw, err := fs.ReadFile(DocsFS, "docs/help.grid")
	if err != nil {
		t.Fatalf("fs.ReadFile(DocsFS, docs/help.grid): %v", err)
	}

	var page models.Page
	if err := json.Unmarshal(raw, &page); err != nil {
		t.Fatalf("json.Unmarshal(help.grid): %v", err)
	}
	if page.PageName != "Help" {
		t.Errorf("page.PageName = %q, want %q", page.PageName, "Help")
	}
	if len(page.Groups) != 4 {
		t.Fatalf("len(page.Groups) = %d, want 4", len(page.Groups))
	}
	if page.Groups[0].Title != "Welcome" || page.Groups[0].Type == nil || *page.Groups[0].Type != "sticky" {
		t.Errorf("expected first group to be sticky note titled Welcome, got %+v", page.Groups[0])
	}

	// Verify every embedded markdown note is valid UTF-8, has an H1, and has no dangling .md) links.
	noteSlugs := map[string]bool{}
	for p, content := range mdFiles {
		if !utf8.ValidString(content) || len(strings.TrimSpace(content)) == 0 {
			t.Errorf("markdown file %s is empty or invalid UTF-8", p)
			continue
		}
		h1 := storage.ExtractH1(content)
		if h1 == "" {
			t.Errorf("markdown file %s missing # H1 heading", p)
			continue
		}
		if strings.Contains(content, ".md)") {
			t.Errorf("markdown file %s contains dangling .md) link", p)
		}
		noteSlugs[storage.Slugify(h1)] = true
	}

	// Verify all 9 items in help.grid are internal links pointing to the extracted markdown notes.
	linkItems := 0
	for _, grp := range page.Groups[1:] {
		for _, item := range grp.Items {
			if item.Text != nil {
				t.Errorf("group %q item %q unexpectedly still has inline text", grp.Title, item.Title)
			}
			if item.URL == nil || !strings.HasPrefix(*item.URL, "/") {
				t.Errorf("group %q item %q expected internal URL starting with '/', got %v", grp.Title, item.Title, item.URL)
				continue
			}
			targetSlug := strings.TrimPrefix(*item.URL, "/")
			if !noteSlugs[targetSlug] {
				t.Errorf("group %q item %q links to %q which does not match any embedded doc note", grp.Title, item.Title, targetSlug)
			}
			linkItems++
		}
	}
	if linkItems != 9 {
		t.Errorf("total help link items = %d, want 9", linkItems)
	}

	// Verify Store loads DocsFS with help as the ExoDeck workspace startpage.
	store := storage.New(DocsFS, t.TempDir())
	store.InitCache()
	if got, code, _ := store.GetStartpage("ExoDeck"); code != 0 || got != "help" {
		t.Errorf("Store.GetStartpage(ExoDeck) = %q (code=%d), want %q", got, code, "help")
	}
	pages, code, _ := store.ListPages("ExoDeck")
	if code != 0 || len(pages) != 10 {
		t.Fatalf("Store.ListPages(ExoDeck) len=%d (code=%d), want 10", len(pages), code)
	}
	for _, p := range pages {
		wantStart := p.Slug == "help"
		if p.Startpage != wantStart {
			t.Errorf("ExoDeck page %s Startpage=%v, want %v", p.Slug, p.Startpage, wantStart)
		}
	}
}

func TestFrontendPWAManifestAndIcons(t *testing.T) {
	manifestRaw, err := fs.ReadFile(FrontendFS, "frontend/manifest.json")
	if err != nil {
		t.Fatalf("fs.ReadFile(frontend/manifest.json): %v", err)
	}

	var manifest struct {
		Name     string `json:"name"`
		StartURL string `json:"start_url"`
		Display  string `json:"display"`
		Icons    []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("json.Unmarshal(frontend/manifest.json): %v", err)
	}
	if manifest.Name == "" || manifest.StartURL == "" || manifest.Display != "standalone" {
		t.Errorf("unexpected manifest fields: %+v", manifest)
	}
	if len(manifest.Icons) == 0 {
		t.Fatal("manifest.json has no icons")
	}
	for _, icon := range manifest.Icons {
		data, err := fs.ReadFile(FrontendFS, "frontend/"+icon.Src)
		if err != nil {
			t.Errorf("missing embedded icon %q: %v", icon.Src, err)
			continue
		}
		if len(data) == 0 {
			t.Errorf("embedded icon %q is empty", icon.Src)
		}
	}

	indexHTML, err := fs.ReadFile(FrontendFS, "frontend/index.html")
	if err != nil {
		t.Fatalf("fs.ReadFile(frontend/index.html): %v", err)
	}
	if !strings.Contains(string(indexHTML), `href="manifest.json"`) {
		t.Errorf("frontend/index.html does not link manifest.json")
	}
}

func TestCheckForUpdatesAsync(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(updater.Release{
			TagName: "v9.9.9",
			HTMLURL: "https://github.com/ExoDeck/exodeck/releases/tag/v9.9.9",
		})
	}))
	defer srv.Close()

	client := updater.NewClient()
	client.APIBaseURL = srv.URL

	// Should complete cleanly without panicking for both dev and release versions.
	checkForUpdatesAsync("dev", client)
	checkForUpdatesAsync("1.6.5", client)
	checkForUpdatesAsync("1.6.5", nil)
}
