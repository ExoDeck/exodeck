package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultRepo is the GitHub owner/repository for ExoDeck releases.
	DefaultRepo = "ExoDeck/exodeck"
	// DefaultAPIBaseURL is the base URL for the GitHub REST API.
	DefaultAPIBaseURL = "https://api.github.com"

	defaultHTTPTimeout = 2 * time.Minute
	maxBinarySize      = 512 << 20 // 512 MiB safety cap when extracting archives
)

// Asset represents a single downloadable file attached to a GitHub release.
type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// Release represents the relevant fields from GitHub's releases/latest response.
type Release struct {
	TagName string  `json:"tag_name"`
	HTMLURL string  `json:"html_url"`
	Assets  []Asset `json:"assets"`
}

// CheckResult describes the outcome of comparing the running version against GitHub.
type CheckResult struct {
	CurrentVersion  string
	LatestVersion   string
	LatestTag       string
	ReleaseURL      string
	UpdateAvailable bool
	Assets          []Asset
}

// UpdateResult describes the outcome of an Update call.
type UpdateResult struct {
	Updated        bool
	CurrentVersion string
	LatestVersion  string
	LatestTag      string
	ExecutablePath string
}

// Client queries GitHub releases and performs self-updates.
type Client struct {
	Repo       string
	APIBaseURL string
	HTTPClient *http.Client
	GOOS       string
	GOARCH     string
	// ExecutablePath overrides os.Executable() when non-empty (primarily for tests).
	ExecutablePath string
}

// NewClient returns a Client configured for ExoDeck's GitHub repository and current platform.
func NewClient() *Client {
	return &Client{
		Repo:       DefaultRepo,
		APIBaseURL: DefaultAPIBaseURL,
		HTTPClient: &http.Client{Timeout: defaultHTTPTimeout},
		GOOS:       runtime.GOOS,
		GOARCH:     runtime.GOARCH,
	}
}

type semver struct {
	major      int
	minor      int
	patch      int
	prerelease string
}

func parseSemver(v string) (semver, error) {
	clean := strings.TrimSpace(v)
	clean = strings.TrimPrefix(clean, "v")
	clean = strings.TrimPrefix(clean, "V")
	if clean == "" {
		return semver{}, fmt.Errorf("empty version string")
	}

	if idx := strings.IndexByte(clean, '+'); idx >= 0 {
		clean = clean[:idx]
	}

	var pre string
	if idx := strings.IndexByte(clean, '-'); idx >= 0 {
		pre = clean[idx+1:]
		clean = clean[:idx]
	}

	parts := strings.Split(clean, ".")
	if len(parts) != 3 {
		return semver{}, fmt.Errorf("invalid semantic version %q", v)
	}

	major, err := strconv.Atoi(parts[0])
	if err != nil || major < 0 {
		return semver{}, fmt.Errorf("invalid major version in %q", v)
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil || minor < 0 {
		return semver{}, fmt.Errorf("invalid minor version in %q", v)
	}
	patch, err := strconv.Atoi(parts[2])
	if err != nil || patch < 0 {
		return semver{}, fmt.Errorf("invalid patch version in %q", v)
	}

	return semver{
		major:      major,
		minor:      minor,
		patch:      patch,
		prerelease: pre,
	}, nil
}

// CompareVersions compares two semantic version strings (with or without leading "v").
// Returns -1 if a < b, 0 if a == b, and 1 if a > b.
func CompareVersions(a, b string) (int, error) {
	va, err := parseSemver(a)
	if err != nil {
		return 0, err
	}
	vb, err := parseSemver(b)
	if err != nil {
		return 0, err
	}

	switch {
	case va.major != vb.major:
		if va.major < vb.major {
			return -1, nil
		}
		return 1, nil
	case va.minor != vb.minor:
		if va.minor < vb.minor {
			return -1, nil
		}
		return 1, nil
	case va.patch != vb.patch:
		if va.patch < vb.patch {
			return -1, nil
		}
		return 1, nil
	case va.prerelease == vb.prerelease:
		return 0, nil
	case va.prerelease == "":
		return 1, nil
	case vb.prerelease == "":
		return -1, nil
	case va.prerelease < vb.prerelease:
		return -1, nil
	default:
		return 1, nil
	}
}

// IsNewer reports whether candidate is strictly newer than current.
// Unparseable versions return false.
func IsNewer(current, candidate string) bool {
	cmp, err := CompareVersions(current, candidate)
	if err != nil {
		return false
	}
	return cmp < 0
}

// ShouldCheckVersion reports whether automatic update checks should run for the given version.
func ShouldCheckVersion(version string) bool {
	clean := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if clean == "" || strings.EqualFold(clean, "dev") || clean == "0.0.0" {
		return false
	}
	_, err := parseSemver(clean)
	return err == nil
}

// CheckLatest queries GitHub for the latest release and compares it against currentVersion.
func (c *Client) CheckLatest(ctx context.Context, currentVersion string) (*CheckResult, error) {
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{Timeout: defaultHTTPTimeout}
	}
	baseURL := strings.TrimRight(c.APIBaseURL, "/")
	url := fmt.Sprintf("%s/repos/%s/releases/latest", baseURL, c.Repo)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("building release check request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ExoDeck/"+strings.TrimPrefix(currentVersion, "v"))

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching latest release: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases API returned status %d", resp.StatusCode)
	}

	var rel Release
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decoding release response: %w", err)
	}
	if rel.TagName == "" {
		return nil, errors.New("github release response missing tag_name")
	}

	latestVer := strings.TrimPrefix(rel.TagName, "v")
	return &CheckResult{
		CurrentVersion:  strings.TrimPrefix(currentVersion, "v"),
		LatestVersion:   latestVer,
		LatestTag:       rel.TagName,
		ReleaseURL:      rel.HTMLURL,
		UpdateAvailable: IsNewer(currentVersion, rel.TagName),
		Assets:          rel.Assets,
	}, nil
}

// Update checks for a newer GitHub release, downloads and verifies the matching archive,
// and atomically replaces the running executable.
func (c *Client) Update(ctx context.Context, currentVersion string, out io.Writer) (*UpdateResult, error) {
	if out == nil {
		out = io.Discard
	}

	_, _ = fmt.Fprintf(out, "Checking for ExoDeck updates (current: v%s)...\n", strings.TrimPrefix(currentVersion, "v"))
	check, err := c.CheckLatest(ctx, currentVersion)
	if err != nil {
		return nil, err
	}

	exePath, err := c.resolveExecutable()
	if err != nil {
		return nil, err
	}

	if !check.UpdateAvailable {
		_, _ = fmt.Fprintf(out, "ExoDeck is already up to date (v%s).\n", check.CurrentVersion)
		return &UpdateResult{
			Updated:        false,
			CurrentVersion: check.CurrentVersion,
			LatestVersion:  check.LatestVersion,
			LatestTag:      check.LatestTag,
			ExecutablePath: exePath,
		}, nil
	}

	archiveName, binaryName, err := expectedAssetNames(check.LatestTag, c.GOOS, c.GOARCH)
	if err != nil {
		return nil, err
	}

	archiveURL, ok := findAssetURL(check.Assets, archiveName)
	if !ok {
		return nil, fmt.Errorf("release %s does not contain expected asset %q", check.LatestTag, archiveName)
	}

	tmpDir, err := os.MkdirTemp("", "exodeck-update-*")
	if err != nil {
		return nil, fmt.Errorf("creating temp directory: %w", err)
	}
	defer func() {
		_ = os.RemoveAll(tmpDir)
	}()

	_, _ = fmt.Fprintf(out, "Downloading %s...\n", archiveName)
	archivePath := filepath.Join(tmpDir, archiveName)
	if err := c.downloadFile(ctx, archiveURL, archivePath, currentVersion); err != nil {
		return nil, err
	}

	if checksumURL, hasChecksums := findAssetURL(check.Assets, "checksums.txt"); hasChecksums {
		_, _ = fmt.Fprintln(out, "Verifying SHA-256 checksum...")
		checksumPath := filepath.Join(tmpDir, "checksums.txt")
		if err := c.downloadFile(ctx, checksumURL, checksumPath, currentVersion); err != nil {
			return nil, fmt.Errorf("downloading checksums.txt: %w", err)
		}
		if err := verifyChecksum(archivePath, archiveName, checksumPath); err != nil {
			return nil, err
		}
	}

	_, _ = fmt.Fprintf(out, "Extracting %s...\n", binaryName)
	extractedPath := filepath.Join(tmpDir, binaryName)
	if strings.HasSuffix(archiveName, ".zip") {
		err = extractFromZip(archivePath, binaryName, extractedPath)
	} else {
		err = extractFromTarGz(archivePath, binaryName, extractedPath)
	}
	if err != nil {
		return nil, err
	}

	_, _ = fmt.Fprintf(out, "Installing update to %s...\n", exePath)
	if err := replaceExecutable(extractedPath, exePath, c.GOOS); err != nil {
		return nil, err
	}

	_, _ = fmt.Fprintf(out, "Successfully updated ExoDeck to %s.\n", check.LatestTag)
	return &UpdateResult{
		Updated:        true,
		CurrentVersion: check.CurrentVersion,
		LatestVersion:  check.LatestVersion,
		LatestTag:      check.LatestTag,
		ExecutablePath: exePath,
	}, nil
}

// CleanupOldBinary removes any leftover ".old" executable created during a Windows self-update.
func CleanupOldBinary() {
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	oldPath := exePath + ".old"
	_ = os.Remove(oldPath)
}

func (c *Client) resolveExecutable() (string, error) {
	if c.ExecutablePath != "" {
		return c.ExecutablePath, nil
	}
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("determining current executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	return exePath, nil
}

func expectedAssetNames(tag, goos, goarch string) (archiveName string, binaryName string, err error) {
	switch goos {
	case "windows":
		if goarch != "amd64" && goarch != "arm64" {
			return "", "", fmt.Errorf("unsupported architecture %s/%s", goos, goarch)
		}
		return fmt.Sprintf("exodeck-%s-windows-%s.zip", tag, goarch), "xd.exe", nil
	case "linux", "darwin":
		if goarch != "amd64" && goarch != "arm64" {
			return "", "", fmt.Errorf("unsupported architecture %s/%s", goos, goarch)
		}
		return fmt.Sprintf("exodeck-%s-%s-%s.tar.gz", tag, goos, goarch), "xd", nil
	default:
		return "", "", fmt.Errorf("unsupported operating system %s/%s", goos, goarch)
	}
}

func findAssetURL(assets []Asset, name string) (string, bool) {
	for _, a := range assets {
		if a.Name == name && a.BrowserDownloadURL != "" {
			return a.BrowserDownloadURL, true
		}
	}
	return "", false
}

func (c *Client) downloadFile(ctx context.Context, url, destPath, currentVersion string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("building download request: %w", err)
	}
	req.Header.Set("User-Agent", "ExoDeck/"+strings.TrimPrefix(currentVersion, "v"))

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("downloading %s: %w", url, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s returned HTTP %d", url, resp.StatusCode)
	}

	f, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("creating file %s: %w", destPath, err)
	}
	defer func() {
		_ = f.Close()
	}()

	if _, err := io.Copy(f, resp.Body); err != nil {
		return fmt.Errorf("writing %s: %w", destPath, err)
	}
	return f.Close()
}

func verifyChecksum(archivePath, archiveName, checksumPath string) error {
	raw, err := os.ReadFile(checksumPath)
	if err != nil {
		return fmt.Errorf("reading checksums.txt: %w", err)
	}

	var expected string
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 && filepath.Base(fields[1]) == archiveName {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("checksum for %q not found in checksums.txt", archiveName)
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("opening archive for checksum: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("hashing archive: %w", err)
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return fmt.Errorf("checksum mismatch for %s: expected %s, got %s", archiveName, expected, actual)
	}
	return nil
}

func extractFromTarGz(archivePath, targetName, destPath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return fmt.Errorf("opening archive: %w", err)
	}
	defer func() {
		_ = f.Close()
	}()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("reading gzip stream: %w", err)
	}
	defer func() {
		_ = gzr.Close()
	}()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("reading tar entry: %w", err)
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == targetName {
			return writeLimitedFile(destPath, tr, 0o700)
		}
	}
	return fmt.Errorf("binary %q not found in archive", targetName)
}

func extractFromZip(archivePath, targetName, destPath string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("opening zip archive: %w", err)
	}
	defer func() {
		_ = r.Close()
	}()

	for _, f := range r.File {
		if !f.FileInfo().IsDir() && filepath.Base(f.Name) == targetName {
			rc, err := f.Open()
			if err != nil {
				return fmt.Errorf("opening %q in zip: %w", f.Name, err)
			}
			writeErr := writeLimitedFile(destPath, rc, 0o700)
			_ = rc.Close()
			return writeErr
		}
	}
	return fmt.Errorf("binary %q not found in zip archive", targetName)
}

func writeLimitedFile(destPath string, src io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return fmt.Errorf("creating extracted binary: %w", err)
	}
	defer func() {
		_ = out.Close()
	}()

	limited := io.LimitReader(src, maxBinarySize+1)
	n, err := io.Copy(out, limited)
	if err != nil {
		return fmt.Errorf("extracting binary: %w", err)
	}
	if n > maxBinarySize {
		return fmt.Errorf("extracted binary exceeds maximum allowed size (%d bytes)", maxBinarySize)
	}
	return out.Close()
}

func replaceExecutable(newBinaryPath, targetExePath, goos string) error {
	targetDir := filepath.Dir(targetExePath)
	stagedFile, err := os.CreateTemp(targetDir, filepath.Base(targetExePath)+".new-*")
	if err != nil {
		return fmt.Errorf("staging new binary in %s (check permissions): %w", targetDir, err)
	}
	stagedPath := stagedFile.Name()
	cleanupStaged := true
	defer func() {
		if cleanupStaged {
			_ = os.Remove(stagedPath)
		}
	}()

	src, err := os.Open(newBinaryPath)
	if err != nil {
		_ = stagedFile.Close()
		return fmt.Errorf("opening extracted binary: %w", err)
	}
	_, copyErr := io.Copy(stagedFile, src)
	_ = src.Close()
	closeErr := stagedFile.Close()
	if copyErr != nil {
		return fmt.Errorf("copying staged binary: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("closing staged binary: %w", closeErr)
	}

	mode := os.FileMode(0o700)
	if info, statErr := os.Stat(targetExePath); statErr == nil {
		mode = info.Mode().Perm()
	}
	if err := os.Chmod(stagedPath, mode); err != nil {
		return fmt.Errorf("setting executable permissions: %w", err)
	}

	if goos == "windows" {
		oldPath := targetExePath + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(targetExePath, oldPath); err != nil {
			return fmt.Errorf("renaming running executable (please stop any running ExoDeck instance and try again): %w", err)
		}
		if err := os.Rename(stagedPath, targetExePath); err != nil {
			// Best-effort rollback if moving the new binary into place fails.
			_ = os.Rename(oldPath, targetExePath)
			return fmt.Errorf("moving new executable into place: %w", err)
		}
		cleanupStaged = false
		return nil
	}

	if err := os.Rename(stagedPath, targetExePath); err != nil {
		return fmt.Errorf("replacing executable %s: %w", targetExePath, err)
	}
	cleanupStaged = false
	return nil
}
