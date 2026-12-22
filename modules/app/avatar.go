// modules/app/avatar.go
// Downloads and caches the developer's GitHub profile photo for the About page.
// Used by window.go and settings.go; depends only on the standard library.
package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	avatarURL      = "https://github.com/dansrubio.png?size=256"
	avatarFileName = "github-avatar.png"
	avatarMaxBytes = 2 << 20
)

var avatarClient = &http.Client{Timeout: 10 * time.Second}

// avatarCachePath returns where the profile photo is kept inside cacheDir.
func avatarCachePath(cacheDir string) string {
	if cacheDir == "" {
		return ""
	}
	return filepath.Join(cacheDir, avatarFileName)
}

// existingAvatar returns path when it already holds a non-empty regular file.
func existingAvatar(path string) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ""
	}
	return path
}

// fetchAvatar returns the cached photo at path or downloads url into it
// atomically, accepting only image responses up to maxBytes. A partial or
// invalid download never replaces an existing file.
func fetchAvatar(ctx context.Context, client *http.Client, url, path string, maxBytes int64) (string, error) {
	if cached := existingAvatar(path); cached != "" {
		return cached, nil
	}
	if path == "" {
		return "", fmt.Errorf("avatar: empty cache path")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("avatar: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("avatar: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("avatar: unexpected status %d", resp.StatusCode)
	}
	if ct := strings.ToLower(resp.Header.Get("Content-Type")); !strings.HasPrefix(ct, "image/") {
		return "", fmt.Errorf("avatar: unexpected content type %q", resp.Header.Get("Content-Type"))
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return "", fmt.Errorf("avatar: read: %w", err)
	}
	if len(data) == 0 {
		return "", fmt.Errorf("avatar: empty body")
	}
	if int64(len(data)) > maxBytes {
		return "", fmt.Errorf("avatar: image exceeds %d bytes", maxBytes)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("avatar: %w", err)
	}
	tmp, err := os.CreateTemp(dir, "avatar-*.tmp")
	if err != nil {
		return "", fmt.Errorf("avatar: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return "", fmt.Errorf("avatar: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return "", fmt.Errorf("avatar: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("avatar: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return "", fmt.Errorf("avatar: %w", err)
	}
	return path, nil
}
