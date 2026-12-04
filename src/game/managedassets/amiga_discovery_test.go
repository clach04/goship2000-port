package managedassets

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.com/mischmasch/lhago"
	"gunship2000-assets/game/amigaaudio"
)

// The private fixtures are identified by their verified contents. Only these
// test variables distinguish the disks; production never reads a disk number.
func TestAmigaSourceDiscovery(t *testing.T) {
	names := map[string]string{
		"lha": "GOSHIP_AMIGA_LHA", "front": "GOSHIP_AMIGA_ADF_FRONT", "flight": "GOSHIP_AMIGA_ADF_FLIGHT",
		"extra2": "GOSHIP_AMIGA_ADF_EXTRA2", "extra4": "GOSHIP_AMIGA_ADF_EXTRA4", "pack": "GOSHIP_AMIGA_REFERENCE_PACK",
	}
	fixtures := map[string][]byte{}
	for key, variable := range names {
		path := os.Getenv(variable)
		if path == "" {
			t.Skipf("set %s to the private compatibility fixture", variable)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		fixtures[key] = b
	}
	var buf bytes.Buffer
	w := lhago.NewWriter(&buf)
	file, err := w.Create("Other/data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write([]byte("unrelated installation")); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	fixtures["other"] = bytes.Clone(buf.Bytes())
	banks, err := amigaaudio.ReadLHABanks(os.Getenv(names["lha"]), nil)
	if err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	zipWriter := zip.NewWriter(&buf)
	for name, data := range banks {
		entry, err := zipWriter.Create("Repacked/data/" + strings.ToUpper(name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	fixtures["zip"] = bytes.Clone(buf.Bytes())
	fixtures["broken"] = []byte("damaged archive")
	fixtures["blank"] = make([]byte, len(fixtures["front"]))
	type input struct{ name, key string }
	front, flight := input{"q.ADf", "front"}, input{"a.AdF", "flight"}
	lha := input{"renamed.LhA", "lha"}
	tests := []struct {
		name  string
		files []input
		kind  string
		warn  bool
	}{
		{"lha-only", []input{lha}, "LHA", false},
		{"lzh-mixed-Unicode", []input{{"戦 [Żółć] (1).lZh", "lha"}}, "LHA", false},
		{"zip-only", []input{{"misleading (É).ZiP", "zip"}}, "ZIP", false},
		{"zip-over-disks", []input{flight, front, {"q.zip", "zip"}}, "ZIP", false},
		{"archive-priority", []input{flight, front, {"q.zip", "zip"}, {"z.LZH", "lha"}}, "LHA", false},
		{"broken-zip-no-evidence", []input{{"other.zip", "broken"}}, "", false},
		{"bad-archive-zip-good", []input{{"bad.LZH", "broken"}, {"x.Zip", "zip"}}, "ZIP", false},
		{"adf-all", []input{flight, {"third.adf", "extra4"}, front, {"fourth.adf", "extra2"}}, "ADF", false},
		{"required-only", []input{front, flight}, "ADF", false},
		{"reverse-creation", []input{flight, front}, "ADF", false},
		{"reverse-lexical-order", []input{{"A.adf", "front"}, {"Z.adf", "flight"}}, "ADF", false},
		{"both", []input{front, flight, lha}, "LHA", false},
		{"bad-lha", []input{front, {"damaged.LHA", "broken"}, flight}, "ADF", false},
		{"other-lha", []input{front, {"other.LHA", "other"}, flight}, "ADF", false},
		{"valid-disk-without-either-bank", []input{{"one.adf", "extra2"}}, "", true},
		{"truncated-only-adf", []input{{"truncated.ADF", "broken"}}, "", true},
		{"extra-adf", []input{{"0.adf", "blank"}, front, flight}, "ADF", false},
		{"lha-incomplete-disks", []input{flight, lha}, "LHA", false},
		{"missing-front", []input{flight}, "", true},
		{"missing-flight", []input{front}, "", true},
		{"other-archive-only", []input{{"other.lha", "other"}}, "", false},
		{"empty", nil, "", false},
		{"missing-directory", nil, "", false},
		{"archive-in-other-directory", []input{front, flight, {"second/source.lha", "lha"}}, "ADF", false},
		{"split-across-directories", []input{front, {"second/flight.adf", "flight"}}, "", true},
		{"two-compatible-lhas", []input{{"z.lha", "lha"}, {"a.lha", "lha"}}, "LHA", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "Game Media")
			target := filepath.Join(root, "amiga-audio.g2pak")
			if tc.name != "missing-directory" {
				if err := os.Mkdir(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			for _, f := range tc.files {
				path := filepath.Join(dir, filepath.FromSlash(f.name))
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, fixtures[f.key], 0600); err != nil {
					t.Fatal(err)
				}
			}
			source, err := prepareOptionalAudio(dir, target, nil)
			if (err != nil) != tc.warn || (tc.kind == "" && source != "") || (tc.kind != "" && !strings.HasPrefix(source, tc.kind+" ")) {
				t.Fatalf("source=%q error=%v", source, err)
			}
			if tc.name == "two-compatible-lhas" && !strings.HasSuffix(source, filepath.Join("Game Media", "a.lha")) {
				t.Fatal(source)
			}
			if tc.kind == "" {
				if _, err := os.Stat(target); !os.IsNotExist(err) {
					t.Fatal("unexpected output", err)
				}
			} else {
				b, err := os.ReadFile(target)
				if err != nil || !bytes.Equal(b, fixtures["pack"]) {
					t.Fatalf("frozen pack differs: %v", err)
				}
			}
			t.Logf("selected %q", source)
		})
	}
}
