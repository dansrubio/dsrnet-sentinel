// modules/platform/process.go
// RunForeground, the process start that modules/cmd uses instead of importing os/exec.
// Used by modules/cmd/sentinel; depends only on the standard library.
package platform

import (
	"context"
	"os"
	"os/exec"
)

// RunForeground starts name with args, wires this process's standard streams
// to it and waits for it to finish. Cancelling ctx kills the child.
//
// modules/cmd must not import os/exec (Rules.md rule 3: shell-outs live in
// modules/platform), so process starts are centralised here, like LookPath.
func RunForeground(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
