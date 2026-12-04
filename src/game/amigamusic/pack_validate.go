package amigamusic

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// Validate reads and decodes each page, verifying the track PCM digests.
// The warm-start check reads only the two metadata entries and ZIP headers.
func Validate(path string) error { _, err := inspectPack(path, true); return err }

func boundedDirectory(f *os.File, size int64) (*zip.Reader, error) {
	var end [22]byte
	if size < int64(len(end)) || size > maxPackBytes {
		return nil, errors.New("invalid music pack size")
	}
	if _, err := f.ReadAt(end[:], size-int64(len(end))); err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	count := le.Uint16(end[10:12])
	extent := int64(le.Uint32(end[12:16]))
	start := int64(le.Uint32(end[16:20]))
	if string(end[:4]) != "PK\x05\x06" || le.Uint32(end[4:8]) != 0 || le.Uint16(end[8:10]) != count || count < 2 || count > maxPackPages+2 || extent > 512<<10 || start+extent != size-22 || le.Uint16(end[20:]) != 0 {
		return nil, errors.New("invalid music pack ZIP directory")
	}
	z, err := zip.NewReader(f, size)
	if err != nil {
		return nil, err
	}
	if len(z.File) != int(count) {
		return nil, errors.New("music pack member count differs")
	}
	// Stage emits members in directory order. Reject bodies overlapping a
	// previous body or the central directory before reading any metadata.
	var previousEnd int64
	for _, entry := range z.File {
		offset, err := entry.DataOffset()
		if err != nil || offset < previousEnd || offset > start || entry.CompressedSize64 > uint64(start-offset) {
			return nil, fmt.Errorf("invalid music pack extent %q", entry.Name)
		}
		previousEnd = offset + int64(entry.CompressedSize64)
	}
	return z, nil
}

func readEntry(f *zip.File, limit int) ([]byte, error) {
	if f == nil || f.Method != zip.Store || !f.Mode().IsRegular() || f.UncompressedSize64 != f.CompressedSize64 || f.UncompressedSize64 > uint64(limit) {
		return nil, errors.New("invalid music pack member")
	}
	reader, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	b, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
	if err == nil && uint64(len(b)) != f.UncompressedSize64 {
		return nil, errors.New("music pack member size differs")
	}
	return b, err
}

func inspectPack(path string, full bool) (owned bool, err error) {
	return inspectForPlayback(path, full, nil)
}

func inspectForPlayback(path string, full bool, playback *PlaybackPack) (owned bool, err error) {
	st, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if !st.Mode().IsRegular() {
		return false, errors.New("expected a regular music pack")
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() {
		if playback == nil || err != nil {
			f.Close()
		}
	}()
	opened, err := f.Stat()
	if err != nil {
		return false, err
	}
	if !os.SameFile(opened, st) || opened.Size() != st.Size() {
		return false, errors.New("music pack changed during open")
	}
	z, err := boundedDirectory(f, st.Size())
	if err != nil {
		return false, err
	}
	members := make(map[string]*zip.File, len(z.File))
	for _, entry := range z.File {
		if members[entry.Name] != nil {
			return false, fmt.Errorf("duplicate music pack member %q", entry.Name)
		}
		members[entry.Name] = entry
	}
	b, err := readEntry(members["format.json"], 1024)
	if err != nil {
		return false, err
	}
	var id packHeader
	if json.Unmarshal(b, &id) != nil || id.Kind != packKind || id.Schema != packSchema {
		return false, errors.New("unrecognized music pack owner or schema")
	}
	raw, err := readEntry(members["manifest.json"], 1<<20)
	if err != nil {
		return true, err
	}
	if fingerprint(raw) != id.ManifestSHA256 {
		return true, errors.New("Amiga music manifest checksum differs")
	}
	var m packManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return true, err
	}
	if m.Renderer != rendererRevision || m.Source != catalogDigest || m.Module != moduleDigest || m.Profile != renderProfile ||
		m.Rate != sampleRate || m.Channels != 2 || len(m.Tracks) != 9 {
		return true, errors.New("stale or invalid Amiga music render profile")
	}
	seen := 2
	for song, t := range m.Tracks {
		if t.ID != song || !t.validBounds() || len(t.Pages) != (t.Frames+pageFrames-1)/pageFrames || !validDigest(t.PCM) {
			return true, fmt.Errorf("invalid song %d layout", song)
		}
		trackHash := sha256.New()
		for i, p := range t.Pages {
			name := pageName(song, i)
			entry := members[name]
			if p.Frames != min(pageFrames, t.Frames-i*pageFrames) || p.Bytes < 42 || p.Bytes > maxFLACBytes || !validDigest(p.SHA256) ||
				entry == nil || entry.Method != zip.Store || !entry.Mode().IsRegular() || entry.UncompressedSize64 != uint64(p.Bytes) || entry.CompressedSize64 != uint64(p.Bytes) || entry.CRC32 != p.CRC {
				return true, fmt.Errorf("invalid music page %s", name)
			}
			seen++
			if !full {
				continue
			}
			pcm, err := readPCMPage(entry, p)
			if err != nil {
				return true, fmt.Errorf("%s: %w", name, err)
			}
			trackHash.Write(pcm)
		}
		if full && hex.EncodeToString(trackHash.Sum(nil)) != t.PCM {
			return true, fmt.Errorf("song %d PCM checksum differs", song)
		}
	}
	if seen != len(members) {
		return true, errors.New("unexpected music pack members")
	}
	if playback != nil {
		playback.file = f
		playback.tracks = m.Tracks
		playback.members = members
	}
	return true, nil
}

func validDigest(s string) bool {
	if len(s) != sha256.Size*2 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}
