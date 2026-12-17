// modules/cmd/sentineld/main.go
// Entry point of the sentineld daemon; prints the build version and exits.
// Usable by any user; depends only on the Go standard library.

// Command sentineld is the dsrnet-sentinel daemon.
package main

import "fmt"

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	fmt.Println("dsrnet-sentinel sentineld", version)
}
