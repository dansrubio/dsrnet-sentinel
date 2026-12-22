// modules/app/avatar_test.go
// Tests for the cached GitHub profile photo downloader using local HTTP servers.
// Depends only on the standard library; no external network is used.
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFetchAvatarCaches(t *testing.T) {
	hits := 0
	body := []byte("\x89PNG\r\n\x1a\nfake-avatar")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	path := avatarCachePath(filepath.Join(t.TempDir(), "cache"))
	got, err := fetchAvatar(context.Background(), srv.Client(), srv.URL, path, avatarMaxBytes)
	if err != nil || got != path {
		t.Fatalf("fetchAvatar = %q, %v; want %q", got, err, path)
	}
	if hits != 1 {
		t.Errorf("server hits = %d, want 1", hits)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != string(body) {
		t.Errorf("cached file = %q, %v", data, err)
	}
	if existingAvatar(path) != path {
		t.Errorf("existingAvatar did not find cached file")
	}
	// A second call must use the cached file without touching the network.
	if _, err := fetchAvatar(context.Background(), srv.Client(), "http://127.0.0.1:1/unused", path, avatarMaxBytes); err != nil {
		t.Errorf("cached fetch: %v", err)
	}
	if hits != 1 {
		t.Errorf("server hits after cache = %d, want 1", hits)
	}
}

func TestFetchAvatarRejectsInvalidResponses(t *testing.T) {
	cases := []struct {
		name        string
		status      int
		contentType string
		body        string
		maxBytes    int64
	}{
		{"status", http.StatusNotFound, "image/png", "missing", 100},
		{"content type", http.StatusOK, "text/html", "<html></html>", 100},
		{"empty", http.StatusOK, "image/png", "", 100},
		{"too large", http.StatusOK, "image/png", "01234567890", 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			path := avatarCachePath(t.TempDir())
			if _, err := fetchAvatar(context.Background(), srv.Client(), srv.URL, path, tc.maxBytes); err == nil {
				t.Errorf("fetchAvatar succeeded, want error")
			}
			if existingAvatar(path) != "" {
				t.Errorf("invalid response left a cached file")
			}
			matches, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "avatar-*.tmp"))
			if len(matches) != 0 {
				t.Errorf("temporary files left behind: %v", matches)
			}
		})
	}
}

func TestAvatarCacheHelpers(t *testing.T) {
	if avatarCachePath("") != "" || existingAvatar("") != "" {
		t.Errorf("empty cache paths should be rejected")
	}
	dir := t.TempDir()
	empty := filepath.Join(dir, avatarFileName)
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if existingAvatar(empty) != "" {
		t.Errorf("empty file should not count as a cached avatar")
	}
}
