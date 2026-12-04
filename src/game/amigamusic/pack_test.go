package amigamusic

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/internal/userpack"
)

// Synthetic PCM deliberately distinguishes the channels, with a split emit,
// two page boundaries and a short final FLAC frame. No game data is needed.
func syntheticSong(_ []byte, song int, emit func([]int16) error) (Bounds, error) {
	n := 123 + song
	if song == 0 {
		n = 2*pageFrames + 17
	}
	samples := make([]int16, 2*n)
	for i := 0; i < n; i++ {
		samples[2*i] = int16(i*31 + song)
		samples[2*i+1] = int16(-i*29 - song - 1)
	}
	bounds := Bounds{FirstCompletionFrame: n - 5, LoopStartFrame: 23, LoopEndFrame: n}
	if err := emit(samples[:74]); err != nil {
		return Bounds{}, err
	}
	return bounds, emit(samples[74:])
}

func testBuild(t *testing.T, path string, force bool) {
	t.Helper()
	var steps []int
	built, err := ensureMusic(nil, path, force, func(done, total int) {
		if total != 10 || done != len(steps) {
			t.Fatalf("progress %d/%d after %v", done, total, steps)
		}
		steps = append(steps, done)
	}, syntheticSong)
	if err != nil || !built || len(steps) != 11 {
		t.Fatalf("build %v, %v, steps %v", built, err, steps)
	}
}

func contents(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMusicPackPagesAndWarmReuse(t *testing.T) {
	path := filepath.Join(t.TempDir(), PackName)
	testBuild(t, path, false)
	first := contents(t, path)
	if err := Validate(path); err != nil {
		t.Fatal(err)
	}
	unused := func([]byte, int, func([]int16) error) (Bounds, error) {
		t.Fatal("warm startup invoked renderer")
		return Bounds{}, nil
	}
	if built, err := ensureMusic(nil, path, false, nil, unused); built || err != nil {
		t.Fatalf("warm %v %v", built, err)
	}
	z, err := userpack.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := z.Get("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m packManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for i, track := range m.Tracks {
		var want, got []byte
		b, err := syntheticSong(nil, i, func(s []int16) error { want = append(want, pcmBytes(s)...); return nil })
		if err != nil {
			t.Fatal(err)
		}
		if track.ID != i || track.LoopStartFrame != b.LoopStartFrame || track.LoopEndFrame != b.LoopEndFrame || track.FirstCompletionFrame != b.FirstCompletionFrame || track.Frames != len(want)/4 {
			t.Fatalf("song %d bounds %+v", i, track)
		}
		for j, page := range track.Pages {
			encoded, err := z.Get(pageName(i, j))
			if err != nil {
				t.Fatal(err)
			}
			pcm, err := decodePage(encoded, page.Frames)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, pcm...)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("song %d concatenated stereo PCM differs", i)
		}
	}
	testBuild(t, path, true)
	if !bytes.Equal(first, contents(t, path)) {
		t.Fatal("forced rebuild changed pack bytes")
	}
}

func TestMusicPageRejectsDamage(t *testing.T) {
	samples := []int16{-32768, 32767, 1, -1, 42, 704, 0, -8}
	encoded, err := encodePage(samples, pcmBytes(samples))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		data []byte
		n    int
	}{
		{"truncated", encoded[:len(encoded)-1], 4}, {"appended", append(bytes.Clone(encoded), 1), 4}, {"frameCount", encoded, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := decodePage(test.data, test.n); err == nil {
				t.Fatal("invalid page accepted")
			}
		})
	}
	for _, n := range []int{1, 15, 16, 4095, 4096, 4097} {
		pcm := make([]int16, 2*n)
		pcm[len(pcm)-1] = -32768
		raw := pcmBytes(pcm)
		b, err := encodePage(pcm, raw)
		if err != nil {
			t.Fatalf("%d: %v", n, err)
		}
		got, err := decodePage(b, n)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatalf("%d: PCM mismatch %v", n, err)
		}
	}
}

func TestMusicPackIntegrityAndRepair(t *testing.T) {
	path := filepath.Join(t.TempDir(), PackName)
	testBuild(t, path, false)
	good := contents(t, path)
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	var offset int64
	for _, f := range z.File {
		if f.Name == pageName(0, 0) {
			offset, err = f.DataOffset()
			if err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if offset == 0 {
		t.Fatal("page not found")
	}
	bad := bytes.Clone(good)
	bad[offset+42] ^= 1
	if err := os.WriteFile(path, bad, 0600); err != nil {
		t.Fatal(err)
	}
	if owned, err := inspectPack(path, false); !owned || err != nil {
		t.Fatalf("quick should read metadata only: %v %v", owned, err)
	}
	if err := Validate(path); err == nil {
		t.Fatal("full check ignored corrupt page")
	}
	testBuild(t, path, true)
	if !bytes.Equal(contents(t, path), good) {
		t.Fatal("page repair changed pack")
	}
	for _, tc := range []struct {
		name   string
		change func(*packManifest)
	}{
		{"old renderer", func(m *packManifest) { m.Renderer = "old" }},
		{"other source", func(m *packManifest) { m.Source = fingerprint(nil) }},
		{"invalid loop", func(m *packManifest) { m.Tracks[0].LoopStartFrame = m.Tracks[0].LoopEndFrame }},
		{"missing page", func(m *packManifest) { m.Tracks[0].Pages = m.Tracks[0].Pages[:1] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := userpack.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := entries.Get("manifest.json")
			if err != nil {
				t.Fatal(err)
			}
			var m packManifest
			if err := json.Unmarshal(raw, &m); err != nil {
				t.Fatal(err)
			}
			tc.change(&m)
			raw, err = json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			h, err := json.Marshal(packHeader{Kind: packKind, Schema: packSchema, ManifestSHA256: fingerprint(raw)})
			if err != nil {
				t.Fatal(err)
			}
			entries["manifest.json"] = userpack.Value(raw)
			entries["format.json"] = userpack.Value(h)
			stage, err := userpack.Stage(filepath.Dir(path), entries)
			if err != nil {
				t.Fatal(err)
			}
			if err := userpack.Replace(stage, path); err != nil {
				t.Fatal(err)
			}
			if owned, err := inspectPack(path, false); !owned || err == nil {
				t.Fatalf("invalid manifest %v %v", owned, err)
			}
			testBuild(t, path, false)
			if !bytes.Equal(contents(t, path), good) {
				t.Fatal("automatic repair differed")
			}
		})
	}
}

func TestMusicOwnershipAndInterruption(t *testing.T) {
	// Exit after an actual page write to simulate losing the process without
	// executing any cleanup defer. The parent owns the isolated target.
	if target := os.Getenv("GOSHIP_TEST_INTERRUPT_MUSIC_TARGET"); target != "" {
		_, _ = ensureMusic(nil, target, true, func(done, total int) {
			if done == 1 {
				os.Exit(73)
			}
		}, syntheticSong)
		t.Fatal("process did not interrupt")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, PackName)
	testBuild(t, path, false)
	good := contents(t, path)
	cmd := exec.Command(os.Args[0], "-test.run=^TestMusicOwnershipAndInterruption$")
	cmd.Env = append(os.Environ(), "GOSHIP_TEST_INTERRUPT_MUSIC_TARGET="+path)
	var exit *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exit) || exit.ExitCode() != 73 {
		t.Fatalf("interrupted child %v", err)
	}
	if !bytes.Equal(contents(t, path), good) {
		t.Fatal("interruption changed authority")
	}
	testBuild(t, path, true)
	if !bytes.Equal(contents(t, path), good) {
		t.Fatal("restart changed pack")
	}
	fail := func([]byte, int, func([]int16) error) (Bounds, error) {
		return Bounds{}, errors.New("injected render failure")
	}
	if built, err := ensureMusic(nil, path, true, nil, fail); built || err == nil || !bytes.Equal(contents(t, path), good) {
		t.Fatal("failed render replaced valid predecessor")
	}
	foreign := []byte("existing unrelated contents")
	if err := os.WriteFile(path, foreign, 0600); err != nil {
		t.Fatal(err)
	}
	if built, err := ensureMusic(nil, path, true, nil, syntheticSong); built || err == nil || !bytes.Equal(contents(t, path), foreign) {
		t.Fatal("unrecognized file replaced")
	}
	// Unrelated file appears after the initial absence check, before MoveNew.
	other := filepath.Join(dir, "other.g2pak")
	built, err := ensureMusic(nil, other, false, func(done, total int) {
		if done == 9 {
			if err := os.WriteFile(other, foreign, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}, syntheticSong)
	if built || err == nil || !bytes.Equal(contents(t, other), foreign) {
		t.Fatal("failed no-overwrite publication")
	}
}

func TestMusicRequiresValidatedSource(t *testing.T) {
	for _, s := range []*amigaaudio.Prepared{nil, {}} {
		if built, err := Ensure(s, filepath.Join(t.TempDir(), PackName), false, nil); built || err == nil {
			t.Fatal("invalid source accepted")
		}
	}
}
