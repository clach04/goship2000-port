package amigamusic

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"gunship2000-assets/game/amigaaudio"
)

// Private qualification against the independently measured first completion
// and full-state repeat of the original score and reference audio device.
func TestOriginalMusicLoops(t *testing.T) {
	path := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if path == "" {
		t.Skip("requires a locally prepared original Amiga audio pack")
	}
	source, err := amigaaudio.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	module := source.FrontBank[:source.Manifest.ModuleLength]
	reference := [][3]int{
		{3841, 961, 4033}, {1793, 1, 1793}, {1537, 513, 2049},
		{2497, 193, 5185}, {257, 17, 273}, {1025, 33, 1057},
		{1025, 1, 1025}, {2305, 1, 2305}, {2881, 385, 6145},
	}
	for song, r := range reference {
		t.Run(fmt.Sprint(song), func(t *testing.T) {
			var blocks [][32]byte
			b, err := RenderSong(module, song, func(p []int16) error {
				blocks = append(blocks, blockDigest(p))
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			expected := Bounds{r[0] * tickFrames, r[1] * tickFrames, r[2] * tickFrames}
			if b != expected || len(blocks) != r[2] {
				t.Fatalf("got %+v (%d ticks), expected %+v", b, len(blocks), expected)
			}
			start, period := r[1], r[2]-r[1]
			s, err := newScore(module, song)
			if err != nil {
				t.Fatal(err)
			}
			live := performance{score: s, paula: paula{memory: module}}
			var pcm [tickFrames * 2]int16
			// Compare the stored intro and three complete applications of the stored
			// loop (two splices) against naturally continued DMA and score state.
			for tick := 0; tick < start+3*period; tick++ {
				if _, err := live.advance(pcm[:]); err != nil {
					t.Fatal(err)
				}
				index := tick
				if tick >= start {
					index = start + (tick-start)%period
				}
				if blockDigest(pcm[:]) != blocks[index] {
					t.Fatalf("splice differs at tick %d, stored tick %d", tick+1, index+1)
				}
			}
			if song == 3 || song == 8 {
				diff := 0
				for i := 0; i < period/2; i++ {
					if blocks[start+i] != blocks[start+period/2+i] {
						diff++
					}
				}
				if diff == 0 {
					t.Fatal("half-cycle negative control did not distinguish channel phase")
				}
				t.Logf("wrong half-cycle differs on %d/%d tick blocks", diff, period/2)
			}
			if song == 0 && blocks[0] == blocks[start] {
				t.Fatal("replaying the intro at the loop point should differ")
			}
			t.Logf("first %d, start %d, end %d frames; %d uninterrupted ticks matched", b.FirstCompletionFrame, b.LoopStartFrame, b.LoopEndFrame, start+3*period)
		})
	}

}

func blockDigest(stereo []int16) [32]byte {
	var le [tickFrames * 4]byte
	for i, v := range stereo {
		binary.LittleEndian.PutUint16(le[i*2:], uint16(v))
	}
	return sha256.Sum256(le[:])
}

func TestRenderLimits(t *testing.T) {
	// At 127 ticks per duration unit, five 32-unit notes exceed the
	// supported render budget. There are no wraps within that budget.
	module := syntheticScore(0xa0, 0xff, 0x04, 0x04, 0x04, 0x04, 0x04, 0x80)
	module[scoreDirectory] = 127
	ticks := 0
	_, err := RenderSong(module, 0, func([]int16) error { ticks++; return nil })
	if err == nil || !strings.Contains(err.Error(), "no verified cycle") || ticks != 16384 {
		t.Fatalf("after %d ticks: %v", ticks, err)
	}
	stop := errors.New("output failed")
	_, err = RenderSong(module, 0, func([]int16) error { return stop })
	if !errors.Is(err, stop) {
		t.Fatalf("expected destination error, got %v", err)
	}
	if _, err = RenderSong(module, 0, nil); err == nil {
		t.Fatal("missing destination accepted")
	}
}
