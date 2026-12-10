package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/ExoDeck/exodeck/internal/models"
)

const manifestFileName = ".exodeck.json"

// WorkspaceManifest holds workspace-level metadata persisted in <workspaceRoot>/.exodeck.json.
type WorkspaceManifest struct {
	Startpage string `json:"startpage,omitempty"`
}

func manifestFilePath(workspacePath string) string {
	return filepath.Join(workspacePath, manifestFileName)
}

func readWorkspaceManifest(workspacePath string) WorkspaceManifest {
	if workspacePath == "" {
		return WorkspaceManifest{}
	}
	data, err := os.ReadFile(manifestFilePath(workspacePath))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("reading workspace manifest", "path", manifestFilePath(workspacePath), "error", err)
		}
		return WorkspaceManifest{}
	}
	var m WorkspaceManifest
	if err := json.Unmarshal(data, &m); err != nil {
		slog.Warn("parsing workspace manifest", "path", manifestFilePath(workspacePath), "error", err)
		return WorkspaceManifest{}
	}
	m.Startpage = strings.TrimSpace(m.Startpage)
	return m
}

func writeWorkspaceManifest(workspacePath string, m WorkspaceManifest) error {
	path := manifestFilePath(workspacePath)
	m.Startpage = strings.TrimSpace(m.Startpage)
	if m == (WorkspaceManifest{}) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("removing workspace manifest: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(workspacePath, 0o755); err != nil {
		return fmt.Errorf("creating workspace dir: %w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshalling workspace manifest: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("writing workspace manifest: %w", err)
	}
	return nil
}

func readWorkspaceManifestFromFS(fsys fs.FS, filePath string) WorkspaceManifest {
	if fsys == nil {
		return WorkspaceManifest{}
	}
	data, err := fs.ReadFile(fsys, filePath)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("reading embedded workspace manifest", "path", filePath, "error", err)
		}
		return WorkspaceManifest{}
	}
	var m WorkspaceManifest
	if err := json.Unmarshal(data, &m); err != nil {
		slog.Warn("parsing embedded workspace manifest", "path", filePath, "error", err)
		return WorkspaceManifest{}
	}
	m.Startpage = strings.TrimSpace(m.Startpage)
	return m
}

func (s *Store) loadDocsManifestLocked() {
	m := readWorkspaceManifestFromFS(s.docsFS, "docs/"+manifestFileName)
	if m.Startpage != "" {
		s.startpages[DocsWorkspace] = m.Startpage
	} else {
		delete(s.startpages, DocsWorkspace)
	}
}

func (s *Store) loadWorkspaceManifestLocked(locName, path string) {
	m := readWorkspaceManifest(path)
	if m.Startpage != "" {
		s.startpages[locName] = m.Startpage
	} else {
		delete(s.startpages, locName)
	}
}

func (s *Store) isActiveStartpageLocked(locName string, meta models.PageMeta) bool {
	if meta.Archived || meta.Hidden {
		return false
	}
	startSlug := s.startpages[locName]
	return startSlug != "" && startSlug == meta.Slug
}

// GetStartpage returns the configured startpage slug for a workspace (or "" if unset).
func (s *Store) GetStartpage(location string) (string, int, string) {
	name, _, status, errMsg := s.ResolveWorkspace(location)
	if status != 0 {
		return "", status, errMsg
	}

	s.mu.RLock()
	slug := s.startpages[name]
	s.mu.RUnlock()
	return slug, 0, ""
}

// SetStartpage persists or clears (when slug == "") the startpage for a workspace.
func (s *Store) SetStartpage(slug, location string) (models.PageMeta, int, string) {
	name, path, status, errMsg := s.ResolveWorkspace(location)
	if status != 0 {
		return models.PageMeta{}, status, errMsg
	}
	if isHelpWorkspace(name) {
		return models.PageMeta{}, 403, errDocsReadOnly
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if slug == "" {
		m := readWorkspaceManifest(path)
		m.Startpage = ""
		if err := writeWorkspaceManifest(path, m); err != nil {
			return models.PageMeta{}, 500, err.Error()
		}
		delete(s.startpages, name)
		return models.PageMeta{}, 0, ""
	}

	entry, ok := s.pageEntries[CacheKey{name, slug}]
	if !ok {
		return models.PageMeta{}, 404, fmt.Sprintf("page '%s' not found", slug)
	}
	if entry.Meta.Archived || entry.Meta.Hidden {
		return models.PageMeta{}, 400, "archived or hidden pages cannot be set as startpage"
	}

	m := readWorkspaceManifest(path)
	m.Startpage = slug
	if err := writeWorkspaceManifest(path, m); err != nil {
		return models.PageMeta{}, 500, err.Error()
	}
	s.startpages[name] = slug

	meta := entry.Meta
	meta.Startpage = true
	return meta, 0, ""
}

func (s *Store) clearStartpageIfMatchesLocked(name, path, slug string) {
	if slug == "" || s.startpages[name] != slug {
		return
	}
	m := readWorkspaceManifest(path)
	m.Startpage = ""
	if err := writeWorkspaceManifest(path, m); err != nil {
		slog.Warn("clearing workspace startpage", "workspace", name, "slug", slug, "error", err)
	}
	delete(s.startpages, name)
}

func (s *Store) updateStartpageOnRenameLocked(name, path, oldSlug, newSlug string) {
	if oldSlug == "" || oldSlug == newSlug || s.startpages[name] != oldSlug {
		return
	}
	m := readWorkspaceManifest(path)
	m.Startpage = newSlug
	if err := writeWorkspaceManifest(path, m); err != nil {
		slog.Warn("updating workspace startpage on rename", "workspace", name, "old_slug", oldSlug, "new_slug", newSlug, "error", err)
	}
	s.startpages[name] = newSlug
}
