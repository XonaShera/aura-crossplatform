package updater

import (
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

func TestParseVersionAndCompare(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"v0.3.0", "0.3.0"},
		{"0.3", "0.3.0"},
		{"release-v1.2.3", "1.2.3"},
		{"2", "2.0.0"},
	}
	for _, tc := range cases {
		v, ok := ParseVersion(tc.raw)
		if !ok || v.String() != tc.want {
			t.Fatalf("ParseVersion(%q) = %v, %v; want %s", tc.raw, v, ok, tc.want)
		}
	}
	if _, ok := ParseVersion("nightly"); ok {
		t.Fatal("invalid version should not parse")
	}
	if !IsNewer("v0.10.0", "0.9.9") || IsNewer("0.2.0", "0.2.0") || IsNewer("0.1.9", "0.2.0") {
		t.Fatal("unexpected version ordering")
	}
}

func TestSelectWindowsAsset(t *testing.T) {
	assets := []Asset{
		{Name: "source.tar.gz", URL: "https://example.test/source.tar.gz"},
		{Name: "aura-win-amd64.exe", URL: "https://example.test/amd64.exe"},
		{Name: "aura.exe", URL: "https://example.test/aura.exe"},
		{Name: "aura-win-x86.7z", URL: "https://example.test/aura.7z"},
	}
	got, ok := SelectWindowsAsset(assets)
	if !ok || got.Name != "aura.exe" {
		t.Fatalf("selected asset = %+v, ok=%v", got, ok)
	}
	if _, ok := SelectWindowsAsset([]Asset{{Name: "notes.txt", URL: "x"}}); ok {
		t.Fatal("non-exe assets should not be selected")
	}
}

func TestCheckLatest(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "missing") {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.3.0",
			"name":     "Aura 0.3.0",
			"html_url": "https://github.com/noanGit/aura-crossplatform/releases/tag/v0.3.0",
			"assets": []map[string]any{{
				"name":                 "aura.exe",
				"browser_download_url": server.URL + "/aura.exe",
				"size":                 123,
				"digest":               "sha256:abcd",
			}},
		})
	}))
	defer server.Close()

	rel, err := CheckLatest(context.Background(), server.Client(), server.URL+"/latest", "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if rel == nil || rel.Version != "0.3.0" || rel.Asset.Name != "aura.exe" || rel.Asset.URL != server.URL+"/aura.exe" {
		t.Fatalf("release = %+v", rel)
	}
	rel, err = CheckLatest(context.Background(), server.Client(), server.URL+"/latest", "0.3.0")
	if err != nil || rel != nil {
		t.Fatalf("up-to-date check = %+v, %v; want nil, nil", rel, err)
	}
	if _, err := CheckLatest(context.Background(), server.Client(), server.URL+"/missing", "0.2.0"); err == nil {
		t.Fatal("404 should be an error")
	}
}

func fakePE() []byte {
	b := make([]byte, 256)
	copy(b, "MZ")
	// e_lfanew at 0x3c points to 0x80.
	b[0x3c] = 0x80
	copy(b[0x80:], []byte{'P', 'E', 0, 0})
	return b
}

func TestDownloadAssetVerifiesAndReportsProgress(t *testing.T) {
	body := fakePE()
	sum := sha256.Sum256(body)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	defer server.Close()
	asset := Asset{
		Name:   "aura.exe",
		URL:    server.URL + "/aura.exe",
		Size:   int64(len(body)),
		Digest: "sha256:" + hex.EncodeToString(sum[:]),
	}
	dst := filepath.Join(t.TempDir(), "aura-update.exe")
	var calls int
	var lastDone int64
	if err := DownloadAsset(context.Background(), server.Client(), asset, dst, func(done, total int64) {
		calls++
		lastDone = done
		if total != int64(len(body)) {
			t.Fatalf("progress total = %d", total)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if calls == 0 || lastDone != int64(len(body)) {
		t.Fatalf("progress calls=%d lastDone=%d", calls, lastDone)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != string(body) {
		t.Fatalf("downloaded content mismatch: err=%v len=%d", err, len(got))
	}

	bad := asset
	bad.Digest = "sha256:0000"
	badDst := filepath.Join(t.TempDir(), "bad.exe")
	if err := DownloadAsset(context.Background(), server.Client(), bad, badDst, nil); err == nil {
		t.Fatal("digest mismatch should fail")
	}
	if _, err := os.Stat(badDst); !os.IsNotExist(err) {
		t.Fatalf("failed download should be removed, stat err = %v", err)
	}
}
