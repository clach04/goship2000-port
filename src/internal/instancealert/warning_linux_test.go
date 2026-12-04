package instancealert

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopWarningUsesOneWarningDialog(t *testing.T) {
	dir := t.TempDir()
	record := filepath.Join(dir, "calls")
	t.Setenv("DISPLAY", ":test")
	t.Setenv("PATH", dir)
	t.Setenv("CALL_LOG", record)
	script := []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$CALL_LOG\"\nexit 1\n")
	for _, name := range []string{"zenity", "kdialog"} {
		if err := os.WriteFile(filepath.Join(dir, name), script, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := dialog("Amiga Sound Set", "Unsupported edition", true); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	args := string(data)
	if !strings.HasPrefix(args, "--warning\n") || strings.Count(args, "Amiga Sound Set") != 1 || !strings.Contains(args, "Unsupported edition") {
		t.Fatal(args)
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	if interactiveDesktop() {
		t.Fatal("displayless session marked interactive")
	}
}
