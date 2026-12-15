//go:build !windows && !linux

package main

import (
	"fmt"
	"os"
)

// Windows and Linux have their own tray implementations. Other platforms run
// the headless server and manage it with their own service manager.
func main() {
	fmt.Fprintln(os.Stderr, "webtop-tray: the tray launcher supports Windows and Linux; run `webtop` instead")
	os.Exit(1)
}
