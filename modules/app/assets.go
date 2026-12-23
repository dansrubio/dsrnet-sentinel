// modules/app/assets.go
// Embedded royalty-free wallpaper images for unlockable extra themes.
// Used by window.go and style_test.go; depends only on the standard library.
package main

import (
	"embed"
	"io/fs"
	"strings"
)

// backgroundAssets bundles the theme wallpapers inside the binary so the GUI
// needs no network or external files for the extra themes.
//
//go:embed assets/backgrounds/*.jpg
var backgroundAssets embed.FS

// backgroundImage returns the bundled JPEG bytes of an asset path, or nil when
// the path is empty, malformed or not part of the embedded catalog.
func backgroundImage(asset string) []byte {
	if asset == "" || !strings.HasPrefix(asset, "assets/backgrounds/") ||
		!strings.HasSuffix(asset, ".jpg") || strings.Contains(asset, "..") {
		return nil
	}
	data, err := fs.ReadFile(backgroundAssets, asset)
	if err != nil {
		return nil
	}
	return data
}
