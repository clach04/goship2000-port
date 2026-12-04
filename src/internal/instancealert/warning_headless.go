//go:build headless

package instancealert

// Optional preparation errors have already been sent to the startup log.
func Warning(title, message string) {}
