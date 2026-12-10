package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareVersionsAndIsNewer(t *testing.T) {
	tests := []struct {
		current string
		latest  string
		want    bool
	}{
		{"1.6.5", "v1.6.6", true},
		{"1.6.5", "v1.7.0", true},
		{"1.6.5", "v2.0.0", true},
		{"v1.6.5", "1.6.5", false},
		{"1.7.0", "v1.6.5", false},
		{"1.6.5-rc1", "v1.6.5", true},
		{"1.6.5", "v1.6.5-rc1", false},
		{"dev", "v1.6.5", false},
		{"", "v1.6.5", false},
		{"1.6.5", "invalid", false},
	}

	for _, tc := range tests {
		got := IsNewer(tc.current, tc.latest)
		if got != tc.want {
			t.Errorf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestShouldCheckVersion(t *testing.T) {
	tests := []struct {
		version string
		want    bool
	}{
		{"1.6.5", true},
		{"v1.6.5", true},
		{"dev", false},
		{"0.0.0", false},
		{"v0.0.0", false},
		{"", false},
		{"not-a-version", false},
	}

	for _, tc := range tests {
		if got := ShouldCheckVersion(tc.version); got != tc.want {
			t.Errorf("ShouldCheckVersion(%q) = %v, want %v", tc.version, got, tc.want)
		}
	}
}

func TestCheckLatest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/ExoDeck/exodeck/releases/latest" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("expected User-Agent header to be set")
		}
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v1.7.0",
			HTMLURL: "https://github.com/ExoDeck/exodeck/releases/tag/v1.7.0",
			Assets: []Asset{
				{Name: "exodeck-v1.7.0-linux-amd64.tar.gz", BrowserDownloadURL: "https://example.com/dl"},
			},
		})
	}))
	defer srv.Close()

	client := NewClient()
	client.APIBaseURL = srv.URL

	res, err := client.CheckLatest(context.Background(), "1.6.5")
	if err != nil {
		t.Fatalf("CheckLatest failed: %v", err)
	}
	if !res.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=true, got false")
	}
	if res.LatestTag != "v1.7.0" || res.LatestVersion != "1.7.0" {
		t.Errorf("unexpected latest version: %+v", res)
	}

	resSame, err := client.CheckLatest(context.Background(), "1.7.0")
	if err != nil {
		t.Fatalf("CheckLatest(1.7.0) failed: %v", err)
	}
	if resSame.UpdateAvailable {
		t.Errorf("expected UpdateAvailable=false when already on 1.7.0")
	}
}

func TestCheckLatestHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "rate limited", http.StatusForbidden)
	}))
	defer srv.Close()

	client := NewClient()
	client.APIBaseURL = srv.URL

	if _, err := client.CheckLatest(context.Background(), "1.6.5"); err == nil {
		t.Fatal("expected error for HTTP 403 response")
	}
}

func buildTarGz(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	for name, data := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0o755,
			Size: int64(len(data)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("tar WriteHeader: %v", err)
		}
		if _, err := tw.Write(data); err != nil {
			t.Fatalf("tar Write: %v", err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar Close: %v", err)
	}
	if err := gzw.Close(); err != nil {
		t.Fatalf("gzip Close: %v", err)
	}
	return buf.Bytes()
}

func buildZip(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip Create: %v", err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip Write: %v", err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip Close: %v", err)
	}
	return buf.Bytes()
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestUpdateUnixTarGzSuccess(t *testing.T) {
	newBinary := []byte("#!/bin/sh\necho new-version\n")
	archiveBytes := buildTarGz(t, map[string][]byte{
		"xd":        newBinary,
		"README.md": []byte("readme"),
	})
	archiveName := "exodeck-v1.7.0-linux-amd64.tar.gz"
	checksums := sha256Hex(archiveBytes) + "  " + archiveName + "\n"

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ExoDeck/exodeck/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v1.7.0",
				HTMLURL: "https://github.com/ExoDeck/exodeck/releases/tag/v1.7.0",
				Assets: []Asset{
					{Name: archiveName, BrowserDownloadURL: srvURL + "/download/" + archiveName},
					{Name: "checksums.txt", BrowserDownloadURL: srvURL + "/download/checksums.txt"},
				},
			})
		case "/download/" + archiveName:
			_, _ = w.Write(archiveBytes)
		case "/download/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	tmpDir := t.TempDir()
	exePath := filepath.Join(tmpDir, "xd")
	if err := os.WriteFile(exePath, []byte("old-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	client := NewClient()
	client.APIBaseURL = srv.URL
	client.GOOS = "linux"
	client.GOARCH = "amd64"
	client.ExecutablePath = exePath

	var out bytes.Buffer
	res, err := client.Update(context.Background(), "1.6.5", &out)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if !res.Updated || res.LatestTag != "v1.7.0" {
		t.Errorf("unexpected UpdateResult: %+v", res)
	}

	gotBytes, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("ReadFile(exePath): %v", err)
	}
	if !bytes.Equal(gotBytes, newBinary) {
		t.Errorf("replaced binary content = %q, want %q", gotBytes, newBinary)
	}
}

func TestUpdateWindowsZipSuccess(t *testing.T) {
	newBinary := []byte("MZ-new-windows-binary")
	archiveBytes := buildZip(t, map[string][]byte{
		"xd.exe": newBinary,
	})
	archiveName := "exodeck-v1.7.0-windows-amd64.zip"
	checksums := sha256Hex(archiveBytes) + "  " + archiveName + "\n"

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ExoDeck/exodeck/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v1.7.0",
				Assets: []Asset{
					{Name: archiveName, BrowserDownloadURL: srvURL + "/download/" + archiveName},
					{Name: "checksums.txt", BrowserDownloadURL: srvURL + "/download/checksums.txt"},
				},
			})
		case "/download/" + archiveName:
			_, _ = w.Write(archiveBytes)
		case "/download/checksums.txt":
			_, _ = w.Write([]byte(checksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	tmpDir := t.TempDir()
	exePath := filepath.Join(tmpDir, "xd.exe")
	if err := os.WriteFile(exePath, []byte("old-win-binary"), 0o755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	client := NewClient()
	client.APIBaseURL = srv.URL
	client.GOOS = "windows"
	client.GOARCH = "amd64"
	client.ExecutablePath = exePath

	var out bytes.Buffer
	res, err := client.Update(context.Background(), "1.6.5", &out)
	if err != nil {
		t.Fatalf("Update(windows) failed: %v", err)
	}
	if !res.Updated {
		t.Errorf("expected Updated=true")
	}

	gotBytes, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("ReadFile(exePath): %v", err)
	}
	if !bytes.Equal(gotBytes, newBinary) {
		t.Errorf("replaced binary content = %q, want %q", gotBytes, newBinary)
	}
	if _, err := os.Stat(exePath + ".old"); err != nil {
		t.Errorf("expected .old backup file during windows update flow: %v", err)
	}
}

func TestUpdateChecksumMismatchAborts(t *testing.T) {
	archiveBytes := buildTarGz(t, map[string][]byte{"xd": []byte("tampered")})
	archiveName := "exodeck-v1.7.0-linux-amd64.tar.gz"
	badChecksums := strings.Repeat("0", 64) + "  " + archiveName + "\n"

	var srvURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/ExoDeck/exodeck/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v1.7.0",
				Assets: []Asset{
					{Name: archiveName, BrowserDownloadURL: srvURL + "/download/" + archiveName},
					{Name: "checksums.txt", BrowserDownloadURL: srvURL + "/download/checksums.txt"},
				},
			})
		case "/download/" + archiveName:
			_, _ = w.Write(archiveBytes)
		case "/download/checksums.txt":
			_, _ = w.Write([]byte(badChecksums))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	tmpDir := t.TempDir()
	exePath := filepath.Join(tmpDir, "xd")
	original := []byte("original-binary")
	if err := os.WriteFile(exePath, original, 0o755); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	client := NewClient()
	client.APIBaseURL = srv.URL
	client.GOOS = "linux"
	client.GOARCH = "amd64"
	client.ExecutablePath = exePath

	if _, err := client.Update(context.Background(), "1.6.5", nil); err == nil {
		t.Fatal("expected checksum mismatch error")
	}

	gotBytes, err := os.ReadFile(exePath)
	if err != nil {
		t.Fatalf("ReadFile(exePath): %v", err)
	}
	if !bytes.Equal(gotBytes, original) {
		t.Errorf("binary was modified despite checksum mismatch")
	}
}

func TestUpdateAlreadyUpToDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v1.6.5",
		})
	}))
	defer srv.Close()

	tmpDir := t.TempDir()
	exePath := filepath.Join(tmpDir, "xd")

	client := NewClient()
	client.APIBaseURL = srv.URL
	client.ExecutablePath = exePath

	var out bytes.Buffer
	res, err := client.Update(context.Background(), "1.6.5", &out)
	if err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	if res.Updated {
		t.Errorf("expected Updated=false")
	}
	if !strings.Contains(out.String(), "already up to date") {
		t.Errorf("unexpected output: %q", out.String())
	}
}
