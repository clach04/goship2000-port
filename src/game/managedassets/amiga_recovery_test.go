package managedassets

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCrowdedOptionalDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(t.TempDir(), amigaaudio.PackName)
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create("docs/readme.txt")
	f.Write([]byte("ordinary archive"))
	z.Close()
	for i := 0; i <= 257; i++ {
		if i > 0 {
			os.WriteFile(filepath.Join(dir, fmt.Sprintf("z-%03d.ZIP", i)), b.Bytes(), 0600)
		}
		if i == 0 || i == 256 || i == 257 {
			if _, err := prepareOptionalAudio(dir, target, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	paths, err := amigaFiles(dir, ".zip")
	var limit *discoveryLimit
	if !errors.As(err, &limit) || len(paths) != 256 || filepath.Base(paths[255]) != "z-256.ZIP" {
		t.Fatal(len(paths), err)
	}
	media := os.Getenv("GOSHIP_AMIGA_LHA")
	if media == "" {
		t.Skip("private compatible LHA unavailable")
	}
	raw, err := os.ReadFile(media)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "compatible.LZH"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = prepareOptionalAudio(dir, target, nil); err != nil {
		t.Fatal(err)
	}
	banks, err := amigaaudio.ReadLHABanks(media, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.Reset()
	z = zip.NewWriter(&b)
	for name, data := range banks {
		f, err = z.Create("Game/" + name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(data)
	}
	z.Close()
	os.WriteFile(filepath.Join(dir, "000-compatible.zip"), b.Bytes(), 0600)
	os.Remove(filepath.Join(dir, "compatible.LZH"))
	if _, err = prepareOptionalAudio(dir, target, nil); err != nil {
		t.Fatal(err)
	}
}
func TestProtectedPreparedPackRecovery(t *testing.T) {
	for _, name := range []string{amigaaudio.PackName, amigamusic.PackName} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			bad := []byte("unrelated data")
			os.WriteFile(path, bad, 0600)
			err := amigaaudio.ProtectedDestination(path, errors.New("invalid header"))
			message := amigaWarningReason(err)
			for _, want := range []string{path, "Back it up or move it aside", "Rebuild Assets", "preserved"} {
				if !strings.Contains(message, want) {
					t.Fatal(message)
				}
			}
			actual, _ := os.ReadFile(path)
			if !bytes.Equal(actual, bad) {
				t.Fatal("destination modified")
			}
		})
	}
}
func TestDamagedDestinationThroughStartup(t *testing.T) {
	for _, name := range []string{amigaaudio.PackName, amigamusic.PackName} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			data := filepath.Join(root, "store")
			os.Mkdir(data, 0700)
			cfg := configuration.DefaultConfig()
			os.Mkdir(filepath.Join(root, "pc-original"), 0700)
			cfg.OriginalSource = configuration.OriginalCustom
			cfg.Original = filepath.Join(root, "pc-original")
			paths := configuration.Paths{Directory: root, Original: filepath.Join(root, "pc-original"), Assets: filepath.Join(root, "pc-assets"), AssetsOrigin: "default-managed", Config: cfg}
			manifest := assets.Manifest{Generator: assets.PreparationGenerator, PreparationVersion: assets.PreparationVersion, SchemaVersion: assets.PreparedManifestSchema}
			header, _ := assets.JsonBytes(manifest)
			services := Services{Load: func(p string) (*assets.OfficeAssets, error) {
				_, err := os.Stat(filepath.Join(p, "manifest.json"))
				return &assets.OfficeAssets{}, err
			}, Prepare: func(_, out string) (*assets.Manifest, error) {
				os.Mkdir(out, 0700)
				return &manifest, os.WriteFile(filepath.Join(out, "manifest.json"), header, 0600)
			}, Rename: os.Rename}
			target := filepath.Join(data, name)
			bad := []byte("broken")
			os.WriteFile(target, bad, 0600)
			for _, rebuild := range []bool{false, true} {
				pc, warning, err := EnsureWithOptionalAudio(paths, data, rebuild, io.Discard, services)
				if err != nil || pc == nil || !strings.Contains(warning, target) || !strings.Contains(warning, "move it aside") {
					t.Fatal(pc, warning, err)
				}
			}
			actual, _ := os.ReadFile(target)
			if !bytes.Equal(actual, bad) {
				t.Fatal("overwrote destination")
			}
			media := os.Getenv("GOSHIP_AMIGA_LHA")
			if media == "" {
				t.Skip("private compatible LHA unavailable")
			}
			raw, err := os.ReadFile(media)
			if err != nil {
				t.Fatal(err)
			}
			os.Mkdir(filepath.Join(root, "original"), 0700)
			os.WriteFile(filepath.Join(root, "original", "source.lha"), raw, 0600)
			_, warning, err := EnsureWithOptionalAudio(paths, data, true, io.Discard, services)
			if err != nil || !strings.Contains(warning, target) {
				t.Fatal(warning, err)
			}
			os.Rename(target, target+".backup")
			_, warning, err = EnsureWithOptionalAudio(paths, data, true, io.Discard, services)
			if err != nil || warning != "" {
				t.Fatal(warning, err)
			}
			if err = amigaaudio.Validate(filepath.Join(data, amigaaudio.PackName)); err != nil {
				t.Fatal(err)
			}
			if err = amigamusic.Validate(filepath.Join(data, amigamusic.PackName)); err != nil {
				t.Fatal(err)
			}
		})
	}
}
