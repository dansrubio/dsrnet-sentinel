// modules/platform/capture.go
// Shared packet-capture errors and documentation for the per-OS capture sources.
// Used by modules/app (Packet Analyzer); depends only on the standard library.
package platform

import "errors"

// Packet capture errors. Compare them with errors.Is.
var (
	// ErrCaptureTimeout means no frame arrived before the read timeout.
	ErrCaptureTimeout = errors.New("capture: timeout")
	// ErrCapturePermission means the process lacks CAP_NET_RAW/root rights.
	ErrCapturePermission = errors.New("capture: permission denied")
)
