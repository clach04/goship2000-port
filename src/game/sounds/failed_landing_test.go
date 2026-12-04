package sounds

import (
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
)

func TestFailedLandingIndependentRoutesAndDuplicateRadio(t *testing.T) {
	for _, effects := range []bool{false, true} {
		for _, speech := range []bool{false, true} {
			p := effectsFixture(t)
			if !effects {
				p.prefs.Editions.Effects = configuration.EditionPC
			}
			if speech {
				p.speech = &amigaSpeech{}
				p.speech.clips[10] = speechClip{[]int16{1000, 1500}, 1, 10}
				p.playEditionDigital(0x3d, assets.AudioDigitalPlayback{})
			}
			if got := p.FailedLandingAudio(true, true, FlightListener{}); got != effects {
				t.Fatal("effect ownership", got, effects)
			}
			if (p.fx.landing.next != 0) != effects {
				t.Fatal("pending bursts", effects, speech)
			}
			if speech && (p.speech.radio.starts != 1 || p.speech.radio.active.key != 0x3d || p.speech.radio.count != 0) {
				t.Fatal("duplicate phrase 10")
			}
			data := make([]float32, 2)
			p.RenderStereo(data, 1)
			if (data[0] != 0) != speech || data[0] != data[1] {
				t.Fatal("radio PCM", effects, speech, data)
			}
		}
	}
	p := effectsFixture(t)
	p.fx = nil
	if p.FailedLandingAudio(true, true, FlightListener{}) {
		t.Fatal("missing bank consumed PC fallback")
	}
}

func TestFailedLandingSampleClockAndHandoff(t *testing.T) {
	p := effectsFixture(t)
	p.FailedLandingAudio(true, true, FlightListener{})
	const rate = 49716
	var pcm [512]float32
	var rendered int
	renderUntil := func(end int) {
		for rendered < end {
			n := min(256, end-rendered)
			p.RenderStereo(pcm[:2*n], n)
			rendered += n
		}
	}
	for i, ms := range []int{650, 851, 1033, 1212, 1391, 1575, 1750} {
		at := ms * rate / 1000
		renderUntil(at)
		if int(p.fx.status.Started) != i {
			t.Fatalf("early burst %d at %d", i, rendered)
		}
		p.FailedLandingAudio(false, false, FlightListener{})
		renderUntil(at + 1)
		if int(p.fx.status.Started) != i+1 || pcm[0] == 0 && pcm[1] == 0 {
			t.Fatalf("missing audible burst %d at %d", i, rendered)
		}
	}
	p.StopRotor()
	if p.fx.status.Active != 0 || p.fx.landing.next != 0 {
		t.Fatal("scene tail")
	}
	for _, cancel := range []func(){p.StopRotor, func() { p.SetSoundEffectsEnabled(false); p.SetSoundEffectsEnabled(true) }, p.ResetFlightEffectVoices} {
		p.FailedLandingAudio(true, false, FlightListener{})
		cancel()
		renderUntil(rendered + rate)
		if p.fx.status.Started != 7 || p.fx.landing.next != 0 {
			t.Fatal("stale burst after cancellation")
		}
	}
}

func TestLandingEditionIndependentOfOutput(t *testing.T) {
	p := effectsFixture(t)
	for _, change := range []func(){func() { p.SetSoundEffectsEnabled(false) }, func() { p.SetEffectsPaused(true) }, func() { p.SetDeviceClock(false) }} {
		change()
		if !p.AmigaLandingEffects() {
			t.Fatal("valid selected Amiga effects lost through output state")
		}
	}
	p.fx = nil
	if p.AmigaLandingEffects() {
		t.Fatal("unavailable pack selected the Amiga wreck presentation")
	}
}
