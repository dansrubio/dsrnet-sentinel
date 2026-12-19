// modules/cmd/sentineld/signals_windows.go
// Extra termination signals to handle on Windows: none.
// Used by main.go; depends on the standard library only.

//go:build windows

package main

import "os"

// registerExtraSignals returns the signals to handle besides os.Interrupt.
// Windows has no SIGTERM.
func registerExtraSignals() []os.Signal { return nil }
