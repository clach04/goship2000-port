package amigaaudio

import (
	"archive/zip"
	"bytes"
	"errors"
	"testing"
)

func TestZIPRequiresGameEvidence(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []string
		want    error
	}{
		{"unrelated", []string{"other/notes.txt"}, ErrUnrelated},
		{"one-name-collision", []string{"other/fe_snd.bin"}, ErrUnrelated},
		{"named-incompatible-pair", []string{"game/FE_SND.BIN", "game/FLT_SND.BIN"}, ErrUnsupported},
		{"identified-incomplete", []string{"Gunship2000CD32.slave", "data/fe_snd.bin"}, ErrUnsupported},
		{"packed-flight", []string{"data/fe_snd.bin", "data/crn_flt_snd.bin", "Gunship2000.slave"}, ErrUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			z := zip.NewWriter(&b)
			for _, name := range tc.entries {
				f, err := z.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.Write([]byte("fixture")); err != nil {
					t.Fatal(err)
				}
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			p := adfTestFile(t, t.TempDir(), "renamed.zip", b.Bytes())
			_, err := ReadZIPBanks(p, func() { t.Fatal("unavailable banks triggered progress") })
			if !errors.Is(err, tc.want) || tc.want == ErrUnsupported && errors.Is(err, ErrUnrelated) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
		})
	}
}
