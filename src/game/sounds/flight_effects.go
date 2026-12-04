package sounds

import "slices"

// FlightPoint is a logical world-space observation, independent of the selected driver.
type FlightPoint struct {
	World   [3]int32
	Heading uint16
	Speed   int
}

type FlightListener struct {
	FlightPoint
	Angles           [3]uint16
	Ownship          FlightPoint
	ShaftAudible     bool
	TransportSkipped bool
}

type FlightAction uint8

const (
	NoFlightAction FlightAction = iota
	BayToggled
	ShortRelease
	TrackedRelease
	ShortContact
	TrackedContact
	TargetLoss
	AircraftWreck
)

type FlightOccurrence struct {
	Action FlightAction
	Source FlightPoint
	Owner  int
	Model  byte
}

func (l FlightListener) relative(s FlightPoint) RotorListener {
	return RotorListener{Offset: [3]int32{s.World[0] - l.World[0], s.World[1] - l.World[1], s.World[2] - l.World[2]}, Angles: l.Angles}
}

// A tracked source uses the request's Doppler flag. The other position-dependent
// effects retain their fixed caller period, including the helicopter drone.
func (l FlightListener) movingPeriod(s FlightPoint, base int) int {
	d := l.relative(s).Offset
	bearing := rotorBearing(-int(d[0]), int(d[2]))
	closing := (rotorCos(bearing-l.Heading) * l.Speed >> 15) + (rotorCos(bearing-s.Heading+32767) * s.Speed >> 15)
	return max(124, base-(base*min(1000, max(-1000, closing))*8>>15))
}

// Return true when the occurrence is owned by the Amiga edition, including a
// positively identified silent branch, a muted request and an inaudible source.
func (p *AudioPlayer) DispatchFlightEffect(cue uint16, q FlightOccurrence, l FlightListener) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.effectsReadyLocked() {
		return false
	}
	row, period, volume, owner := 0, 0, 0, q.Owner
	position := q.Source
	switch {
	case cue == 4 || cue == 5:
		row, period = 31, 768
		if cue == 5 {
			row, period = 32, 384
		}
		if !l.TransportSkipped {
			p.flightEffectLocked(row, -1, period, 32, 0, 10, false)
		}
		return true
	case cue == 0x0a || cue == 0x2a:
		row, period, volume, position = 30, 511, 40, l.Ownship
	case q.Action == BayToggled && cue == 0:
		row, period, volume, position = 17, 608, 40, q.Source
	case q.Action == ShortRelease && (cue == 7 || cue == 0x29 || cue == 0):
		row, period, volume = 21, 292, 20
	case q.Action == TrackedRelease && (cue == 7 || cue == 8 || cue == 9 || cue == 0):
		row, period, volume = 22, 1024, 55
	case q.Action == ShortContact && cue == 0x10:
		return true
	case q.Action == AircraftWreck && cue == 0, q.Action == TrackedContact && (cue == 0x10 || cue == 0x11 || cue == 0):
		row = 19
	case q.Action == TargetLoss && q.Model == 46 && (cue == 0x10 || cue == 0x0f):
		// The separate target-death occurrence and the tracked terminal
		// both sounded in the original hangar witness.
		row = 19
	default:
		return false
	}
	if l.TransportSkipped {
		return true
	}
	if row == 19 {
		if q.Action == TrackedContact {
			p.stopEffectOwnerLocked(owner)
		}
		if p.effectsAudibleLocked() {
			p.fx.startBlast(position, l)
		}
		return true
	}
	g := l.relative(position).levelsAtVolume(volume)
	p.flightEffectLocked(row, owner, period, g[0], g[1], 5, false)
	return true
}

// A burst has its own source after the projectile or aircraft has retired.
func (f *amigaEffects) startBlast(source FlightPoint, listener FlightListener) bool {
	w := f.flight[19]
	g := listener.relative(source).levelsAtVolume(63)
	if len(w.data) == 0 || w.frames <= 0 || g == (rotorStereoGain{}) {
		return false
	}
	v := effectVoice{scope: flightEffect, row: 19, priority: 5, wave: w.data, period: 1024,
		remaining: w.frames, left: g[0], right: g[1], blastPosition: source.World}
	if g[0] > 0 {
		v.blastSides |= 1
	}
	if g[1] > 0 {
		v.blastSides |= 2
	}
	return f.start(v)
}

type FlightSourceKind uint8

const (
	FormationAircraft FlightSourceKind = iota
	OtherHelicopter
	OtherAircraft
	TrackedInFlight
)

type FlightSource struct {
	Point      FlightPoint
	Kind       FlightSourceKind
	Owner      int
	Descending bool
}

type audibleFlightSource struct {
	owner, row, period, left, right, priority, score int
}

// Reconcile stable owners against the current logical scene. Existing formation
// sources retain one gain step of hysteresis when two neighbours trade places.
func (p *AudioPlayer) UpdateFlightSources(l FlightListener, sources []FlightSource, liveProjectiles []int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.fx == nil || !p.effectsAudibleLocked() {
		return
	}
	ordinary := p.effectsReadyLocked()
	var best [2]audibleFlightSource
	var keep [effectCapacity]bool
	shaft := l.ShaftAudible
	if p.rotorDrive.initialized {
		shaft = p.rotorDrive.rpm > 0 && l.relative(l.Ownship).levels() != (rotorStereoGain{})
	}
	update := func(a audibleFlightSource, formation bool) {
		if formation {
			occupied, existing := 0, false
			for _, v := range p.fx.voices {
				if v.active && v.formation {
					occupied++
					existing = existing || v.owner == a.owner
				}
			}
			if occupied >= len(best) && !existing {
				return
			}
		}
		p.flightEffectLocked(a.row, a.owner, a.period, a.left, a.right, a.priority, true)
		for i, v := range p.fx.voices {
			if v.active && v.continuous && v.owner == a.owner {
				p.fx.voices[i].formation = formation
				keep[i] = true
				break
			}
		}
	}
	for _, s := range sources {
		a := audibleFlightSource{owner: s.Owner, period: 608, priority: 5}
		volume := 20
		switch s.Kind {
		case FormationAircraft:
			if !p.prefs.FormationAmbience {
				continue
			}
			a.priority = 4
		case OtherHelicopter:
			if !ordinary || shaft {
				continue
			}
			if s.Descending {
				a.priority = 4
			}
		case OtherAircraft:
			if !ordinary {
				continue
			}
			a.row, a.period = 1, l.movingPeriod(s.Point, 1280)
		case TrackedInFlight:
			if !ordinary {
				continue
			}
			a.row, a.period, volume = 1, l.movingPeriod(s.Point, 1536), 16
		default:
			continue
		}
		g := l.relative(s.Point).levelsAtVolume(volume)
		a.left, a.right = g[0], g[1]
		if g[0]+g[1] == 0 {
			continue
		}
		if s.Kind != FormationAircraft {
			update(a, false)
			continue
		}
		a.score = g[0] + g[1]
		for _, v := range p.fx.voices {
			if v.active && v.continuous && !v.releasing && v.owner == a.owner {
				a.score++
				break
			}
		}
		if a.score > best[0].score {
			best[1] = best[0]
			best[0] = a
		} else if a.score > best[1].score {
			best[1] = a
		}
	}
	for _, a := range best {
		if a.score > 0 {
			update(a, true)
		}
	}
	for i, v := range p.fx.voices {
		if !v.active || v.scope != flightEffect {
			continue
		}
		if v.blastSides != 0 {
			g := l.relative(FlightPoint{World: v.blastPosition}).levelsAtVolume(63)
			if v.blastSides&1 != 0 {
				p.fx.voices[i].left = g[0]
			}
			if v.blastSides&2 != 0 {
				p.fx.voices[i].right = g[1]
			}
		}
		// The launch transient also belongs to the slot until its natural tail.
		// Slot liveness is independent of audibility and motion-layer eligibility.
		retiredHead := v.row == 22 && v.owner > 0 && !slices.Contains(liveProjectiles, v.owner)
		if retiredHead || v.continuous && !keep[i] {
			p.stopEffectOwnerLocked(v.owner)
		}
	}
}

// Avoid traversing the actor directory in an ordinary PC-only session.
func (p *AudioPlayer) UsesFlightSources() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.fx != nil && (p.effectsReadyLocked() || p.prefs.FormationAmbience) && p.effectsAudibleLocked()
}
