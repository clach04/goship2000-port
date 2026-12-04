package sounds

import (
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
)

func TestFrontEffectCommandScope(t *testing.T) {
	for want, cue := range []uint16{0x42, 0x24, 0x0d, 0x0e, 0x23, 0x13, 0x22, 0x21} {
		if program, ok := menuEffectProgram(cue); !ok || program != want {
			t.Errorf("%02x mapped to %d/%t", cue, program, ok)
		}
	}
	for _, cue := range []uint16{FilmLibraryEntry, 0x19, 0x20, 0xff} {
		if _, ok := menuEffectProgram(cue); ok {
			t.Errorf("out-of-scope cue %04x", cue)
		}
	}
}

func TestFilmLibraryRetainsPCRosterClip(t *testing.T) {
	p, err := NewAudioPlayer(&assets.AudioAssets{Clips: map[string]*assets.AudioClip{"gs4_23": {Samples: []int16{400, 270}, SampleRate: assets.AudioSampleRate}}}, DefaultAudioPreferences())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	p.PlayCue(FilmLibraryEntry)
	var v [4]float32
	p.RenderStereo(v[:], 2)
	if p.lastCue != 0x23 || v != [4]float32{400.0 / 32768, 400.0 / 32768, 270.0 / 32768, 270.0 / 32768} {
		t.Fatal(p.lastCue, v)
	}
}

func TestIntroEffectsProduceTimedPCMAndCancelOnOwnerChange(t *testing.T) {
	for _, edition := range []configuration.AudioEdition{configuration.EditionPC, configuration.EditionAmiga} {
		p, err := NewAudioPlayer(&assets.AudioAssets{}, DefaultAudioPreferences())
		if err != nil {
			t.Fatal(err)
		}
		p.prefs.Editions.Effects = edition
		p.fx = new(amigaEffects)
		p.fx.front[25] = []int16{1000, 2000, 3000, 4000}
		p.fx.front[45] = []int16{-1000, -2000, -3000, -4000}
		p.Sync("title", nil, false)
		p.PlayIntroAction(IntroLaunch, 1)
		p.PlayIntroAction(IntroLaunch, 3)
		p.PlayIntroAction(IntroImpact, 4)
		var pcm [12]float32
		p.RenderStereo(pcm[:], 6)
		want := [6]int{0, 1000, 2000, 1000, -1000, -2000}
		for i, s := range want {
			if edition == configuration.EditionPC {
				s = 0
			}
			if pcm[i*2] != float32(s*930/1000)/32768 || pcm[i*2+1] != float32(s*215/1000)/32768 {
				t.Fatalf("edition %s frame %d got %v", edition, i, pcm[2*i:2*i+2])
			}
		}
		p.PlayIntroAction(IntroLaunch, 2)
		p.Sync("office", nil, false)
		p.RenderStereo(pcm[:], 6)
		if pcm != [12]float32{} {
			t.Fatal("skipped title left pending or active sound", pcm)
		}
		p.Stop()
	}
}
