package storage_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ExoDeck/exodeck/internal/models"
	"github.com/ExoDeck/exodeck/internal/storage"
)

func TestStartpageAllTypesPersistenceAndFallback(t *testing.T) {
	store, dataDir, configDir := makeIsolatedStore(t)

	// Create pages of all 4 types including a nested page
	if st, msg := store.WritePage("z-grid", models.Page{PageName: "Z Grid", Groups: []models.Group{}}, "default"); st != 0 {
		t.Fatalf("WritePage: %d %s", st, msg)
	}
	noteSlug, _, st, msg := store.WriteNotePage("", "# Folder / Nested Note\n\nBody", "default")
	if st != 0 {
		t.Fatalf("WriteNotePage: %d %s", st, msg)
	}
	wbSlug, _, st, msg := store.WriteWhiteboardPage("", `{"page-name":"Board One","elements":[]}`, "default")
	if st != 0 {
		t.Fatalf("WriteWhiteboardPage: %d %s", st, msg)
	}
	bpmnXML := `<?xml version="1.0" encoding="UTF-8"?><bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL"><bpmn:process id="P1" name="Flow One"/></bpmn:definitions>`
	bpmnSlug, _, st, msg := store.WriteBpmnPage("", `{"page-name":"Flow One","bpmn_xml":"`+strings.ReplaceAll(bpmnXML, `"`, `\"`)+`"}`, "default")
	if st != 0 {
		t.Fatalf("WriteBpmnPage: %d %s", st, msg)
	}

	// Initially no startpage
	if got, code, _ := store.GetStartpage("default"); code != 0 || got != "" {
		t.Fatalf("expected empty initial startpage, got %q (code=%d)", got, code)
	}

	manifestPath := filepath.Join(dataDir, ".exodeck.json")

	// Set and verify each page type as startpage
	for _, slug := range []string{"z-grid", noteSlug, wbSlug, bpmnSlug} {
		meta, code, errMsg := store.SetStartpage(slug, "default")
		if code != 0 {
			t.Fatalf("SetStartpage(%s): %d %s", slug, code, errMsg)
		}
		if !meta.Startpage || meta.Slug != slug {
			t.Errorf("SetStartpage(%s) meta = %+v", slug, meta)
		}
		if got, _, _ := store.GetStartpage("default"); got != slug {
			t.Errorf("GetStartpage() = %q, want %q", got, slug)
		}

		data, err := os.ReadFile(manifestPath)
		if err != nil {
			t.Fatalf("expected .exodeck.json to exist: %v", err)
		}
		if !strings.Contains(string(data), `"`+slug+`"`) {
			t.Errorf(".exodeck.json = %s, expected slug %q", string(data), slug)
		}

		// Verify only this slug has Startpage=true in ListPages (and .exodeck.json is not listed as a page)
		pages, _, _ := store.ListPages("default")
		if len(pages) != 4 {
			t.Fatalf("ListPages expected 4 pages, got %d", len(pages))
		}
		for _, p := range pages {
			want := p.Slug == slug
			if p.Startpage != want {
				t.Errorf("page %s Startpage=%v, want %v", p.Slug, p.Startpage, want)
			}
		}
	}

	// Cold restart of Store loads .exodeck.json from disk
	reloaded := storage.New(fstest.MapFS{}, configDir)
	reloaded.SetWorkspaces(map[string]storage.WorkspaceConfig{
		"default": {Path: dataDir},
	}, []string{"default"})

	if got, _, _ := reloaded.GetStartpage("default"); got != bpmnSlug {
		t.Errorf("reloaded GetStartpage = %q, want %q", got, bpmnSlug)
	}
	if meta, code, _ := reloaded.GetPageMeta(bpmnSlug, "default"); code != 0 || !meta.Startpage {
		t.Errorf("reloaded GetPageMeta(%s) = %+v (code=%d)", bpmnSlug, meta, code)
	}

	// Simulate git pull updating .exodeck.json externally
	if err := os.WriteFile(manifestPath, []byte("{\n  \"startpage\": \"z-grid\"\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded.ReloadCacheForWorkspace("default")
	if got, _, _ := reloaded.GetStartpage("default"); got != "z-grid" {
		t.Errorf("after ReloadCacheForWorkspace GetStartpage = %q, want z-grid", got)
	}

	// Clear startpage removes .exodeck.json
	if _, code, errMsg := reloaded.SetStartpage("", "default"); code != 0 {
		t.Fatalf("clear SetStartpage: %d %s", code, errMsg)
	}
	if _, err := os.Stat(manifestPath); !os.IsNotExist(err) {
		t.Errorf("expected .exodeck.json to be removed when empty, err=%v", err)
	}
	if got, _, _ := reloaded.GetStartpage("default"); got != "" {
		t.Errorf("expected empty startpage after clear, got %q", got)
	}

	// Missing slug or malformed JSON falls back gracefully without failing ListPages
	if err := os.WriteFile(manifestPath, []byte(`{"startpage":"non-existent"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded.ReloadCacheForWorkspace("default")
	pages, code, _ := reloaded.ListPages("default")
	if code != 0 || len(pages) != 4 {
		t.Fatalf("ListPages with missing slug failed: %d (len=%d)", code, len(pages))
	}
	for _, p := range pages {
		if p.Startpage {
			t.Errorf("expected no Startpage when manifest points to missing slug, got %s", p.Slug)
		}
	}

	if err := os.WriteFile(manifestPath, []byte(`{malformed json`), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded.ReloadCacheForWorkspace("default")
	if got, _, _ := reloaded.GetStartpage("default"); got != "" {
		t.Errorf("expected empty startpage on malformed manifest, got %q", got)
	}
}

func TestStartpageLifecycleOnRenameArchiveHideAndDelete(t *testing.T) {
	store, dataDir, _ := makeIsolatedStore(t)
	manifestPath := filepath.Join(dataDir, ".exodeck.json")

	// 1. Note rename preserves startpage; delete clears it
	noteSlug, _, _, _ := store.WriteNotePage("", "# Alpha Note\n\nBody", "default")
	if _, code, _ := store.SetStartpage(noteSlug, "default"); code != 0 {
		t.Fatalf("SetStartpage note failed: %d", code)
	}
	newNoteSlug, _, st, msg := store.WriteNotePage(noteSlug, "# Beta Note\n\nBody", "default")
	if st != 0 {
		t.Fatalf("WriteNotePage rename failed: %d %s", st, msg)
	}
	if got, _, _ := store.GetStartpage("default"); got != newNoteSlug {
		t.Errorf("note rename: startpage = %q, want %q", got, newNoteSlug)
	}
	if st, msg := store.DeleteNotePage(newNoteSlug, "default"); st != 0 {
		t.Fatalf("DeleteNotePage failed: %d %s", st, msg)
	}
	if got, _, _ := store.GetStartpage("default"); got != "" {
		t.Errorf("note delete: expected empty startpage, got %q", got)
	}

	// 2. Whiteboard rename preserves startpage; delete clears it
	wbSlug, _, _, _ := store.WriteWhiteboardPage("", `{"page-name":"Old WB"}`, "default")
	store.SetStartpage(wbSlug, "default") //nolint:errcheck
	newWbSlug, _, st, _ := store.WriteWhiteboardPage(wbSlug, `{"page-name":"New WB"}`, "default")
	if st != 0 {
		t.Fatalf("WriteWhiteboardPage rename failed: %d", st)
	}
	if got, _, _ := store.GetStartpage("default"); got != newWbSlug {
		t.Errorf("wb rename: startpage = %q, want %q", got, newWbSlug)
	}
	store.DeleteWhiteboardPage(newWbSlug, "default") //nolint:errcheck
	if got, _, _ := store.GetStartpage("default"); got != "" {
		t.Errorf("wb delete: expected empty startpage, got %q", got)
	}

	// 3. BPMN rename preserves startpage; delete clears it
	bpmnXML := `<?xml version="1.0" encoding="UTF-8"?><bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL"><bpmn:process id="P1" name="Old BPMN"/></bpmn:definitions>`
	bpmnSlug, _, _, _ := store.WriteBpmnPage("", `{"page-name":"Old BPMN","bpmn_xml":"`+strings.ReplaceAll(bpmnXML, `"`, `\"`)+`"}`, "default")
	store.SetStartpage(bpmnSlug, "default") //nolint:errcheck
	newBpmnSlug, _, st, _ := store.WriteBpmnPage(bpmnSlug, `{"page-name":"New BPMN","bpmn_xml":"`+strings.ReplaceAll(bpmnXML, `"`, `\"`)+`"}`, "default")
	if st != 0 {
		t.Fatalf("WriteBpmnPage rename failed: %d", st)
	}
	if got, _, _ := store.GetStartpage("default"); got != newBpmnSlug {
		t.Errorf("bpmn rename: startpage = %q, want %q", got, newBpmnSlug)
	}
	store.DeleteBpmnPage(newBpmnSlug, "default") //nolint:errcheck
	if got, _, _ := store.GetStartpage("default"); got != "" {
		t.Errorf("bpmn delete: expected empty startpage, got %q", got)
	}

	// 4. Grid page archive, hide, and delete all clear startpage
	store.WritePage("g-test", models.Page{PageName: "G Test", Groups: []models.Group{}}, "default") //nolint:errcheck
	store.SetStartpage("g-test", "default")                                                        //nolint:errcheck
	if meta, code, _ := store.SetPageArchived("g-test", "default", true); code != 0 || meta.Startpage {
		t.Errorf("expected Startpage=false after archiving, got %+v (code=%d)", meta, code)
	}
	if got, _, _ := store.GetStartpage("default"); got != "" {
		t.Errorf("archive: expected empty startpage, got %q", got)
	}

	store.SetPageArchived("g-test", "default", false) //nolint:errcheck
	store.SetStartpage("g-test", "default")           //nolint:errcheck
	if st, _ := store.WritePage("g-test", models.Page{PageName: "G Test", Hidden: true, Groups: []models.Group{}}, "default"); st != 0 {
		t.Fatalf("WritePage hidden failed: %d", st)
	}
	if got, _, _ := store.GetStartpage("default"); got != "" {
		t.Errorf("hide grid: expected empty startpage, got %q", got)
	}

	store.WritePage("g-test", models.Page{PageName: "G Test", Hidden: false, Groups: []models.Group{}}, "default") //nolint:errcheck
	store.SetStartpage("g-test", "default")                                                                      //nolint:errcheck
	store.DeletePage("g-test", "default")                                                                        //nolint:errcheck
	if _, err := os.Stat(manifestPath); !os.IsNotExist(err) {
		t.Errorf("expected manifest removed after deleting grid startpage")
	}
}

func TestStartpageErrorCases(t *testing.T) {
	dataDir := t.TempDir()
	configDir := t.TempDir()
	docsFS := fstest.MapFS{
		"docs/help.grid": &fstest.MapFile{Data: []byte(`{"page-name":"Help","groups":[]}`)},
	}
	store := storage.New(docsFS, configDir)
	store.SetWorkspaces(map[string]storage.WorkspaceConfig{
		"default": {Path: dataDir},
	}, []string{"default"})

	store.WritePage("active", models.Page{PageName: "Active", Groups: []models.Group{}}, "default")     //nolint:errcheck
	store.WritePage("hidden-p", models.Page{PageName: "Hidden P", Hidden: true}, "default")             //nolint:errcheck
	store.WritePage("archived-p", models.Page{PageName: "Archived P"}, "default")                       //nolint:errcheck
	store.SetPageArchived("archived-p", "default", true)                                                //nolint:errcheck

	if _, code, _ := store.SetStartpage("help", "ExoDeck"); code != 403 {
		t.Errorf("expected 403 for ExoDeck, got %d", code)
	}
	if _, code, _ := store.SetStartpage("missing", "default"); code != 404 {
		t.Errorf("expected 404 for missing page, got %d", code)
	}
	if _, code, _ := store.SetStartpage("hidden-p", "default"); code != 400 {
		t.Errorf("expected 400 for hidden page, got %d", code)
	}
	if _, code, _ := store.SetStartpage("archived-p", "default"); code != 400 {
		t.Errorf("expected 400 for archived page, got %d", code)
	}
}

func TestDocsWorkspaceManifestStartpageReadOnly(t *testing.T) {
	docsFS := fstest.MapFS{
		"docs/.exodeck.json": &fstest.MapFile{Data: []byte(`{"startpage":"help"}`)},
		"docs/about.md":      &fstest.MapFile{Data: []byte("# About\n\nAlphabetically first")},
		"docs/help.grid":     &fstest.MapFile{Data: []byte(`{"page-name":"Help","groups":[]}`)},
	}
	store := storage.New(docsFS, t.TempDir())
	store.InitCache()

	if got, code, _ := store.GetStartpage("ExoDeck"); code != 0 || got != "help" {
		t.Fatalf("GetStartpage(ExoDeck) = %q (code=%d), want %q", got, code, "help")
	}
	pages, code, _ := store.ListPages("ExoDeck")
	if code != 0 || len(pages) != 2 {
		t.Fatalf("ListPages(ExoDeck) got %d pages (code=%d)", len(pages), code)
	}
	for _, p := range pages {
		if (p.Slug == "help") != p.Startpage {
			t.Errorf("page %s Startpage=%v", p.Slug, p.Startpage)
		}
	}
	if _, code, _ := store.SetStartpage("about", "ExoDeck"); code != 403 {
		t.Errorf("expected 403 when mutating read-only ExoDeck startpage, got %d", code)
	}
}
