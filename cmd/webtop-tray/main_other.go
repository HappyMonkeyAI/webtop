//go:build !windows

package main

import (
	"fmt"
	"os"
)

// The notification area is a Windows shell feature; other platforms run the
// headless server and manage it with their own service manager.
func main() {
	fmt.Fprintln(os.Stderr, "webtop-tray: the tray launcher is Windows-only; run `webtop` instead")
	os.Exit(1)
}
