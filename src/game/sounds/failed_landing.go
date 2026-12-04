package sounds

import "gunship2000-assets/game/assets"

// The PAL recording gives six distinct onsets for the seven even presentation
// counters 6..18. Interpolate the masked fourth onset between its neighbours.
// D0 at the original 0x3abc caller retains the second signed random offset.
// Reuse that recorded series, shifted once for the unrecorded first axis.
// Scale the relative spacing into 650–1750 ms for the 3.5 s presentation.
// The 592 ms radio precedes the first attack. The measured 1.641 s last
// voice leaves about 109 ms before handoff.
var landingAttacks = [...]struct {
	ms, offset int
}{{650, 314}, {851, 473}, {1033, 196}, {1212, -389}, {1391, -284}, {1575, -241}, {1750, 243}}

type landingBursts struct {
	listener   FlightListener
	start, due uint64
	next       int // One-based while the scene owns further requests.
}

func (f *amigaEffects) landingBurst() {
	b := &f.landing
	i := b.next - 1
	point := b.listener.Ownship
	point.World[0] += int32(landingAttacks[(i+1)%len(landingAttacks)].offset)
	point.World[2] += int32(landingAttacks[i].offset)
	f.startBlast(point, b.listener)
	if b.next == len(landingAttacks) {
		b.next = 0
		return
	}
	b.due = b.start + uint64(landingAttacks[b.next].ms*assets.AudioSampleRate/1000)
	b.next++
}

// AmigaLandingEffects reports the selected edition and validated resources.
// Output mute, driver availability and callback progress never select a visual.
func (p *AudioPlayer) AmigaLandingEffects() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.effectsReadyLocked()
}

// FailedLandingAudio resolves the terminal presentation independently for each
// category. Its return value owns only the accompanying legacy effect request.
func (p *AudioPlayer) FailedLandingAudio(start, radio bool, listener FlightListener) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if start && p.effectsAudibleLocked() {
		if radio && p.speech != nil && p.admitSpeech() {
			route := digitalSpeechRoute(0x3d)
			p.speech.radio.offer(speechRequest{amiga: true, clip: p.speech.clips[route.phrase], key: 0x3d, priority: route.priority})
		}
		if p.effectsReadyLocked() {
			f := p.fx
			f.landing = landingBursts{listener: listener, start: f.frame, due: f.frame + uint64(landingAttacks[0].ms*assets.AudioSampleRate/1000), next: 1}
		}
	}
	return p.effectsReadyLocked()
}
