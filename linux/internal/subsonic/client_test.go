package subsonic

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPingAuthAndHeaders(t *testing.T) {
	var got url.Values
	var gotHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		gotHeader = r.Header.Get("X-Test")
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","version":"1.16.1","openSubsonic":true}}`))
	}))
	defer srv.Close()

	client := NewClient(Server{
		URL:      srv.URL + "/",
		Username: "demo",
		Password: "secret",
		Headers:  map[string]string{"X-Test": "yes"},
	})
	ok, err := client.Ping(context.Background())
	if err != nil || !ok {
		t.Fatalf("Ping() = %v, %v", ok, err)
	}
	if got.Get("u") != "demo" {
		t.Fatalf("u = %q", got.Get("u"))
	}
	salt := got.Get("s")
	sum := md5.Sum([]byte("secret" + salt))
	if token := got.Get("t"); token != hex.EncodeToString(sum[:]) {
		t.Fatalf("token = %q", token)
	}
	if got.Get("v") != "1.16.1" || got.Get("c") != "Aura Crossplatform" || got.Get("f") != "json" {
		t.Fatalf("common query = %v", got)
	}
	if gotHeader != "yes" {
		t.Fatalf("header = %q", gotHeader)
	}
}

func TestAPIKeyAndSearch(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		if strings.HasSuffix(r.URL.Path, "/rest/search3") {
			_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok","searchResult3":{"song":[{"id":"s1","title":"Song","duration":123}]}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"subsonic-response":{"status":"ok"}}`))
	}))
	defer srv.Close()

	client := NewClient(Server{URL: srv.URL, APIKey: "key123"})
	if _, err := client.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got.Get("apiKey") != "key123" || got.Get("u") != "" {
		t.Fatalf("api key auth = %v", got)
	}

	result, err := client.Search3(context.Background(), "title; remix", 5, 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("query") != "title; remix" || len(result.Songs) != 1 {
		t.Fatalf("query = %q, songs = %+v", got.Get("query"), result.Songs)
	}
}
