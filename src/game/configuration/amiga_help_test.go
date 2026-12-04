package configuration

import (
	"strings"
	"testing"
)

func TestAmigaInstallationStockHelpMigration(t *testing.T) {
	prior := "Folder containing the Amiga AGA LHA archive or ADF disks. Defaults to original/ beside the application. Relative paths start at the application folder."
	for _, help := range []string{prior, "My private source folder"} {
		ui := map[string]Text{"amiga_installation": {Label: "My media", Tooltip: help}}
		refreshStockText(ui)
		got := ui["amiga_installation"]
		if got.Label != "My media" {
			t.Fatal(got)
		}
		if help == prior {
			for _, word := range []string{"LHA/LZH", "WHDLoad ZIP", "supported AGA ADF"} {
				if !strings.Contains(got.Tooltip, word) {
					t.Fatal(got)
				}
			}
		} else if got.Tooltip != help {
			t.Fatal(got)
		}
	}
}
