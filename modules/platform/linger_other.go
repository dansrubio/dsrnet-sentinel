// modules/platform/linger_other.go
// LingerEnabled for systems other than Linux: linger is a systemd concept, so it is always false.
// Used by the daemon subcommand of modules/cmd/sentinel; depends only on the standard library.

//go:build !linux

package platform

import "context"

// LingerEnabled always reports false off Linux.
func LingerEnabled(context.Context) (bool, error) { return false, nil }
