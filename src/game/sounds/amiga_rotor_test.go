package sounds

import (
	"testing"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/assets"
)

func syntheticRotorPack() *amigaaudio.Prepared {
	return &amigaaudio.Prepared{FrontBank: []byte{0xff, 0x7f, 0x80, 0x01}, FlightPCM: []byte{0x0, 0x7f}, Manifest: amigaaudio.Manifest{
		PALClock:   3546895,
		Helicopter: []amigaaudio.RotorLayer{{Descriptor: 0, Bias: 500, Reference: 308, Scale: 8, TargetVolume: 32, PeriodSlew: 100}, {Descriptor: 2, Bias: 500, Reference: 31, Scale: 16, TargetVolume: 32, PeriodSlew: 40}},
		Samples:    []amigaaudio.Sample{{ID: "first", Pool: "fe_snd.bin", Length: 4, Loop: &[2]int{0, 4}}, {ID: "second", Pool: "flight.s8", Length: 2, Loop: &[2]int{0, 2}}},
		Flight:     []amigaaudio.Descriptor{{Sample: "first", Words: 2, StopCount: -1}, {}, {Sample: "second", Words: 1, StopCount: -1}},
	}}
}
func TestAmigaRotorControlsAndReload(t *testing.T) {
	bank := syntheticRotorPack()
	r, err := newAmigaRotor(bank)
	if err != nil {
		t.Fatal(err)
	}
	// The authenticated source pack can be released independently after opening.
	bank.FrontBank[0] = 0
	if r.status().Active || r.sample() != 0 {
		t.Fatal("not stopped")
	}
	r.update(256, 15, 0)
	if s := r.status(); s.Periods != [2]int{916, 756} || s.Volumes != [2]int{15, 15} || !s.Active {
		t.Fatalf("initial %+v", s)
	}
	for n := 0; n < 10000; n++ {
		v := r.sample()
		i := int64(n) * 3546895 / (916 * assets.AudioSampleRate) % 4
		j := int64(n) * 3546895 / (756 * assets.AudioSampleRate) % 2
		want := 60*int([4]int8{-1, 127, -128, 1}[i]) + 60*int([2]int8{0, 127}[j])
		if v != float64(want) {
			t.Fatalf("sample %d: %v vs %d", n, v, want)
		}
	}
	before := r.voices
	r.update(288, 31, 13107)
	if s := r.status(); s.Periods != [2]int{877, 741} {
		t.Fatalf("slew %+v", s)
	}
	for i := range r.voices {
		if r.voices[i].next != before[i].next || r.voices[i].remaining != before[i].remaining {
			t.Fatal("lost DMA phase", i)
		}
	}
	r.update(0, -5, 32767)
	if s := r.status(); s.Periods != [2]int{0, 780} || s.Positions[0] != 0 || s.Volumes[0] != 0 {
		t.Fatal("zero input 0 / signed input 2", s)
	}
	r.update(256, 15, 0)
	if s := r.status(); s.Periods != [2]int{877, 780} || s.Positions[0] != 0 {
		t.Fatal("restart first layer", s)
	}
	r.reset()
	if s := r.status(); s != (AmigaRotorStatus{}) {
		t.Fatal("reset", s)
	}
	r.update(0, 0, 0)
	if r.status().Periods != [2]int{0, 996} {
		t.Fatal("flight layer 2 at zero collective")
	}
	r.reset()
	r.update(32767, 32767, 32767)
	if r.status().Periods != [2]int{124, 124} {
		t.Fatal("unsafe minimum period")
	}
}
func TestAmigaRotorRejectsIncompleteLoops(t *testing.T) {
	for _, damage := range []func(*amigaaudio.Prepared){
		func(b *amigaaudio.Prepared) { b.Manifest.Helicopter = nil },
		func(b *amigaaudio.Prepared) { b.Manifest.Samples[0].Loop = nil },
		func(b *amigaaudio.Prepared) { b.Manifest.Samples[0].Pool = "absent" },
		func(b *amigaaudio.Prepared) { b.Manifest.Samples[0].PoolOffset = 1 },
		func(b *amigaaudio.Prepared) { b.Manifest.Flight[2].StopCount = 5 },
		func(b *amigaaudio.Prepared) { b.Manifest.Flight[2].Words = 8 },
		func(b *amigaaudio.Prepared) { b.Manifest.Flight[0].Sample = "unmapped" },
	} {
		b := syntheticRotorPack()
		damage(b)
		if _, err := newAmigaRotor(b); err == nil {
			t.Fatal("accepted damaged loop")
		}
	}
}
func TestAmigaRotorCallbackAllocations(t *testing.T) {
	r, e := newAmigaRotor(syntheticRotorPack())
	if e != nil {
		t.Fatal(e)
	}
	if n := testing.AllocsPerRun(25, func() {
		r.update(256, 15, 13107)
		for i := 0; i < 512; i++ {
			r.sample()
		}
	}); n != 0 {
		t.Fatal(n)
	}
}

func TestAmigaRotorSpeechRejoinsAtPartnerReload(t *testing.T) {
	r, e := newAmigaRotor(syntheticRotorPack())
	if e != nil {
		t.Fatal(e)
	}
	r.update(256, 15, 13107)
	high, low := r.voices[0], r.voices[1]
	check := func(speech, paired bool) {
		t.Helper()
		hi, lo := high.sample(r.clock), low.sample(r.clock)
		l, rr := r.sampleStereo(speech)
		right := hi
		if paired {
			right += lo
		}
		if l != float64(hi+lo) || rr != float64(right) {
			t.Fatalf("frame %d: L/R %v/%v, high/low %d/%d, paired %t", r.frames, l, rr, hi, lo, paired)
		}
	}
	for i := 0; i < 20; i++ {
		check(false, true)
	}
	for i := 0; i < 50; i++ {
		check(true, false)
	}
	// The left partner keeps running while the right channel is missing.
	// Even several complete reloads after the speech ends cannot arm it.
	for i := 0; i < 50; i++ {
		check(false, false)
	}
	if r.right != rightAwaitUpdate {
		t.Fatal(r.right)
	}
	r.update(256, 15, 13107)
	if r.right != rightAwaitReload {
		t.Fatal(r.right)
	}
	for i := 0; i < 40; i++ {
		expected := r.right == rightAvailable || (low.next == 0 && low.remaining <= 0)
		check(false, expected)
	}
	if r.right != rightAvailable {
		t.Fatal("missed reload")
	}
	r.reset()
	r.update(0, 15, 0)
	for i := 0; i < 60; i++ {
		l, rr := r.sampleStereo(true)
		if l != rr || r.right != rightAvailable {
			t.Fatal("a spare hardware slot should preserve the second layer")
		}
	}
}

func TestAmigaRotorOnlyMappedSpeechClaimsRightSlot(t *testing.T) {
	// All values are independently distinguishable through the final mixer.
	b := syntheticRotorPack()
	b.FrontBank = []byte{10, 10, 10, 10}
	b.FlightPCM = []byte{40, 40}
	a := &assets.AudioAssets{GS2Digital: map[uint16]assets.AudioDigitalPlayback{
		0x33: {Clip: &assets.AudioClip{SampleRate: assets.AudioSampleRate, Samples: []int16{400, 400}}},
	}}
	p, e := NewAudioPlayer(a, DefaultAudioPreferences())
	if e != nil {
		t.Fatal(e)
	}
	defer p.Stop()
	p.SetDeviceClock(true)
	p.speech = &amigaSpeech{}
	p.speech.clips[14] = speechClip{[]int16{500, 500}, 1, 1}
	p.speech.clips[13] = speechClip{[]int16{600, 600}, 1, 1}
	p.amigaRotor, e = newAmigaRotor(b)
	if e != nil {
		t.Fatal(e)
	}
	p.rotorDrive.initialized = true
	p.amigaRotor.update(256, 15, 0)
	if err := p.PlayGS2Event(0x33, 0); err != nil {
		t.Fatal(err)
	}
	check := func(left, right int) {
		t.Helper()
		var out [2]float32
		p.RenderStereo(out[:], 1)
		if int(out[0]*32768) != left || int(out[1]*32768) != right {
			t.Fatalf("sample %v != [%d %d]", out, left, right)
		}
	}
	// PC fallback through the Amiga scheduler does not consume an original slot.
	check(3400, 3400)
	check(3400, 3400)
	p.PlayFlightSpeech(CargoDropped)
	p.PlayFlightSpeech(ObjectiveSighted)
	// Initial, final, queued-first and queued-final mapped speech frames.
	check(3500, 1100)
	check(3500, 1100)
	check(3600, 1200)
	check(3600, 1200)
	check(3000, 600)
	if p.amigaRotor.right != rightAwaitUpdate {
		t.Fatal("missing rearm boundary")
	}
}
