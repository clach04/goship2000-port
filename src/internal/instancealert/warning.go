//go:build !headless

package instancealert

import (
	"flag"
	"os"
)

// Warning runs on the startup caller after preparation has joined. Automated
// graphical launches can explicitly suppress modal UI in their environment.
func Warning(title, message string) {
	if os.Getenv("GOSHIP2000_NONINTERACTIVE") != "" || os.Getenv("CI") != "" || flag.Lookup("test.v") != nil || !interactiveDesktop() {
		return
	}
	notify(title, message, true)
}
