package storage_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ExoDeck/exodeck/internal/models"
	"github.com/ExoDeck/exodeck/internal/storage"
)

func makeIsolatedStore(t *testing.T) (*storage.Store, string, string) {
	t.Helper()
	dataDir := t.TempDir()
	configDir := t.TempDir()
	store := storage.New(fstest.MapFS{}, configDir)
	store.SetWorkspaces(map[string]storage.WorkspaceConfig{
		"default": {Path: dataDir},
	}, []string{"default"})
	return store, dataDir, configDir
}

func TestArchiveAndUnarchiveAllPageTypes(t *testing.T) {
	store, dataDir, configDir := makeIsolatedStore(t)

	// 1. Grid page
	if status, msg := store.WritePage("grid-one", models.Page{PageName: "Grid One", Groups: []models.Group{}}, "default"); status != 0 {
		t.Fatalf("WritePage: %d %s", status, msg)
	}
	// 2. Nested Note page
	noteSlug, _, status, msg := store.WriteNotePage("", "# Projects / Note One\n\nBody", "default")
	if status != 0 {
		t.Fatalf("WriteNotePage: %d %s", status, msg)
	}
	// 3. Note page without H1 (fallback name)
	_ = os.WriteFile(filepath.Join(dataDir, "plain-note.md"), []byte("no heading here"), 0o644)
	store.InitCache()

	// 4. Whiteboard page
	wbSlug, _, status, msg := store.WriteWhiteboardPage("", `{"page-name":"Board One","elements":[]}`, "default")
	if status != 0 {
		t.Fatalf("WriteWhiteboardPage: %d %s", status, msg)
	}
	// 5. BPMN page
	bpmnXML := `<?xml version="1.0" encoding="UTF-8"?><bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL"><bpmn:process id="P1" name="Flow One"/></bpmn:definitions>`
	bpmnSlug, _, status, msg := store.WriteBpmnPage("", `{"page-name":"Flow One","bpmn_xml":"`+strings.ReplaceAll(bpmnXML, `"`, `\"`)+`"}`, "default")
	if status != 0 {
		t.Fatalf("WriteBpmnPage: %d %s", status, msg)
	}

	cases := []struct {
		slug             string
		expectedArchived string
		expectedActive   string
	}{
		{"grid-one", ".grid-one.grid", "grid-one.grid"},
		{noteSlug, filepath.ToSlash(filepath.Join("Projects", ".Note One.md")), filepath.ToSlash(filepath.Join("Projects", "Note One.md"))},
		{"plain-note", ".plain-note.md", "plain-note.md"},
		{wbSlug, ".Board One.excalidraw", "Board One.excalidraw"},
		{bpmnSlug, ".Flow One.bpmn", "Flow One.bpmn"},
	}

	for _, tc := range cases {
		meta, st, errMsg := store.SetPageArchived(tc.slug, "default", true)
		if st != 0 {
			t.Fatalf("SetPageArchived(%s, true): %d %s", tc.slug, st, errMsg)
		}
		if !meta.Archived || meta.Slug != tc.slug || meta.FileName != tc.expectedArchived {
			t.Errorf("archived meta for %s = %+v, want FileName=%q Archived=true", tc.slug, meta, tc.expectedArchived)
		}
		if _, err := os.Stat(filepath.Join(dataDir, filepath.FromSlash(tc.expectedArchived))); err != nil {
			t.Errorf("expected archived file on disk at %s: %v", tc.expectedArchived, err)
		}
		if _, err := os.Stat(filepath.Join(dataDir, filepath.FromSlash(tc.expectedActive))); !os.IsNotExist(err) {
			t.Errorf("expected active file %s to be moved", tc.expectedActive)
		}
	}

	// Verify reading archived pages via original slugs still works
	if p, st, _ := store.ReadPage("grid-one", "default"); st != 0 || p.PageName != "Grid One" {
		t.Errorf("ReadPage archived grid-one failed: %d", st)
	}
	if _, st, _ := store.ReadNotePage("plain-note", "default"); st != 0 {
		t.Errorf("ReadNotePage archived plain-note failed: %d", st)
	}
	if _, st, _ := store.ReadWhiteboardPage(wbSlug, "default"); st != 0 {
		t.Errorf("ReadWhiteboardPage archived %s failed: %d", wbSlug, st)
	}
	if _, st, _ := store.ReadBpmnPage(bpmnSlug, "default"); st != 0 {
		t.Errorf("ReadBpmnPage archived %s failed: %d", bpmnSlug, st)
	}

	// Reload in a brand new Store (cold start from disk + index)
	reloaded := storage.New(fstest.MapFS{}, configDir)
	reloaded.SetWorkspaces(map[string]storage.WorkspaceConfig{
		"default": {Path: dataDir},
	}, []string{"default"})

	pages, st, _ := reloaded.ListPages("default")
	if st != 0 || len(pages) != len(cases) {
		t.Fatalf("reloaded ListPages got %d pages (status %d), want %d", len(pages), st, len(cases))
	}
	bySlug := map[string]models.PageMeta{}
	for _, p := range pages {
		bySlug[p.Slug] = p
	}
	for _, tc := range cases {
		p, ok := bySlug[tc.slug]
		if !ok {
			t.Fatalf("reloaded missing slug %q", tc.slug)
		}
		if !p.Archived || p.FileName != tc.expectedArchived {
			t.Errorf("reloaded meta for %s = %+v", tc.slug, p)
		}
	}

	// Unarchive all and verify original filenames and Archived=false
	for _, tc := range cases {
		meta, st, errMsg := reloaded.SetPageArchived(tc.slug, "default", false)
		if st != 0 {
			t.Fatalf("SetPageArchived(%s, false): %d %s", tc.slug, st, errMsg)
		}
		if meta.Archived || meta.Slug != tc.slug || meta.FileName != tc.expectedActive {
			t.Errorf("unarchived meta for %s = %+v, want FileName=%q Archived=false", tc.slug, meta, tc.expectedActive)
		}
		if _, err := os.Stat(filepath.Join(dataDir, filepath.FromSlash(tc.expectedActive))); err != nil {
			t.Errorf("expected unarchived file on disk at %s: %v", tc.expectedActive, err)
		}
	}
}

func TestArchivedPagesPreserveStatusOnEditRenameAndDelete(t *testing.T) {
	store, dataDir, _ := makeIsolatedStore(t)

	// Grid save while archived
	store.WritePage("edit-grid", models.Page{PageName: "Edit Grid", Groups: []models.Group{}}, "default") //nolint:errcheck
	if _, st, _ := store.SetPageArchived("edit-grid", "default", true); st != 0 {
		t.Fatalf("archive grid failed: %d", st)
	}
	if st, msg := store.WritePage("edit-grid", models.Page{
		PageName: "Edit Grid",
		Groups:   []models.Group{{Title: "G", Items: []models.Item{}}},
	}, "default"); st != 0 {
		t.Fatalf("WritePage archived grid failed: %d %s", st, msg)
	}
	if meta, st, _ := store.GetPageMeta("edit-grid", "default"); st != 0 || !meta.Archived || meta.FileName != ".edit-grid.grid" {
		t.Errorf("after grid save meta = %+v (st=%d)", meta, st)
	}

	// Note edit & rename while archived + delete cleanup
	noteSlug, _, _, _ := store.WriteNotePage("", "# Old Archived Note\n\nBody", "default")
	store.SetPageArchived(noteSlug, "default", true) //nolint:errcheck
	mediaDir := filepath.Join(dataDir, noteSlug)
	_ = os.MkdirAll(mediaDir, 0o755)
	_ = os.WriteFile(filepath.Join(mediaDir, "pic.png"), []byte("png"), 0o644)

	newNoteSlug, _, st, msg := store.WriteNotePage(noteSlug, "# New Archived Note\n\n![pic](/api/v1/media/"+noteSlug+"/pic.png)", "default")
	if st != 0 {
		t.Fatalf("WriteNotePage archived rename: %d %s", st, msg)
	}
	if meta, _, _ := store.GetPageMeta(newNoteSlug, "default"); !meta.Archived || meta.FileName != ".New Archived Note.md" {
		t.Errorf("after note rename meta = %+v", meta)
	}
	if st, _ := store.DeleteNotePage(newNoteSlug, "default"); st != 0 {
		t.Errorf("DeleteNotePage archived failed: %d", st)
	}
	if _, err := os.Stat(filepath.Join(dataDir, ".New Archived Note.md")); !os.IsNotExist(err) {
		t.Errorf("expected archived note file deleted")
	}

	// Whiteboard rename while archived
	wbSlug, _, _, _ := store.WriteWhiteboardPage("", `{"page-name":"Old WB"}`, "default")
	store.SetPageArchived(wbSlug, "default", true) //nolint:errcheck
	newWbSlug, _, st, msg := store.WriteWhiteboardPage(wbSlug, `{"page-name":"New WB"}`, "default")
	if st != 0 {
		t.Fatalf("WriteWhiteboardPage archived rename: %d %s", st, msg)
	}
	if meta, _, _ := store.GetPageMeta(newWbSlug, "default"); !meta.Archived || meta.FileName != ".New WB.excalidraw" {
		t.Errorf("after wb rename meta = %+v", meta)
	}

	// BPMN rename while archived
	bpmnXML := `<?xml version="1.0" encoding="UTF-8"?><bpmn:definitions xmlns:bpmn="http://www.omg.org/spec/BPMN/20100524/MODEL"><bpmn:process id="P1" name="Old BPMN"/></bpmn:definitions>`
	bpmnSlug, _, _, _ := store.WriteBpmnPage("", `{"page-name":"Old BPMN","bpmn_xml":"`+strings.ReplaceAll(bpmnXML, `"`, `\"`)+`"}`, "default")
	store.SetPageArchived(bpmnSlug, "default", true) //nolint:errcheck
	newBpmnSlug, _, st, msg := store.WriteBpmnPage(bpmnSlug, `{"page-name":"New BPMN","bpmn_xml":"`+strings.ReplaceAll(bpmnXML, `"`, `\"`)+`"}`, "default")
	if st != 0 {
		t.Fatalf("WriteBpmnPage archived rename: %d %s", st, msg)
	}
	if meta, _, _ := store.GetPageMeta(newBpmnSlug, "default"); !meta.Archived || meta.FileName != ".New BPMN.bpmn" {
		t.Errorf("after bpmn rename meta = %+v", meta)
	}
}

func TestArchivedPagesExcludedFromTasksAndFilteredInSearch(t *testing.T) {
	store, _, _ := makeIsolatedStore(t)

	yesterday := time.Now().UTC().Truncate(24 * time.Hour).Add(-24 * time.Hour).Format("2006-01-02")
	bFalse := false
	url := "https://archived.example.com"

	page := models.Page{
		PageName: "Archived Board",
		Groups: []models.Group{
			{
				Title: "Work",
				Items: []models.Item{
					{Title: "Archived Link", URL: &url},
					{Title: "Archived Task", TaskChecked: &bFalse, TaskDueDate: &yesterday},
				},
			},
		},
	}
	store.WritePage("archived-board", page, "default") //nolint:errcheck

	if len(store.GetDueTasks()) != 1 || len(store.GetAllTasks()) != 1 {
		t.Fatalf("expected tasks before archiving")
	}
	if res := store.SearchItems("archived link"); len(res) != 1 || res[0].Archived {
		t.Fatalf("expected active search result before archiving, got %+v", res)
	}

	// Archive page
	if _, st, _ := store.SetPageArchived("archived-board", "default", true); st != 0 {
		t.Fatalf("SetPageArchived failed: %d", st)
	}

	if due := store.GetDueTasks(); len(due) != 0 {
		t.Errorf("expected 0 due tasks when page archived, got %+v", due)
	}
	if all := store.GetAllTasks(); len(all) != 0 {
		t.Errorf("expected 0 all tasks when page archived, got %+v", all)
	}
	if res := store.SearchItems("archived link"); len(res) != 0 {
		t.Errorf("expected 0 search results by default when page archived, got %+v", res)
	}
	if res := store.SearchItems("archived link", true); len(res) != 1 || !res[0].Archived {
		t.Errorf("expected 1 archived search result with includeArchived=true, got %+v", res)
	}

	// Unarchive restores tasks and default search
	if _, st, _ := store.SetPageArchived("archived-board", "default", false); st != 0 {
		t.Fatalf("unarchive failed: %d", st)
	}
	if len(store.GetDueTasks()) != 1 || len(store.GetAllTasks()) != 1 {
		t.Errorf("expected tasks restored after unarchiving")
	}
	if res := store.SearchItems("archived link"); len(res) != 1 || res[0].Archived {
		t.Errorf("expected non-archived search result after unarchiving, got %+v", res)
	}
}

func TestArchiveErrorsAndNonPageDotfilesIgnored(t *testing.T) {
	dataDir := t.TempDir()
	configDir := t.TempDir()
	docsFS := fstest.MapFS{
		"docs/help.grid": &fstest.MapFile{Data: []byte(`{"page-name":"Help","groups":[]}`)},
	}
	store := storage.New(docsFS, configDir)
	store.SetWorkspaces(map[string]storage.WorkspaceConfig{
		"default": {Path: dataDir},
	}, []string{"default"})

	// Read-only ExoDeck -> 403
	if _, st, _ := store.SetPageArchived("help", "ExoDeck", true); st != 403 {
		t.Errorf("expected 403 for ExoDeck, got %d", st)
	}
	// Missing slug -> 404
	if _, st, _ := store.SetPageArchived("missing", "default", true); st != 404 {
		t.Errorf("expected 404 for missing slug, got %d", st)
	}

	// Collision -> 409
	store.WritePage("dup", models.Page{PageName: "Dup", Groups: []models.Group{}}, "default") //nolint:errcheck
	_ = os.WriteFile(filepath.Join(dataDir, ".dup.grid"), []byte(`{"page-name":"Dup2","groups":[]}`), 0o644)
	if _, st, _ := store.SetPageArchived("dup", "default", true); st != 409 {
		t.Errorf("expected 409 on target file collision, got %d", st)
	}
	_ = os.Remove(filepath.Join(dataDir, ".dup.grid"))

	// Non-page dotfiles and dot-extension-only files remain ignored
	_ = os.WriteFile(filepath.Join(dataDir, ".exodeck_vault.json"), []byte(`{"version":1}`), 0o644)
	_ = os.WriteFile(filepath.Join(dataDir, ".hidden.json"), []byte(`{"page-name":"Hidden"}`), 0o644)
	_ = os.WriteFile(filepath.Join(dataDir, ".grid"), []byte(`{"page-name":"EmptyBase"}`), 0o644)
	_ = os.MkdirAll(filepath.Join(dataDir, ".git"), 0o755)
	_ = os.WriteFile(filepath.Join(dataDir, ".git", "ignored.grid"), []byte(`{"page-name":"GitGrid"}`), 0o644)

	store.InitCache()
	pages, _, _ := store.ListPages("default")
	if len(pages) != 1 || pages[0].Slug != "dup" {
		t.Errorf("expected only 'dup' page, got %+v", pages)
	}
}
