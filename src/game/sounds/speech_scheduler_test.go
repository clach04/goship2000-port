package sounds

import (
	"gunship2000-assets/game/assets"
	"testing"
)

func testRadioRequest(id uint16, priority speechPriority, length int) speechRequest {
	return speechRequest{key: id, priority: priority, clip: speechClip{make([]int16, length), 1, 1}}
}

func TestRadioCooldownAndDuplicates(t *testing.T) {
	r := testRadioRequest(13, routinePriority, 3)
	r.exclusive = 1
	for _, at := range []int{wingmanCooldown - 1, wingmanCooldown, wingmanCooldown + 1} {
		var s speechScheduler
		s.offer(r)
		s.offer(r)
		s.offer(r)
		if s.starts != 1 || s.count != 0 {
			t.Fatal("simultaneous", s.starts, s.count)
		}
		for i := 0; i < at; i++ {
			if i > 0 {
				s.offer(r)
			}
			s.sample()
		}
		before := s.starts
		s.offer(r)
		want := uint64(1)
		if at >= wingmanCooldown {
			want = 2
		}
		if s.starts != want || s.count != 0 {
			t.Fatalf("frame %d before %d after %d", at, before, s.starts)
		}
	}
	var s speechScheduler
	a := testRadioRequest(18, warningPriority, 10)
	s.offer(a)
	s.offer(r)
	s.offer(r)
	if s.count != 1 || s.starts != 1 {
		t.Fatal("pending duplicate")
	}
	for i := 0; i <= 10; i++ {
		s.sample()
	}
	if s.starts != 2 || s.eligible[0] != 10+wingmanCooldown {
		t.Fatal("cooldown must begin at playback start")
	}
}

func TestRadioPriorityExpiryAndBearings(t *testing.T) {
	long := 2 * assets.AudioSampleRate
	routine := testRadioRequest(1, routinePriority, long)
	warning := testRadioRequest(2, warningPriority, long)
	important := testRadioRequest(3, missionPriority, long)
	for _, remaining := range []int{finishGrace - 1, finishGrace, finishGrace + 1} {
		var s speechScheduler
		s.offer(routine)
		s.phase = uint64(long - remaining)
		s.offer(warning)
		want := remaining > finishGrace
		if (s.active.key == warning.key) != want {
			t.Fatalf("interrupt with %d frames left", remaining)
		}
		if !want && (s.count != 1 || s.queue[0].key != warning.key) {
			t.Fatal("warning lost")
		}
	}

	var s speechScheduler
	s.offer(warning)
	for i := 0; i < 40; i++ {
		r := routine
		r.key = uint16(4 + i)
		s.offer(r)
	}
	s.offer(important)
	if s.active.key != 2 || s.count != 3 || s.queue[0].key != 3 || s.queue[1].key != 4 {
		t.Fatal("bounded priority order")
	}
	s.phase = uint64(long - 1)
	s.sample()
	s.offer(routine) // At the boundary, a newcomer cannot jump past the pending important call.
	s.sample()
	if s.active.key != 3 {
		t.Fatal("starved important call")
	}

	for _, age := range []int{pendingLifetime - 1, pendingLifetime, pendingLifetime + 1} {
		s.reset()
		s.offer(warning)
		s.offer(routine)
		s.clock = uint64(age)
		s.active = speechRequest{}
		s.sample()
		if (s.active.key == routine.key) != (age < pendingLifetime) {
			t.Fatalf("stale at age %d", age)
		}
	}
	left := testRadioRequest(45, targetPriority, long)
	left.direction = targetBearing
	right := left
	right.key = 46
	s.reset()
	s.offer(left)
	s.offer(right)
	if s.active.key != right.key || s.count != 0 {
		t.Fatal("obsolete active bearing")
	}
	s.offer(warning)
	s.offer(left)
	s.offer(right)
	if s.active.key != warning.key || s.count != 1 || s.queue[0].key != right.key {
		t.Fatal("obsolete pending bearing")
	}
}

func TestRadioLifecycleAndFallback(t *testing.T) {
	a := &assets.AudioAssets{GS2Digital: map[uint16]assets.AudioDigitalPlayback{
		0x33: {Clip: &assets.AudioClip{SampleRate: 8000, Samples: []int16{1000, 2000}}},
	}}
	p, err := NewAudioPlayer(a, DefaultAudioPreferences())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	p.PlayFlightSpeech(EngagingEnemy)
	if p.Status().SpeechStarts != 0 {
		t.Fatal("exclusive speech on PC")
	}
	if err := p.PlayGS2Event(0x33, 0); err != nil || p.Status().DigitalEvent != 0x33 {
		t.Fatal("legacy PC queue", err)
	}
	p.StopEffects()
	p.speech = &amigaSpeech{}
	for i := range p.speech.clips {
		p.speech.clips[i] = speechClip{[]int16{101, 203, 307, 409}, 1, 1}
	}
	stereo := make([]float32, 8)
	p.PlayFlightSpeech(TakingDamage)
	p.PlayFlightSpeech(PermissionToFire)
	p.SetEffectsPaused(true)
	p.PlayFlightSpeech(PermissionToFire)
	p.RenderStereo(stereo, 4)
	if p.speech.radio.count != 0 || p.speech.radio.phase != 0 {
		t.Fatal("pause changed active or retained pending audio")
	}
	p.SetEffectsPaused(false)
	p.RenderStereo(stereo, 4)
	if stereo[6] != 409.0/32768 || stereo[6] != stereo[7] {
		t.Fatal("last stereo sample", stereo)
	}
	p.SetEffectsPaused(true)
	beforeCargo := p.Status().SpeechStarts
	p.PlayFlightSpeech(CargoDropped)
	if p.Status().SpeechStarts != beforeCargo {
		t.Fatal("general pause accepted cargo")
	}
	p.SetSpeechTransport(false, true)
	p.PlayFlightSpeech(CargoDropped)
	p.RenderStereo(stereo, 4)
	if p.speech.radio.active.key != 0x10e || p.speech.radio.phase != 0 {
		t.Fatal("lost paused cargo action")
	}
	p.SetEffectsPaused(false)
	p.SetSpeechTransport(false, false)
	p.RenderStereo(stereo, 4)
	if stereo[6] != 409.0/32768 || len(p.speech.radio.active.clip.pcm) != 0 {
		t.Fatal("cargo on GPS exit")
	}
	for _, reset := range []func(){p.StopEffects, p.StopRotor, func() { p.SetSpeechTransport(true, false) }, func() { p.SetSoundEffectsEnabled(false) }, func() { p.SetDeviceClock(false) }} {
		p.PlayFlightSpeech(EngagingEnemy)
		p.PlayFlightSpeech(TakingDamage)
		reset()
		if q := &p.speech.radio; q.count != 0 || len(q.active.clip.pcm) > 0 {
			t.Fatal("speech survived reset")
		}
		before := p.Status().SpeechStarts
		if p.speech.fast || !p.effectsEnabled || p.deviceKnownUnavailable {
			p.PlayFlightSpeech(CargoDropped)
			if p.Status().SpeechStarts != before {
				t.Fatal("accepted muted/unavailable/fast")
			}
		}
		p.SetSpeechTransport(false, false)
		p.SetSoundEffectsEnabled(true)
		p.SetDeviceClock(true)
	}
	if err := p.PlayGS2Event(0x33, 0); err != nil {
		t.Fatal(err)
	}
	p.RenderStereo(stereo, 4)
	if stereo[0] != 1000.0/32768 || stereo[1] != stereo[0] || p.digitalCurrent != nil {
		t.Fatal("PC fallback not serialized on selected radio", stereo)
	}
	p.Stop()
	p.Stop()
}

func TestSpeechRoutes(t *testing.T) {
	for event, phrase := range map[uint16]int{0x2d: 1, 0x45: 1, 0x2e: 2, 0x46: 2, 0x30: 0, 0x48: 0, 0x35: 4, 0x36: 5, 0x37: 6, 0x38: 3, 0x34: 7, 0x3b: 9, 0x3c: 8, 0x3d: 10, 0x3e: 11, 0x3f: 12} {
		r := digitalSpeechRoute(event)
		if r.outcome != mappedResource || r.phrase != phrase {
			t.Fatalf("GS2 %02x: %+v", event, r)
		}
	}
	if digitalSpeechRoute(0x33).outcome != unresolvedMapping || digitalSpeechRoute(0x49).outcome != pcFallback {
		t.Fatal("unidentified speech")
	}
	for i, ev := range []string{ObjectiveSighted, CargoDropped, ExitingCombatZone, PermissionToFire, TakingDamage, EngagingEnemy} {
		if r := exclusiveSpeechRoute(ev, true); r.outcome != mappedResource || r.phrase != 13+i {
			t.Fatal(ev, r)
		}
		if r := exclusiveSpeechRoute(ev, false); r.outcome != intentionalSilence {
			t.Fatal("additional PC voice", ev)
		}
	}
}

func TestRadioFinishesIncomingDirectionAndKeepsLatestPending(t *testing.T) {
	var s speechScheduler
	req := func(key uint16) speechRequest {
		r := testRadioRequest(key, warningPriority, assets.AudioSampleRate)
		r.direction = threatBearing
		return r
	}
	left, right, rear, front := req(0x35), req(0x36), req(0x37), req(0x38)
	s.offer(left)
	for i := 0; i < assets.AudioSampleRate/4; i++ {
		s.sample()
	}
	s.offer(right)
	s.offer(rear)
	s.offer(front)
	if s.starts != 1 || s.active.key != left.key || s.count != 1 || s.queue[0].key != front.key {
		t.Fatal("interrupted direction or stale pending warning")
	}
	s.offer(left)
	if s.count != 0 || s.starts != 1 {
		t.Fatal("reconfirmed active bearing must cancel stale pending bearing")
	}
	s.offer(right)
	for len(s.active.clip.pcm) > 0 {
		s.sample()
	}
	s.sample()
	if s.active.key != right.key || s.starts != 2 || s.count != 0 {
		t.Fatal("latest pending direction lost")
	}
	s.offer(testRadioRequest(0x3d, emergencyPriority, 1))
	if s.active.key != 0x3d {
		t.Fatal("emergency cannot interrupt threat warning")
	}
}

func TestRadioDistinctNoticesDuringDuplicateCooldown(t *testing.T) {
	for _, pair := range [][2]int{{17, 18}, {18, 17}} {
		var s speechScheduler
		first := testRadioRequest(uint16(0x100+pair[0]), missionPriority, 1000)
		first.exclusive = pair[0] - 12
		second := testRadioRequest(uint16(0x100+pair[1]), routinePriority, 1000)
		second.exclusive = pair[1] - 12
		for i := 0; i < 3; i++ {
			s.offer(first)
		}
		s.offer(second)
		s.offer(second)
		for i := 0; i <= 1000; i++ {
			s.sample()
		}
		if s.active.key != second.key || s.starts != 2 || s.count != 0 {
			t.Fatal("distinct notice lost", pair)
		}
	}
	if wingmanCooldown != 3*assets.AudioSampleRate/2 || pendingLifetime != 3*assets.AudioSampleRate {
		t.Fatal("independent wall-audio thresholds")
	}
}
