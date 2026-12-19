// modules/cmd/sentineld/signals_unix.go
// Extra termination signals to handle on Unix-like systems.
// Used by main.go; depends on the standard library only.

//go:build !windows

package main

import (
	"os"
	"syscall"
)

// registerExtraSignals returns the signals to handle besides os.Interrupt.
func registerExtraSignals() []os.Signal { return []os.Signal{syscall.SIGTERM} }
