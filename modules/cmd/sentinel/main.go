// modules/cmd/sentinel/main.go
// Entry point of the sentinel CLI; prints the build version and exits.
// Usable by any user; depends only on the Go standard library.

// Command sentinel is the dsrnet-sentinel CLI.
package main

import "fmt"

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	fmt.Println("dsrnet-sentinel sentinel", version)
}
