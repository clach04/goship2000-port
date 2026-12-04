package amigamusic

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"path/filepath"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/internal/playerfile"
	"gunship2000-assets/internal/userpack"
)

const PackName = "amiga-music.g2pak"
const packKind = "goship2000.amiga-music"
const packSchema = 1
const rendererRevision = "dw-v332-pal-1"
const renderProfile = "PAL-3546895/50Hz/44100Hz-S16LE-LRRL/master32"
const moduleDigest = "e413a535e46f6bb1126dcabc5e27d6b5465014c0ffd6741f9cc355d01e5a5332"

// Semantic identity of the validated source pack, independent of ZIP compression.
const catalogDigest = "6d8bcb2d1b409aa47bf0ad6be772fd11d438221e8a20fa3c7575f146a42a815b"
const maxPackBytes = 160 << 20
const maxPackPages = 2048

type packHeader struct {
	Kind           string `json:"kind"`
	Schema         int    `json:"schema"`
	ManifestSHA256 string `json:"manifest_sha256"`
}

type packManifest struct {
	Renderer string  `json:"renderer_revision"`
	Source   string  `json:"source_catalog_sha256"`
	Module   string  `json:"module_sha256"`
	Profile  string  `json:"profile"`
	Rate     int     `json:"sample_rate"`
	Channels int     `json:"channels"`
	Tracks   []track `json:"tracks"`
}
type track struct {
	ID                   int    `json:"id"`
	Frames               int    `json:"frames"`
	FirstCompletionFrame int    `json:"first_completion_frame"`
	LoopStartFrame       int    `json:"loop_start_frame"`
	LoopEndFrame         int    `json:"loop_end_frame"`
	PCM                  string `json:"pcm_sha256"`
	Pages                []page `json:"pages"`
}
type page struct {
	Frames int    `json:"frames"`
	Bytes  int    `json:"bytes"`
	CRC    uint32 `json:"crc32"`
	SHA256 string `json:"flac_sha256"`
}

func pageName(song, i int) string { return fmt.Sprintf("song-%02d/%03d.flac", song, i) }
func fingerprint(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

// Ensure runs under the player-data owner's existing lock. The caller supplies
// the authenticated source from amigaaudio.Read. No original archive is opened.
func Ensure(source *amigaaudio.Prepared, target string, force bool, progress func(done, total int)) (bool, error) {
	if source == nil || source.Manifest.ModuleLength != 55904 || len(source.FrontBank) < 55904 || source.Manifest.ModuleSHA256 != moduleDigest {
		return false, errors.New("unsupported Amiga source music module")
	}
	raw, err := json.Marshal(source.Manifest)
	if err != nil || fingerprint(raw) != catalogDigest {
		return false, errors.New("unverified Amiga source catalogue")
	}
	module := source.FrontBank[:source.Manifest.ModuleLength]
	if fingerprint(module) != moduleDigest {
		return false, errors.New("Amiga source music checksum differs")
	}
	return ensureMusic(module, target, force, progress, RenderSong)
}

type songRenderer func([]byte, int, func([]int16) error) (Bounds, error)

func ensureMusic(module []byte, target string, force bool, progress func(int, int), render songRenderer) (bool, error) {
	before, err := os.Lstat(target)
	switch {
	case err == nil:
		owned, checkErr := inspectPack(target, false)
		if !owned {
			return false, amigaaudio.ProtectedDestination(target, checkErr)
		}
		if checkErr == nil && !force {
			return false, nil
		}
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return false, err
	}
	if progress != nil {
		progress(0, 10)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	stage, err := stageMusic(module, dir, render, progress)
	if err != nil {
		return false, err
	}
	defer os.Remove(stage)
	if err := Validate(stage); err != nil {
		return false, fmt.Errorf("validate staged Amiga music: %w", err)
	}
	if before == nil {
		if err := playerfile.MoveNew(stage, target); err != nil {
			return false, err
		}
		if err := userpack.SyncDir(dir); err != nil {
			return false, err
		}
	} else {
		current, err := os.Lstat(target)
		if err != nil {
			return false, err
		}
		if !os.SameFile(before, current) || before.Size() != current.Size() || !before.ModTime().Equal(current.ModTime()) {
			return false, errors.New("music destination changed while preparing")
		}
		if err := userpack.Replace(stage, target); err != nil {
			return false, err
		}
	}
	if progress != nil {
		progress(10, 10)
	}
	return true, nil
}

func stageMusic(module []byte, dir string, render songRenderer, progress func(int, int)) (string, error) {
	// userpack.Stage takes bounded, CRC-checked extents from one scratch file.
	// Only the current page needs to be in memory while encoding or publishing.
	scratch, err := os.CreateTemp(dir, ".amiga-music-pages-")
	if err != nil {
		return "", err
	}
	defer os.Remove(scratch.Name())
	defer scratch.Close()
	entries := userpack.Entries{}
	m := packManifest{Renderer: rendererRevision, Source: catalogDigest, Module: moduleDigest, Profile: renderProfile, Rate: sampleRate, Channels: 2}
	var offset int64
	for song := 0; song < 9; song++ {
		t := track{ID: song}
		pcm := make([]int16, 0, 2*pageFrames)
		h := sha256.New()
		flush := func() error {
			if len(pcm) == 0 {
				return nil
			}
			raw := pcmBytes(pcm)
			encoded, err := encodePage(pcm, raw)
			if err != nil {
				return err
			}
			p := page{Frames: len(pcm) / 2, Bytes: len(encoded), CRC: crc32.ChecksumIEEE(encoded), SHA256: fingerprint(encoded)}
			if len(entries) >= maxPackPages || offset+int64(p.Bytes) > maxPackBytes {
				return errors.New("music pack exceeds extent limits")
			}
			decoded, err := decodePage(encoded, p.Frames)
			if err != nil {
				return err
			}
			if !bytes.Equal(raw, decoded) {
				return errors.New("FLAC page differs from original stereo PCM")
			}
			name := pageName(song, len(t.Pages))
			if _, err := scratch.Write(encoded); err != nil {
				return err
			}
			entries[name] = userpack.Entry{Path: scratch.Name(), Offset: offset, Size: uint64(p.Bytes), CRC: p.CRC}
			offset += int64(p.Bytes)
			t.Pages = append(t.Pages, p)
			t.Frames += p.Frames
			h.Write(raw)
			pcm = pcm[:0]
			return nil
		}
		bounds, err := render(module, song, func(block []int16) error {
			if len(block)%2 != 0 {
				return errors.New("incomplete interleaved stereo frame")
			}
			for len(block) > 0 {
				n := min(len(block), cap(pcm)-len(pcm))
				pcm = append(pcm, block[:n]...)
				block = block[n:]
				if len(pcm) == cap(pcm) {
					if err := flush(); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return "", fmt.Errorf("render song %d: %w", song, err)
		}
		if err := flush(); err != nil {
			return "", err
		}
		t.FirstCompletionFrame = bounds.FirstCompletionFrame
		t.LoopStartFrame = bounds.LoopStartFrame
		t.LoopEndFrame = bounds.LoopEndFrame
		t.PCM = hex.EncodeToString(h.Sum(nil))
		if !t.validBounds() {
			return "", fmt.Errorf("song %d: render bounds differ from PCM", song)
		}
		m.Tracks = append(m.Tracks, t)
		if progress != nil {
			progress(song+1, 10)
		}
	}
	if err := scratch.Close(); err != nil {
		return "", err
	}
	manifest, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	header, err := json.Marshal(packHeader{Kind: packKind, Schema: packSchema, ManifestSHA256: fingerprint(manifest)})
	if err != nil {
		return "", err
	}
	entries["format.json"] = userpack.Value(header)
	entries["manifest.json"] = userpack.Value(manifest)
	return userpack.Stage(dir, entries)
}

func (t track) validBounds() bool {
	return t.Frames > 0 && t.Frames <= pageFrames*maxPackPages && t.FirstCompletionFrame > 0 && t.FirstCompletionFrame <= t.Frames && t.LoopStartFrame >= 0 && t.LoopStartFrame < t.LoopEndFrame && t.LoopEndFrame == t.Frames
}
