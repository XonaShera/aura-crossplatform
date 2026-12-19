package updater

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DefaultReleaseAPI is the latest published GitHub release for Aura. The
// Windows build polls it once on launch.
const DefaultReleaseAPI = "https://api.github.com/repos/noanGit/aura-crossplatform/releases/latest"

var (
	ErrNoAsset           = errors.New("updater: latest release has no Windows executable asset")
	ErrInvalidVersion    = errors.New("updater: invalid version")
	ErrInvalidExecutable = errors.New("updater: downloaded file is not a Windows executable")
)

type Version struct {
	Major int
	Minor int
	Patch int
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

var versionRe = regexp.MustCompile(`(?i)^[^0-9]*v?(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// ParseVersion accepts tags such as "v0.3.0", "0.3", or "release-v1.2.3".
func ParseVersion(raw string) (Version, bool) {
	m := versionRe.FindStringSubmatch(strings.TrimSpace(raw))
	if m == nil {
		return Version{}, false
	}
	parts := [3]int{}
	for i := 1; i <= 3; i++ {
		if m[i] == "" {
			continue
		}
		n, err := strconv.Atoi(m[i])
		if err != nil {
			return Version{}, false
		}
		parts[i-1] = n
	}
	return Version{Major: parts[0], Minor: parts[1], Patch: parts[2]}, true
}

// CompareVersions compares two version/tag strings numerically.
func CompareVersions(a, b string) (int, error) {
	va, ok := ParseVersion(a)
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrInvalidVersion, a)
	}
	vb, ok := ParseVersion(b)
	if !ok {
		return 0, fmt.Errorf("%w: %q", ErrInvalidVersion, b)
	}
	if va.Major != vb.Major {
		return cmpInt(va.Major, vb.Major), nil
	}
	if va.Minor != vb.Minor {
		return cmpInt(va.Minor, vb.Minor), nil
	}
	if va.Patch != vb.Patch {
		return cmpInt(va.Patch, vb.Patch), nil
	}
	return 0, nil
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// IsNewer reports whether candidate is strictly newer than current.
func IsNewer(candidate, current string) bool {
	cmp, err := CompareVersions(candidate, current)
	return err == nil && cmp > 0
}

type Asset struct {
	Name   string
	URL    string
	Digest string
	Size   int64
}

type Release struct {
	Version string
	TagName string
	Name    string
	Notes   string
	PageURL string
	Asset   Asset
}

type assetPayload struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	Size               int64  `json:"size"`
}

type releasePayload struct {
	TagName    string         `json:"tag_name"`
	Name       string         `json:"name"`
	Body       string         `json:"body"`
	HTMLURL    string         `json:"html_url"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []assetPayload `json:"assets"`
}

// CheckLatest fetches the latest GitHub release and returns it only when its
// version is newer than currentVersion. A nil release with nil error means the
// app is already up to date.
func CheckLatest(ctx context.Context, client *http.Client, apiURL, currentVersion string) (*Release, error) {
	if _, ok := ParseVersion(currentVersion); !ok {
		return nil, fmt.Errorf("%w: %q", ErrInvalidVersion, currentVersion)
	}
	if apiURL == "" {
		apiURL = DefaultReleaseAPI
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Aura-Updater/"+currentVersion)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("github releases: %s", resp.Status)
	}
	var payload releasePayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode latest release: %w", err)
	}
	if payload.Draft || payload.Prerelease {
		return nil, nil
	}
	ver, ok := ParseVersion(payload.TagName)
	if !ok {
		if ver, ok = ParseVersion(payload.Name); !ok {
			return nil, fmt.Errorf("%w: release tag %q", ErrInvalidVersion, payload.TagName)
		}
	}
	if !IsNewer(ver.String(), currentVersion) {
		return nil, nil
	}
	assets := make([]Asset, 0, len(payload.Assets))
	for _, a := range payload.Assets {
		assets = append(assets, Asset{
			Name:   a.Name,
			URL:    a.BrowserDownloadURL,
			Digest: a.Digest,
			Size:   a.Size,
		})
	}
	asset, _ := SelectWindowsAsset(assets)
	return &Release{
		Version: ver.String(),
		TagName: payload.TagName,
		Name:    payload.Name,
		Notes:   payload.Body,
		PageURL: payload.HTMLURL,
		Asset:   asset,
	}, nil
}

// SelectWindowsAsset picks the best direct Windows executable from a release.
// The portable build is shipped as aura.exe; named arch-specific variants are
// scored as well.
func SelectWindowsAsset(assets []Asset) (Asset, bool) {
	bestScore := -1
	var best Asset
	for _, a := range assets {
		name := strings.ToLower(strings.TrimSpace(a.Name))
		if a.URL == "" || !strings.HasSuffix(name, ".exe") {
			continue
		}
		score := 0
		if name == "aura.exe" {
			score += 1000
		}
		if strings.Contains(name, "aura") {
			score += 100
		}
		if strings.Contains(name, "win") || strings.Contains(name, "windows") {
			score += 30
		}
		isX86 := strings.Contains(name, "x86") || strings.Contains(name, "386") || strings.Contains(name, "win32")
		isX64 := strings.Contains(name, "amd64") || strings.Contains(name, "x64") || strings.Contains(name, "win64")
		if isX86 {
			score += 20
		}
		if isX64 {
			score += 20
		}
		switch runtime.GOARCH {
		case "386":
			if isX86 {
				score += 50
			}
			if isX64 {
				score -= 40
			}
		case "amd64":
			if isX64 {
				score += 50
			}
			if isX86 {
				score -= 40
			}
		}
		if strings.Contains(name, "setup") || strings.Contains(name, "installer") || strings.Contains(name, "uninstall") {
			score -= 30
		}
		if score > bestScore {
			bestScore = score
			best = a
		}
	}
	if bestScore < 0 {
		return Asset{}, false
	}
	return best, true
}

// DownloadAsset downloads asset to dst, verifies its declared size/digest, and
// checks that the result is a PE executable. progress receives bytes written
// and total size (or -1 when the server did not provide one).
func DownloadAsset(ctx context.Context, client *http.Client, asset Asset, dst string, progress func(done, total int64)) error {
	if asset.URL == "" {
		return ErrNoAsset
	}
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Aura-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download update: %s", resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(dst)
		}
	}()
	total := asset.Size
	if total <= 0 {
		total = resp.ContentLength
	}
	h := sha256.New()
	w := io.MultiWriter(f, h)
	buf := make([]byte, 64*1024)
	var done int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if asset.Size > 0 && done != asset.Size {
		return fmt.Errorf("download update: got %d bytes, want %d", done, asset.Size)
	}
	if digest := strings.TrimSpace(asset.Digest); digest != "" {
		lower := strings.ToLower(digest)
		if strings.HasPrefix(lower, "sha256:") {
			want := strings.TrimSpace(digest[len("sha256:"):])
			got := hex.EncodeToString(h.Sum(nil))
			if !strings.EqualFold(want, got) {
				return fmt.Errorf("download update: sha256 mismatch")
			}
		}
	}
	if err := verifyPE(dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func verifyPE(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var dos [64]byte
	if _, err := io.ReadFull(f, dos[:]); err != nil {
		return ErrInvalidExecutable
	}
	if dos[0] != 'M' || dos[1] != 'Z' {
		return ErrInvalidExecutable
	}
	off := int64(binary.LittleEndian.Uint32(dos[0x3c:0x40]))
	if off < 64 || off > 1<<20 {
		return ErrInvalidExecutable
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return err
	}
	var pe [4]byte
	if _, err := io.ReadFull(f, pe[:]); err != nil {
		return ErrInvalidExecutable
	}
	if pe[0] != 'P' || pe[1] != 'E' || pe[2] != 0 || pe[3] != 0 {
		return ErrInvalidExecutable
	}
	return nil
}
