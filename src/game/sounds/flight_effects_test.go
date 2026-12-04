package sounds

import (
	"gunship2000-assets/game/configuration"
	"testing"
)

func TestFlightEffectOccurrenceResolutionAndPCM(t *testing.T) {
	for _, test := range []struct {
		name   string
		cue    uint16
		action FlightAction
		model  byte
		row    int
	}{
		{"descending", 4, 0, 0, 31}, {"climbing", 5, 0, 0, 32}, {"chaff", 10, 0, 0, 30}, {"flare", 0x2a, 0, 0, 30},
		{"short", 7, ShortRelease, 0, 21}, {"pod", 7, TrackedRelease, 0, 22}, {"guided", 8, TrackedRelease, 0, 22}, {"rocket", 9, TrackedRelease, 0, 22}, {"hostile gun", 0x29, ShortRelease, 0, 21},
		{"other gun", 0, ShortRelease, 0, 21}, {"other tracked release", 0, TrackedRelease, 0, 22}, {"successful bay", 0, BayToggled, 0, 17},
		{"falling aircraft wreck", 0, AircraftWreck, 0, 19}, {"guided contact", 0x11, TrackedContact, 0, 19}, {"designated rocket contact", 0x10, TrackedContact, 0, 19}, {"tracked terrain", 0, TrackedContact, 0, 19}, {"target death", 0x10, TargetLoss, 46, 19}, {"hangar other credit", 15, TargetLoss, 46, 19},
		{"tracer", 0x10, ShortContact, 0, -2}, {"scanned rocket", 16, 0, 0, -1}, {"PC terminal", 0x11, 0, 0, -1}, {"PC death sequence", 0x28, 0, 0, -1}, {"unknown target", 0xf, TargetLoss, 97, -1}, {"other target", 0x10, TargetLoss, 33, -1}, {"unknown subtype", 7, 0, 0, -1},
		{"rejected bay", 3, 0, 0, -1}, {"threat beep", 6, 0, 0, -1}, {"message", 0x14, 0, 0, -1}, {"F9", 0x17, 0, 0, -1}, {"attached", 0x18, 0, 0, -1}, {"cow", 0x25, TargetLoss, 33, -1}, {"camel", 0x27, TargetLoss, 24, -1}, {"penguin", 0x4a, TargetLoss, 210, -1}, {"loader", 0x15, 0, 0, -1},
	} {
		t.Run(test.name, func(t *testing.T) {
			p := effectsFixture(t)
			q := FlightOccurrence{Action: test.action, Model: test.model}
			if got := p.DispatchFlightEffect(test.cue, q, FlightListener{}); got != (test.row != -1) {
				t.Fatalf("handled %v", got)
			}
			if test.row >= 0 {
				if v := p.fx.voices[0]; !v.active || v.row != test.row {
					t.Fatal(v)
				}
			} else if p.fx.status.Active != 0 {
				t.Fatal("unexpected allocation")
			}
			pcm := make([]float32, 256)
			p.RenderStereo(pcm, len(pcm)/2)
			var left, right bool
			for i := 0; i < len(pcm); i += 2 {
				left = left || pcm[i] != 0
				right = right || pcm[i+1] != 0
			}
			if left != (test.row >= 0) || right != (test.row >= 0 && test.row != 31 && test.row != 32) {
				t.Fatal(left, right)
			}
			p.prefs.Editions.Effects = configuration.EditionPC
			if p.DispatchFlightEffect(test.cue, q, FlightListener{}) {
				t.Fatal("PC override")
			}
			p.fx = nil
			p.prefs.Editions.Effects = configuration.EditionAmiga
			if p.DispatchFlightEffect(test.cue, q, FlightListener{}) {
				t.Fatal("missing-resource override")
			}
		})
	}
}

func TestFlightSourceSelectionLifetimeAndPhase(t *testing.T) {
	p := effectsFixture(t)
	l := FlightListener{ShaftAudible: true}
	src := []FlightSource{
		{Kind: FormationAircraft, Owner: -2}, {Kind: FormationAircraft, Owner: -3}, {Kind: FormationAircraft, Owner: -4},
		{Kind: OtherHelicopter, Owner: -5}, {Kind: OtherAircraft, Owner: -6}, {Kind: TrackedInFlight, Owner: 4},
	}
	src[2].Point.World[0] = 3000
	owners := func() map[int]effectVoice {
		r := map[int]effectVoice{}
		for _, v := range p.fx.voices {
			if v.active && !v.releasing {
				r[v.owner] = v
			}
		}
		return r
	}
	p.UpdateFlightSources(l, src, nil)
	if m := owners(); len(m) != 2 || m[-6].period != 1280 || m[4].period != 1536 {
		t.Fatal(m)
	}
	p.prefs.FormationAmbience = true
	p.UpdateFlightSources(l, src, nil)
	if m := owners(); len(m) != 4 || m[-2].row != 0 || m[-3].row != 0 || m[-4].active {
		t.Fatal(m)
	}
	var pcm [256]float32
	p.RenderStereo(pcm[:], 128)
	started := p.fx.status.Started
	a := owners()[-2]
	p.UpdateFlightSources(l, src, nil)
	b := owners()[-2]
	if p.fx.status.Started != started || a.phase != b.phase || a.index != b.index {
		t.Fatal("repeated owner restarted")
	}
	src[0].Point.World[0] = 10000
	l.ShaftAudible = false
	p.UpdateFlightSources(l, src, nil)
	if m := owners(); m[-2].active || m[-4].active {
		t.Fatalf("third owner started over outgoing ramp: %v", m)
	}
	p.RenderStereo(pcm[:], 128)
	p.UpdateFlightSources(l, src, nil)
	if m := owners(); m[-2].active || !m[-4].active || !m[-5].active {
		t.Fatal(m)
	}
	p.prefs.Editions.Effects = configuration.EditionPC
	p.UpdateFlightSources(l, src, nil)
	if m := owners(); len(m) != 2 || !m[-3].active || !m[-4].active {
		t.Fatal(m)
	}
	p.UpdateFlightSources(l, nil, nil)
	p.RenderStereo(pcm[:], 128)
	if p.fx.status.Active != 0 {
		t.Fatal("stale after retirement")
	}
}

func TestFlightProjectileDopplerRegisterAndTerminalOwnership(t *testing.T) {
	p := effectsFixture(t)
	l := FlightListener{}
	source := FlightPoint{World: [3]int32{1000, 0, -1800}, Speed: 500}
	// Original moving-source trace, 0x6fa4 at PAL CIA tick zero.
	if got := l.movingPeriod(source, 1536); got != 1373 {
		t.Fatal(got)
	}
	p.DispatchFlightEffect(8, FlightOccurrence{Action: TrackedRelease, Owner: 5}, l)
	p.UpdateFlightSources(l, []FlightSource{{Point: source, Kind: TrackedInFlight, Owner: 5}}, []int{5})
	if p.fx.status.Started != 1 || p.fx.voices[0].row != 22 {
		t.Fatal("release head displaced")
	}
	var pcm [512]float32
	p.RenderStereo(pcm[:], 256)
	p.UpdateFlightSources(l, []FlightSource{{Point: source, Kind: TrackedInFlight, Owner: 5}}, []int{5})
	if v := p.fx.voices[0]; v.row != 1 || v.period != 1373 || v.left <= v.right {
		t.Fatal(v)
	}
	p.DispatchFlightEffect(0x10, FlightOccurrence{Action: TrackedContact, Owner: 5}, l)
	p.DispatchFlightEffect(0x10, FlightOccurrence{Action: TargetLoss, Model: 46}, l)
	n := 0
	for _, v := range p.fx.voices {
		if v.active && v.row == 19 {
			n++
		}
	}
	if n != 2 {
		t.Fatal("contact and target loss merged", n)
	}
	p.ResetFlightEffectVoices()
	p.RenderStereo(pcm[:], 256)
	for _, s := range pcm {
		if s != 0 {
			t.Fatal("stale sound")
		}
	}
}

func TestFlightLaunchHeadSlotLifetime(t *testing.T) {
	l := FlightListener{}
	p := effectsFixture(t)
	var pcm [200]float32
	launch := func(owner int) {
		t.Helper()
		if !p.DispatchFlightEffect(8, FlightOccurrence{Action: TrackedRelease, Owner: owner}, l) {
			t.Fatal("unhandled launch")
		}
	}
	launch(7)
	// A high-lifetime slot has no passing candidate yet. A distant slot is
	// inaudible at its current position. Both still own the release transient.
	p.UpdateFlightSources(l, nil, []int{7})
	p.RenderStereo(pcm[:], 100)
	far := FlightSource{Point: FlightPoint{World: [3]int32{50000, 0, 0}}, Kind: TrackedInFlight, Owner: 7}
	p.UpdateFlightSources(l, []FlightSource{far}, []int{7})
	old := p.fx.voices[0]
	if !old.active || old.row != 22 || old.remaining != 31 {
		t.Fatal(old)
	}
	p.RenderStereo(pcm[:62], 31)
	if p.fx.status.Active != 0 {
		t.Fatal("natural tail extended")
	}
	launch(7)
	p.UpdateFlightSources(l, nil, []int{8})
	if p.fx.status.Active != 0 {
		t.Fatal("recycled generation retained head")
	}
	p.RenderStereo(pcm[:], 100)
	for _, v := range pcm {
		if v != 0 {
			t.Fatal("retired head audible")
		}
	}
}

func TestSpatialBlastListenerAndSideLifetime(t *testing.T) {
	p := effectsFixture(t)
	l := FlightListener{}
	// Both sides admitted at onset. A 180-degree turn changes their balance.
	source := FlightPoint{World: [3]int32{500, 30, 850}}
	p.DispatchFlightEffect(0, FlightOccurrence{Action: AircraftWreck, Source: source}, l)
	var pcm [32]float32
	p.RenderStereo(pcm[:], 16)
	before := p.fx.voices[0]
	if before.left <= before.right || before.right == 0 {
		t.Fatal(before)
	}
	l.Angles[1] = 32768
	p.UpdateFlightSources(l, nil, nil)
	now := p.fx.voices[0]
	if now.left >= now.right || now.remaining != before.remaining || now.index != before.index || now.phase != before.phase || now.order != before.order {
		t.Fatal(now, before)
	}
	p.RenderStereo(pcm[:], 16)
	if pcm[0] == 0 || pcm[1]/pcm[0] < 2 {
		t.Fatal("rotated mix", pcm)
	}
	l.World[2] = 50000
	p.UpdateFlightSources(l, nil, nil)
	p.RenderStereo(pcm[:], 16)
	for _, x := range pcm {
		if x != 0 {
			t.Fatal("distant tail", pcm)
		}
	}
	l.World[2] = 0
	p.UpdateFlightSources(l, nil, nil)
	remaining := p.fx.voices[0].remaining
	p.RenderStereo(make([]float32, 2*remaining), remaining)
	if p.fx.status.Completed != 1 || p.fx.status.Active != 0 || p.fx.status.Started != 1 {
		t.Fatal(p.fx.status)
	}

	// The AGA.8 unilateral onset (60,0) never owned the opposite side.
	l = FlightListener{}
	source.World = [3]int32{500, 0, 100}
	p.DispatchFlightEffect(0, FlightOccurrence{Action: AircraftWreck, Source: source}, l)
	if v := p.fx.voices[0]; v.left != 60 || v.right != 0 {
		t.Fatal(v)
	}
	l.Angles[1] = 32768
	p.UpdateFlightSources(l, nil, nil)
	if v := p.fx.voices[0]; v.left != 0 || v.right != 0 || !v.active {
		t.Fatal(v)
	}
	l.Angles[1] = 0
	p.UpdateFlightSources(l, nil, nil)
	if v := p.fx.voices[0]; v.left != 60 || v.right != 0 {
		t.Fatal(v)
	}
	p.ResetFlightEffectVoices()
	p.UpdateFlightSources(l, nil, nil)
	if p.fx.mask != 0 {
		t.Fatal("revived expired voice")
	}
	source.World[0] = 50000
	if !p.DispatchFlightEffect(0, FlightOccurrence{Action: AircraftWreck, Source: source}, l) || p.fx.mask != 0 {
		t.Fatal("out-of-range wreck")
	}
}
