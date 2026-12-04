package amigamusic

import (
	"archive/zip"
	"fmt"
	"os"
)

// PlaybackPack retains the same descriptor whose directory and manifest passed validation.
type PlaybackPack struct {
	file    *os.File
	tracks  []track
	members map[string]*zip.File
}

const PageFrames = pageFrames
const PlaybackRate = sampleRate

func OpenPlayback(path string) (*PlaybackPack, error) {
	p := new(PlaybackPack)
	if _, err := inspectForPlayback(path, false, p); err != nil {
		return nil, err
	}
	return p, nil
}
func (p *PlaybackPack) Close() error { return p.file.Close() }
func (p *PlaybackPack) Bounds(id int) (Bounds, bool) {
	if id < 0 || id >= len(p.tracks) {
		return Bounds{}, false
	}
	t := p.tracks[id]
	return Bounds{t.FirstCompletionFrame, t.LoopStartFrame, t.LoopEndFrame}, true
}
func (p *PlaybackPack) ReadPage(id, index int) ([]byte, error) {
	if id < 0 || id >= len(p.tracks) || index < 0 || index >= len(p.tracks[id].Pages) {
		return nil, fmt.Errorf("invalid music page %d/%d", id, index)
	}
	return readPCMPage(p.members[pageName(id, index)], p.tracks[id].Pages[index])
}
func readPCMPage(entry *zip.File, p page) ([]byte, error) {
	encoded, err := readEntry(entry, maxFLACBytes)
	if err != nil {
		return nil, err
	}
	if fingerprint(encoded) != p.SHA256 {
		return nil, fmt.Errorf("FLAC checksum differs for %s", entry.Name)
	}
	return decodePage(encoded, p.Frames)
}
