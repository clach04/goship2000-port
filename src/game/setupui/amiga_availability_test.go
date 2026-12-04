package setupui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/configuration"
)

func TestUnavailableAmigaChoicesPreserveSavedEditions(t *testing.T) {
	dir := t.TempDir()
	doc, _, err := configuration.Initialize(filepath.Join(dir, configuration.Filename))
	if err != nil {
		t.Fatal(err)
	}
	doc.Config.Audio.AudioEditions = configuration.UniformEditions(configuration.EditionAmiga)
	doc.Config.AmigaSquadFormationAmbience = true
	if err := doc.Save(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "installation.lha"), []byte("original media is not a prepared pack"), 0600); err != nil {
		t.Fatal(err)
	}
	u := New(doc)
	u.open("sound")
	r := settingRow(t, u, "music_edition")
	u.activate(r)
	list := u.App.GetFocus().(*tview.List)
	name, _ := list.GetItemText(1)
	if !strings.Contains(name, "unavailable") {
		t.Fatal(name)
	}
	key := func() {
		list.InputHandler()(tcell.NewEventKey(tcell.KeyEnter, 0, 0), func(p tview.Primitive) { u.App.SetFocus(p) })
	}
	key()
	if !u.popup || doc.Config.Audio.Music != configuration.EditionAmiga {
		t.Fatal("unavailable choice changed the saved selection")
	}
	list.SetCurrentItem(0)
	key()
	if u.popup || doc.Config.Audio.Music != configuration.EditionPC || doc.Config.Audio.Preset() != "custom" {
		t.Fatal("explicit PC selection failed")
	}
	u.open("settings")
	r = settingRow(t, u, "amiga_squad_formation_ambience")
	u.activate(r)
	if !doc.Config.AmigaSquadFormationAmbience || !strings.Contains(u.Help.GetText(false), "Rebuild Assets") {
		t.Fatal("unavailable ambience changed")
	}
	old, err := configuration.Load(doc.Path)
	if err != nil || old.Config.Audio.Preset() != "amiga" {
		t.Fatal("opening SETUP rewrote saved preferences", err)
	}
}
func TestSetupCachesPackValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pack")
	var p checkedAmigaPack
	calls := 0
	check := func(string) error { calls++; return nil }
	p.check(path, check)
	if p.valid {
		t.Fatal("missing pack accepted")
	}
	if err := os.WriteFile(path, []byte("one"), 0600); err != nil {
		t.Fatal(err)
	}
	p.check(path, check)
	p.check(path, check)
	if calls != 1 || !p.valid {
		t.Fatal("repeated validation", calls)
	}
	if err := os.Truncate(path, 1); err != nil {
		t.Fatal(err)
	}
	p.check(path, check)
	if calls != 2 {
		t.Fatal("changed pack ignored")
	}
}
func TestSetupPreparedAmigaAvailability(t *testing.T) {
	audio := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if audio == "" {
		t.Skip("requires private prepared source pack")
	}
	music := filepath.Join(filepath.Dir(audio), amigamusic.PackName)
	if _, err := os.Stat(music); err != nil {
		t.Skip("requires private prepared music pack")
	}
	dir := t.TempDir()
	doc, _, err := configuration.Initialize(filepath.Join(dir, configuration.Filename))
	if err != nil {
		t.Fatal(err)
	}
	u := New(doc)
	check := func(audio, music bool) {
		t.Helper()
		u.open("sound")
		for id, want := range map[string]bool{"sound_preset": audio && music, "music_edition": music, "effects_edition": audio, "speech_edition": audio, "rotor_edition": audio, "amiga_squad_formation_ambience": audio} {
			if got := u.amiga.unavailable(id) == ""; got != want {
				t.Fatalf("%s available=%t want %t", id, got, want)
			}
		}
	}
	copyPack := func(src, dst string) {
		t.Helper()
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(dst, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ap := filepath.Join(dir, amigaaudio.PackName)
	mp := filepath.Join(dir, amigamusic.PackName)
	check(false, false)
	copyPack(audio, ap)
	check(true, false)
	copyPack(music, mp)
	check(true, true)
	if err := os.Truncate(ap, 10); err != nil {
		t.Fatal(err)
	}
	check(false, true)
	f, err := os.OpenFile(mp, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteAt([]byte("corruption"), 100000); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	check(false, false)
	copyPack(audio, ap)
	copyPack(music, mp)
	check(true, true)
}
