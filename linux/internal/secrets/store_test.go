package secrets

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestFileStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secrets.json")
	store, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Secret{Password: "p@ss", Headers: map[string]string{"X-Token": "abc"}}
	if err := store.Set("srv1", want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
	reopened, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Get("srv1")
	if got.Password != want.Password || got.Headers["X-Token"] != "abc" {
		t.Fatalf("got %+v", got)
	}
	if err := reopened.Delete("srv1"); err != nil {
		t.Fatal(err)
	}
	if got := reopened.Get("srv1"); got.Password != "" {
		t.Fatalf("deleted secret still present: %+v", got)
	}
}

func TestFileStoreGlobalAndNewSecretFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.json")
	store, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Secret{
		LastfmAPIKey:         "lastfm-key",
		GeminiAPIKey:         "gemini-key",
		SlskdPassword:        "slskd-pass",
		LyricsServerPassword: "lyrics-pass",
	}
	if err := store.Set(GlobalKey, want); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reopened.Get(GlobalKey)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
