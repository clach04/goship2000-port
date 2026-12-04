package sounds

import (
	"fmt"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/assets"
)

// Logical flight occurrences. Their producers need no knowledge of the voice bank.
const (
	ObjectiveSighted  = "objective-sighted"
	CargoDropped      = "cargo-dropped"
	ExitingCombatZone = "exiting-combat-zone"
	PermissionToFire  = "permission-to-fire"
	TakingDamage      = "taking-damage"
	EngagingEnemy     = "engaging-enemy"
)

type speechClip struct {
	pcm         []int16
	step, scale uint64 // Source samples per output frame = step / scale.
}

type amigaSpeech struct {
	clips         [19]speechClip
	radio         speechScheduler
	fast, gpsOnly bool
}

func newAmigaSpeech(p *amigaaudio.Prepared) (*amigaSpeech, error) {
	var s amigaSpeech
	m := &p.Manifest
	source := make(map[string]amigaaudio.Sample, len(m.Samples))
	for _, sample := range m.Samples {
		source[sample.ID] = sample
	}
	// Read authenticates the exact V3.32 catalogue and pool. Each chain uses a
	// single period. Join only DMA bytes and retain per-descriptor volume.
	for i, phrase := range m.Speech {
		c := &s.clips[i]
		c.step = uint64(m.PALClock)
		length := 0
		for _, id := range phrase.Descriptors {
			length += m.Flight[id].Words * 2
		}
		c.pcm = make([]int16, 0, length)
		for _, id := range phrase.Descriptors {
			d := m.Flight[id]
			w := source[d.Sample]
			if w.Pool != "flight.s8" || d.Words*2 != w.Length || (c.scale != 0 && c.scale != uint64(d.Period)*assets.AudioSampleRate) {
				return nil, fmt.Errorf("unsupported speech descriptor %d in %s", id, phrase.ID)
			}
			c.scale = uint64(d.Period) * assets.AudioSampleRate
			for _, b := range p.FlightPCM[w.PoolOffset : w.PoolOffset+w.Length] {
				c.pcm = append(c.pcm, int16(int(int8(b))*4*d.Volume))
			}
		}
	}
	return &s, nil
}

type speechRoute struct {
	phrase    int
	priority  speechPriority
	direction speechDirection
	outcome   audioOutcome
}

// GS2 digital is a different namespace from GS4 cues. Unresolved utterances
// keep their original PC recording on the same single speech channel.
func digitalSpeechRoute(event uint16) speechRoute {
	switch event {
	case 0x30, 0x48:
		return speechRoute{0, targetPriority, targetBearing, mappedResource}
	case 0x2d, 0x45:
		return speechRoute{1, targetPriority, targetBearing, mappedResource}
	case 0x2e, 0x46:
		return speechRoute{2, targetPriority, targetBearing, mappedResource}
	// The PC quadrant describes the inbound missile's heading. The Amiga
	// phrase describes the bearing from the player back to the threat.
	case 0x35:
		return speechRoute{4, warningPriority, threatBearing, mappedResource}
	case 0x36:
		return speechRoute{5, warningPriority, threatBearing, mappedResource}
	case 0x37:
		return speechRoute{6, warningPriority, threatBearing, mappedResource}
	case 0x38:
		return speechRoute{3, warningPriority, threatBearing, mappedResource}
	case 0x34:
		return speechRoute{7, missionPriority, 0, mappedResource}
	case 0x3c:
		return speechRoute{8, warningPriority, 0, mappedResource}
	case 0x3b:
		return speechRoute{9, warningPriority, 0, mappedResource}
	case 0x3d:
		return speechRoute{10, emergencyPriority, 0, mappedResource}
	case 0x3e:
		return speechRoute{11, missionPriority, 0, mappedResource}
	case 0x3f:
		return speechRoute{12, missionPriority, 0, mappedResource}
	case 0x33:
		return speechRoute{priority: warningPriority, outcome: unresolvedMapping}
	default:
		return speechRoute{priority: targetPriority, outcome: pcFallback}
	}
}

func exclusiveSpeechRoute(event string, ready bool) speechRoute {
	if !ready {
		return speechRoute{outcome: intentionalSilence}
	}
	switch event {
	case ObjectiveSighted:
		return speechRoute{13, missionPriority, 0, mappedResource}
	case CargoDropped:
		return speechRoute{14, missionPriority, 0, mappedResource}
	case ExitingCombatZone:
		return speechRoute{15, routinePriority, 0, mappedResource}
	case PermissionToFire:
		return speechRoute{16, routinePriority, 0, mappedResource}
	case TakingDamage:
		return speechRoute{17, missionPriority, 0, mappedResource}
	case EngagingEnemy:
		return speechRoute{18, routinePriority, 0, mappedResource}
	default:
		return speechRoute{outcome: unresolvedMapping}
	}
}

func (p *AudioPlayer) admitSpeech() bool {
	return !p.closed && p.effectsEnabled && !p.prefs.SpeechMuted && !p.deviceKnownUnavailable && !p.speech.fast
}

func (p *AudioPlayer) PlayFlightSpeech(event string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// These six additional utterances resolve to intentional silence with PC
	// speech or an unavailable Amiga bank.
	route := exclusiveSpeechRoute(event, p.speech != nil)
	// A successful manual GPS cargo release happens while flight audio is paused.
	// Retain that user action for the next audible frame.
	if route.outcome != mappedResource || !p.admitSpeech() || (p.effectsPaused && !(p.speech.gpsOnly && event == CargoDropped)) {
		return
	}
	p.speech.radio.offer(speechRequest{amiga: true, clip: p.speech.clips[route.phrase], key: uint16(0x100 + route.phrase), priority: route.priority, exclusive: route.phrase - 12})
}

func (p *AudioPlayer) playEditionDigital(event uint16, digital assets.AudioDigitalPlayback) {
	if p.speech == nil {
		p.queueGS2Digital(event, digital)
		return
	}
	if !p.admitSpeech() {
		return
	}
	route := digitalSpeechRoute(event)
	var clip speechClip
	if route.outcome == mappedResource {
		clip = p.speech.clips[route.phrase]
	} else {
		if digital.Clip == nil || digital.Clip.SampleRate <= 0 {
			return
		}
		clip = speechClip{digital.Clip.Samples, uint64(digital.Clip.SampleRate), assets.AudioSampleRate}
	}
	p.speech.radio.offer(speechRequest{amiga: route.outcome == mappedResource, clip: clip, key: event, priority: route.priority, direction: route.direction})
}

// Unattended replay fast-forward drops radio traffic. Interactive time
// compression keeps the normal single-voice scheduler and playback clock.
func (p *AudioPlayer) SetSpeechTransport(fast, gpsOnly bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.speech
	if s == nil {
		return
	}
	if s.fast != fast || (s.gpsOnly && !gpsOnly && p.effectsPaused) {
		s.radio.reset()
	}
	s.fast, s.gpsOnly = fast, gpsOnly
}
