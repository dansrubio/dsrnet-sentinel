// modules/platform/platform_windows.go
// Windows directories and capabilities.
// Used by registry_windows.go; depends only on the standard library.

//go:build windows

package platform

import (
	"fmt"
	"os"
	"path/filepath"
)

// newWindowsPaths puts the configuration under %AppData% and data and cache
// under %LocalAppData%.
func newWindowsPaths() (staticPaths, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return staticPaths{}, fmt.Errorf("config directory: %w", err)
	}
	local, err := os.UserCacheDir()
	if err != nil {
		return staticPaths{}, fmt.Errorf("local data directory: %w", err)
	}
	data := filepath.Join(local, appDir)
	return staticPaths{
		config: filepath.Join(config, appDir),
		data:   data,
		cache:  filepath.Join(data, "cache"),
	}, nil
}

func windowsCapabilities() Capabilities {
	return Capabilities{ICMPTCP: true, DNS: true, HTTP: true, Platform: "windows"}
}
