package sounds

import "gunship2000-assets/game/flight"

// FlightRotorState is an observation of the player aircraft at one accepted
// logical step. It carries no playback, device, camera or edition decisions.
type FlightRotorState struct {
	Step                            uint64
	Collective, Vertical            int16
	Powered, Airborne, SingleEngine bool
	EngineDamage                    [2]byte
	RotorDamage                     byte
}

// The PC airframe has no Amiga rotor shaft word. Reconstruct only the control
// arithmetic used by the two sound descriptors. This state never enters a save.
type rotorDrive struct {
	initialized               bool
	step                      uint64
	rpm, engine, startupSteps int
	startupCounter            uint16
}

// 64 Hz CIA ticks in one native flight quantum, retaining the fractional
// remainder via logical step number (bounded even after a large film seek).
func rotorElapsed(step uint64) int {
	const numerator = uint64(64 * flight.SourcePITDivisor * flight.NativeClocksPerUpdate)
	const denominator = uint64(flight.SourcePITHz)
	phase := (step % denominator * numerator) % denominator
	ticks := (phase + numerator) / denominator
	return int(ticks * 32768 / 15)
}

func (d *rotorDrive) engineTarget(s FlightRotorState) int {
	level := func(damage byte) int { return max(0, d.engine-11*int(damage&3)) }
	engine := level(s.EngineDamage[0])
	if !s.SingleEngine {
		engine = (engine + level(s.EngineDamage[1])) / 2
	}
	return engine * 256 / 23
}

// gs2.run file 0x804e and 0x808e: autorotation drag by collective and descent.
// The steeper descent can sustain rotor rotation even with the drive disengaged.
var autorotationDrag = [2][32]int8{
	{-4, -3, -2, -1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 5, 5, 5, 5, 5, 6, 6, 6},
	{-2, -1, 1, 1, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 5, 5, 5, 6, 6, 6},
}

func (d *rotorDrive) advance(s FlightRotorState, elapsed int) {
	// 0x8a92: the original increments the two engine words on carry from
	// a 16-bit ADD of a negative fixed-point delta. The last increment
	// publishes nominal 23. The timer also runs with the clutch disengaged.
	if d.startupSteps != 0 {
		delta := uint16(int16((-8192 * elapsed) >> 15))
		next := d.startupCounter + delta
		if next < d.startupCounter {
			d.engine += 2
			d.startupSteps--
			if d.startupSteps == 0 {
				d.engine = 23
			}
		}
		d.startupCounter = next
	}
	if s.Powered {
		d.rpm = min(d.engineTarget(s), d.rpm+(16*elapsed>>15))
		return
	}
	drag := 40
	if s.Vertical <= -6 {
		c := min(31, max(0, int(s.Collective)))
		table := 1
		if s.Vertical < -26 {
			table = 0
		}
		drag = int(autorotationDrag[table][c])
	}
	change := drag * elapsed >> 15
	if change == 0 {
		change = 1
	}
	// BPL at file 0x80e8 accepts the nonnegative signed word. The later
	// compare against 288 is reached only after the negative case clears it.
	d.rpm = max(0, int(int16(d.rpm-change)))
}

func (p *AudioPlayer) resetFlightRotor() {
	p.projectileSound = false
	p.rotorDrive = rotorDrive{}
	if p.amigaRotor != nil {
		p.amigaRotor.reset()
	}
}

// UpdateFlightRotor consumes the same observations for live flight and films.
// Repeated draws cannot advance the controller. A seek or restored session
// has no saved sound phase: seed a single owner from the aircraft at handover.
func (p *AudioPlayer) UpdateFlightRotor(s FlightRotorState) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || (p.amigaRotor == nil && !p.effectsReadyLocked()) || p.deviceKnownUnavailable {
		return
	}
	d := &p.rotorDrive
	if d.initialized && d.step == s.Step {
		return
	}
	elapsed := rotorElapsed(s.Step)
	if !d.initialized || s.Step != d.step+1 {
		if p.amigaRotor != nil {
			p.amigaRotor.reset()
		}
		*d = rotorDrive{initialized: true, startupSteps: 11}
		if s.Step > 1 || s.Airborne {
			d.engine, d.startupSteps = 23, 0
			if s.Powered {
				d.rpm = d.engineTarget(s)
			}
		}
		// 0x18460 seeds 15 timer ticks at a new entry.
		elapsed = 32767
	} else {
		d.advance(s, elapsed)
	}
	d.step = s.Step
	// The same shaft state gates the original environmental helicopter even
	// when the independent player rotor selection uses the PC synthesizer.
	if p.amigaRotor == nil {
		return
	}
	lift := min(31, max(0, int(s.Collective)))*d.rpm>>8 - 4*int(s.RotorDamage&3)
	p.amigaRotor.update(d.rpm, lift, elapsed)
}
