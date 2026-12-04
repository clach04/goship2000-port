package sounds

import (
	"fmt"

	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/assets"
)

// AmigaRotorStatus describes the two local ownship DMA loops at the audio
// boundary. A zero period means that the layer is stopped.
type AmigaRotorStatus struct {
	Active                      bool
	Periods, Volumes, Positions [2]int
	Frames                      uint64
}

type rotorVoice struct {
	wave           []byte // signed PCM8; the complete original DMA extent is reloaded
	control        amigaaudio.RotorLayer
	enabled        bool
	period, volume int
	next           int
	held           int8
	remaining      int64 // remaining chip clocks times the device frame rate
}

type amigaRotor struct {
	right    rotorRightState
	listener rotorStereoGain
	voices   [2]rotorVoice
	clock    int64
	frames   uint64
}

func newAmigaRotor(bank *amigaaudio.Prepared) (*amigaRotor, error) {
	if bank == nil || len(bank.Manifest.Helicopter) != 2 || bank.Manifest.PALClock != 3546895 {
		return nil, fmt.Errorf("invalid Amiga rotor catalogue")
	}
	r := &amigaRotor{clock: int64(bank.Manifest.PALClock), listener: rotorStereoGain{15, 15}}
	for i, spec := range bank.Manifest.Helicopter {
		if spec.Descriptor != 2*i || spec.Descriptor >= len(bank.Manifest.Flight) {
			return nil, fmt.Errorf("missing Amiga rotor descriptor %d", spec.Descriptor)
		}
		d := bank.Manifest.Flight[spec.Descriptor]
		for _, s := range bank.Manifest.Samples {
			if s.ID != d.Sample {
				continue
			}
			var pool []byte
			switch s.Pool {
			case "fe_snd.bin":
				pool = bank.FrontBank // first layer is shared with a DW instrument
			case "flight.s8":
				pool = bank.FlightPCM
			}
			if d.StopCount >= 0 || s.Loop == nil || *s.Loop != [2]int{0, s.Length} ||
				s.Length < 2 || s.Length%2 != 0 || s.Length/2 != d.Words ||
				s.PoolOffset < 0 || s.PoolOffset > len(pool)-s.Length {
				return nil, fmt.Errorf("invalid Amiga rotor sample %q", s.ID)
			}
			// Retain the two small loops independently of the complete source pack.
			r.voices[i] = rotorVoice{wave: append([]byte(nil), pool[s.PoolOffset:s.PoolOffset+s.Length]...), control: spec}
			break
		}
		if r.voices[i].wave == nil {
			return nil, fmt.Errorf("missing Amiga rotor sample %q", d.Sample)
		}
	}
	return r, nil
}

func (v *rotorVoice) stop() {
	// Releasing DMA keeps the original sound owner’s last requested period.
	v.enabled, v.next, v.held, v.remaining = false, 0, 0, 0
}

func (r *amigaRotor) reset() {
	for i := range r.voices {
		r.voices[i].stop()
		r.voices[i].period, r.voices[i].volume = 0, 0
	}
	r.right = rightAvailable
	r.frames = 0
}

// update accepts the two original signed control words and elapsed time in
// the game's Q15 domain. The second layer is requested even with zero lift.
func (r *amigaRotor) update(rotorWord, liftWord, elapsedQ15 int) {
	if r.right == rightAwaitUpdate {
		r.right = rightAwaitReload
	}
	inputs := [2]int{rotorWord, liftWord}
	dt := min(max(elapsedQ15, 0), 32767)
	for i := range r.voices {
		v := &r.voices[i]
		if i == 0 && rotorWord <= 0 {
			v.stop()
			continue
		}
		v.enabled = true
		s := v.control
		word := max(-32768, min(32767, inputs[i]))
		target := max(124, min(65535, s.Bias+(s.Reference-word)*s.Scale))
		if v.period == 0 {
			v.period = target
			// With the listener on ownship, the spatial branch shares the
			// nominal gain equally across the two physical sides, in Q15.
			v.volume = s.TargetVolume * 16383 >> 15
		} else {
			limit := s.PeriodSlew * dt >> 15
			v.period += min(max(target-v.period, -limit), limit)
		}
	}
}

func (v *rotorVoice) sample(clock int64) int {
	if !v.enabled {
		return 0
	}
	if v.remaining <= 0 {
		v.held = int8(v.wave[v.next])
		v.next++
		if v.next == len(v.wave) {
			v.next = 0
		}
		v.remaining += int64(v.period) * assets.AudioSampleRate
	}
	v.remaining -= clock
	return int(v.held) * 4 * v.volume
}

func (r *amigaRotor) sample() float64 {
	r.frames++
	return float64(r.voices[0].sample(r.clock) + r.voices[1].sample(r.clock))
}

func (r *amigaRotor) status() AmigaRotorStatus {
	s := AmigaRotorStatus{Frames: r.frames}
	for i := range r.voices {
		v := &r.voices[i]
		if v.enabled {
			s.Periods[i], s.Volumes[i], s.Positions[i] = v.period, v.volume, v.next
			s.Active = true
		}
	}
	return s
}
