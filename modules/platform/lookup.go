// modules/platform/lookup.go
// LookPath, the executable lookup that modules/cmd uses instead of importing os/exec.
// Used by modules/cmd/sentinel; depends only on the standard library.

package platform

import "os/exec"

// LookPath returns the path of the executable name found in PATH.
//
// modules/cmd must not import os/exec (Rules.md rule 3: shell-outs live in
// modules/platform), so the lookup is centralised here.
func LookPath(name string) (string, error) {
	return exec.LookPath(name)
}
