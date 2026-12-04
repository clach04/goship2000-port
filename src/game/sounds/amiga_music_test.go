package sounds

import (
	"encoding/binary"
	"math"
	"testing"

	"gunship2000-assets/game/amigamusic"
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
)

func TestEditionRoutes(t *testing.T) {
	for mask := 0; mask < 16; mask++ {
		e := configuration.UniformEditions(configuration.EditionPC)
		for bit, p := range []*configuration.AudioEdition{&e.Music, &e.Effects, &e.Speech, &e.Rotor} {
			if mask&(1<<bit) != 0 {
				*p = configuration.EditionAmiga
			}
		}
		for _, ready := range []bool{false, true} {
			for _, speechReady := range []bool{false, true} {
				for _, rotorReady := range []bool{false, true} {
					for _, fxReady := range []bool{false, true} {
						got := availableEditions(e, ready, fxReady, speechReady, rotorReady)
						want := configuration.UniformEditions(configuration.EditionPC)
						if ready && mask&1 != 0 {
							want.Music = configuration.EditionAmiga
						}
						if fxReady && mask&2 != 0 {
							want.Effects = configuration.EditionAmiga
						}
						if speechReady && mask&4 != 0 {
							want.Speech = configuration.EditionAmiga
						}
						if rotorReady && mask&8 != 0 {
							want.Rotor = configuration.EditionAmiga
						}
						if got != want {
							t.Fatalf("mask %d music %t speech %t: %+v", mask, ready, speechReady, got)
						}
					}
				}
			}
		}
	}
	for e, song := range []int{8, 7, 6, 5, 0, 3, 4, 2} {
		if got := gs4MusicRoute(uint16(0x19 + e)); got != (musicRoute{mappedResource, song}) {
			t.Fatal(got)
		}
	}
	if ownerMusicRoute("title").outcome != pcFallback || ownerMusicRoute("logo").outcome != pcFallback || ownerMusicRoute("silent").outcome != intentionalSilence || gs4MusicRoute(0x18).outcome != unresolvedMapping {
		t.Fatal("owner routes")
	}
}
func TestStereoMusicClockAndBoundaries(t *testing.T) {
	const end = amigamusic.PageFrames + 290
	const intro = 99
	m := &amigaMusic{warm: map[pageKey]*stereoPage{}, requests: make(chan pageKey, 8)}
	m.bounds[0] = amigamusic.Bounds{FirstCompletionFrame: 2000, LoopStartFrame: intro, LoopEndFrame: end}
	for n := 0; n < 2; n++ {
		k := pageKey{0, n}
		pcm := make([]byte, 4*min(end-n*amigamusic.PageFrames, amigamusic.PageFrames))
		for i := 0; i < len(pcm)/4; i++ {
			v := int16(2000 * math.Sin(float64(n*amigamusic.PageFrames+i)*.012))
			binary.LittleEndian.PutUint16(pcm[4*i:], uint16(v))
			binary.LittleEndian.PutUint16(pcm[4*i+2:], uint16(730-v))
		}
		m.warm[k] = &stereoPage{k, pcm}
	}
	m.start(0, true, false)
	for i := 0; i < 150000; i++ {
		pos := i * amigamusic.PlaybackRate / assets.AudioSampleRate
		if pos >= end {
			pos = intro + (pos-end)%(end-intro)
		}
		if m.frame != pos {
			t.Fatalf("frame %d: %d != %d", i, m.frame, pos)
		}
		l, r := m.next()
		if math.Abs(l+r-730) > 0.001 || math.IsNaN(l) {
			t.Fatalf("stereo at %d: %f %f", i, l, r)
		}
		if pos > intro+10 && pos < end-10 {
			at := float64(pos) + float64((int64(i)*amigamusic.PlaybackRate)%assets.AudioSampleRate)/assets.AudioSampleRate
			if math.Abs(l-2000*math.Sin(at*.012)) > 2 {
				t.Fatalf("signal at %d: %f", i, l)
			}
		}
	}
	if m.starved != 0 {
		t.Fatal(m.starved)
	}
	m.start(0, false, false)
	for !m.finished {
		m.next()
	}
	if m.frame != 2000 {
		t.Fatal(m.frame)
	}
}
