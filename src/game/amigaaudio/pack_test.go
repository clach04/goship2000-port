package amigaaudio

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"gitlab.com/mischmasch/lhago"
	"gunship2000-assets/internal/userpack"
	"os"
	"path/filepath"
	"testing"
)

func TestRejectUnrelatedArchiveWithoutPublishing(t *testing.T) {
	dir := t.TempDir()
	archive, target := filepath.Join(dir, "other.LHA"), filepath.Join(dir, PackName)
	old := []byte("existing destination")
	if err := os.WriteFile(target, old, 0600); err != nil {
		t.Fatal(err)
	}
	// Valid, empty LHA terminator; too short to identify a compatible game.
	if err := os.WriteFile(archive, []byte{0}, 0600); err != nil {
		t.Fatal(err)
	}
	if err := Prepare(archive, target); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("expected unrelated archive, got %v", err)
	}
	after, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(after, old) {
		t.Fatal("failed preparation replaced a target", err)
	}
}

func TestOriginalAGAArchive(t *testing.T) {
	path := os.Getenv("GOSHIP_AMIGA_LHA")
	if path == "" {
		t.Skip("set GOSHIP_AMIGA_LHA to a private, compatible installation archive")
	}
	dir := t.TempDir()
	archive := filepath.Join(dir, "A different name.LHA")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(archive, original, 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, PackName)
	if err = Prepare(archive, target); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err = Prepare(archive, target); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatal("non-deterministic pack", err)
	}
	if got := digest(first); got != "90f52f435901ad60d5ee91f15a642313b40d04a003dad978b8ea234b5687d5fc" {
		t.Fatalf("pack differs from frozen AGA.2 delivery: %s", got)
	}
	assets, err := ReadLHABanks(archive, nil)
	if err != nil || len(assets) != 2 {
		t.Fatal("expected exactly two verified banks", err)
	}
	type member struct {
		name string
		data []byte
	}
	repack := func(t *testing.T, files []member) string {
		t.Helper()
		var buf bytes.Buffer
		w := lhago.NewWriter(&buf)
		for _, file := range files {
			out, err := w.Create(file.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = out.Write(file.data); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(t.TempDir(), "repacked.LHA")
		if err := os.WriteFile(name, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		return name
	}
	bankFiles := []member{{"different/layout/FE_SND.BiN", assets[frontPool]}, {"FLT_SND.BIN", assets["flt_snd.bin"]}}
	cases := []struct {
		name    string
		members []member
	}{
		{"stored-LH0-banks-without-executables", bankFiles},
		{"modified-executables-and-unrelated-files", append([]member{{"gs", []byte("altered front-end")}, {"Game/gs2.run", []byte("different flight executable")}, {"data/extras.txt", []byte("repacked")}}, bankFiles...)},
		{"renamed-bank-members", []member{{"DATA1", assets[frontPool]}, {"DATA2", assets["flt_snd.bin"]}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			other := repack(t, tc.members)
			otherPack := filepath.Join(t.TempDir(), PackName)
			if err := Prepare(other, otherPack); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(otherPack)
			if err != nil || !bytes.Equal(first, got) {
				t.Fatal("different pack from same banks", err)
			}
		})
	}
	t.Run("unknown-audio-with-valid-LHA-CRC", func(t *testing.T) {
		damaged := bytes.Clone(assets["flt_snd.bin"])
		damaged[len(damaged)/2] ^= 0x10
		other := repack(t, []member{bankFiles[0], {"FLT_SND.BIN", damaged}})
		if err := Prepare(other, target); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("expected bank identity rejection: %v", err)
		}
		got, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(first, got) {
			t.Fatal("failed preparation changed target", err)
		}
	})
	t.Run("well-formed-unrelated-LHA", func(t *testing.T) {
		other := repack(t, []member{{"not-gunship", []byte("unrelated member in a valid LHA")}})
		_, err := ReadLHABanks(other, func() { t.Fatal("unexpected recognition callback") })
		if !errors.Is(err, ErrUnrelated) {
			t.Fatalf("expected unrelated archive: %v", err)
		}
	})
	t.Run("unrelated-existing-target", func(t *testing.T) {
		target := filepath.Join(dir, "unrelated.g2pak")
		old := []byte("existing unrelated content")
		if err := os.WriteFile(target, old, 0600); err != nil {
			t.Fatal(err)
		}
		if err := Prepare(archive, target); err == nil {
			t.Fatal("overwrote unrelated target")
		}
		got, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(got, old) {
			t.Fatal("changed unrelated target", err)
		}
	})
	t.Run("well-formed-changed-selector", func(t *testing.T) {
		entries, err := userpack.Open(target)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := entries.Get("manifest.json")
		if err != nil {
			t.Fatal(err)
		}
		var m Manifest
		if err = json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		m.Speech[0].Descriptors[0] = (m.Speech[0].Descriptors[0] + 1) % len(m.Flight)
		raw, err = json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		entries["manifest.json"] = userpack.Value(raw)
		altered, err := userpack.Stage(dir, entries)
		if err != nil {
			t.Fatal(err)
		}
		if err = Validate(altered); err == nil {
			t.Fatal("accepted changed speech despite valid ZIP CRC")
		}
	})
	t.Run("corrupt-member-preserves-pack", func(t *testing.T) {
		bad := append([]byte(nil), original...)
		// Walk this level-1 installation's base headers without decoding.
		// Flip compressed flt_snd.bin body data after its extensions.
		changed := false
		for p := 0; p < len(bad) && bad[p] != 0; {
			base := p + int(bad[p]) + 2
			end := base + int(binary.LittleEndian.Uint32(bad[p+7:]))
			if string(bad[p+22:p+22+int(bad[p+21])]) == "flt_snd.bin" {
				bad[end-8] ^= 0x40
				changed = true
				break
			}
			p = end
		}
		if !changed {
			t.Fatal("flt_snd.bin not found in test installation")
		}
		if err := os.WriteFile(archive, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if err := Prepare(archive, target); err == nil {
			t.Fatal("accepted corrupt LHA member")
		}
		retained, err := os.ReadFile(target)
		if err != nil || !bytes.Equal(retained, first) {
			t.Fatal("lost valid previous pack", err)
		}
	})
	t.Run("source-unavailable", func(t *testing.T) {
		if err := os.Remove(archive); err != nil {
			t.Fatal(err)
		}
		if err := Validate(target); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("physical-corruption", func(t *testing.T) {
		bad := append([]byte(nil), first...)
		bad[1024] ^= 0x20
		copyPath := filepath.Join(dir, "damaged.g2pak")
		if err := os.WriteFile(copyPath, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if err := Validate(copyPath); err == nil {
			t.Fatal("accepted damaged pack")
		}
	})
}
