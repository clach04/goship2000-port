package setupui

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gunship2000-assets/game/configuration"
)

func TestAmigaInstallationDraftSaveAndIndependentDefault(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configuration.Filename)
	// A pre-Amiga configuration with deliberate non-default PC sound settings.
	if err := os.WriteFile(filepath.Join(dir, "config.cfg"), []byte(`{"format_version":1,"original":"PC games","speech_enabled":false,"music_volume":31}`), 0600); err != nil {
		t.Fatal(err)
	}
	d, _, err := configuration.Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	u := New(d)
	u.open("settings")
	row := settingRow(t, u, "amiga_installation")
	if row != settingRow(t, u, "original")+1 || d.Config.AmigaInstallation != "" || d.Config.SpeechEnabled || d.Config.MusicVolume != 31 {
		t.Fatal("legacy configuration or row placement")
	}
	if got := u.displayValue(u.settings[row], &d.Config); got != "original/" || d.Config.AmigaDirectory(dir) != filepath.Join(dir, "original") {
		t.Fatalf("legacy Amiga default %q, resolved %q", got, d.Config.AmigaDirectory(dir))
	}
	for _, v := range []string{"Amiga games", filepath.Join(dir, "other AGA"), ""} {
		before := d.Config
		u.change(row, v)
		old, err := configuration.Load(path)
		if err != nil || old.Config.AmigaInstallation != before.AmigaInstallation {
			t.Fatal("draft changed disk", err)
		}
		if err = u.saveSession(); err != nil {
			t.Fatal(err)
		}
		d, err = configuration.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		want := configuration.Relative(dir, v)
		if v == "" {
			want = filepath.Join(dir, "original")
		}
		before.AmigaInstallation = v
		if !reflect.DeepEqual(d.Config, before) || d.Config.AmigaDirectory(dir) != want {
			t.Fatalf("reopened %q resolves to %q, want %q; unrelated settings identical=%v", v, d.Config.AmigaDirectory(dir), want, reflect.DeepEqual(d.Config, before))
		}
		u = New(d)
		u.open("settings")
	}
}

func TestAmigaInstallationAcrossPCSelections(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, configuration.Filename)
	d, _, err := configuration.Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, override := range []string{"", "Amiga games", filepath.Join(dir, "Amiga disks"), ""} {
		d.Config.AmigaInstallation = override
		for _, pc := range []string{configuration.OriginalSteam, configuration.OriginalGOG, configuration.OriginalCustom} {
			d.Config.OriginalSource = pc
			d.Config.Original = filepath.Join(dir, "PC installations", pc)
			if err = d.Save(); err != nil {
				t.Fatal(err)
			}
			paths, err := configuration.LoadApplication(dir, "")
			if err != nil {
				t.Fatal(err)
			}
			want := configuration.Relative(dir, override)
			if override == "" {
				want = filepath.Join(dir, "original")
			}
			if got := paths.Config.AmigaDirectory(paths.Directory); got != want || paths.Config.AmigaInstallation != override || paths.Config.OriginalSource != pc || paths.Original != d.Config.Original {
				t.Fatalf("PC %s Amiga %q: resolved %q, want %q; PC path %q", pc, override, got, want, paths.Original)
			}
		}
	}
}
