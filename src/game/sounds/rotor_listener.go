package sounds

import "math"

// RotorListener locates ownship relative to the listening camera in world units.
// The camera supplies its ordinary pitch, heading and roll in unsigned turns.
type RotorListener struct {
	Offset [3]int32
	Angles [3]uint16
}

type rotorStereoGain [2]int

// A control update can change the hardware volume without restarting DMA.
// The callback only reads the two resulting integer levels.
func (p *AudioPlayer) SetRotorListener(listener RotorListener) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.amigaRotor == nil {
		return
	}
	g := listener.levels()
	if g == (rotorStereoGain{}) && p.amigaRotor.listener != g {
		for i := range p.amigaRotor.voices {
			v := &p.amigaRotor.voices[i]
			v.next, v.held, v.remaining = 0, 0, 0
		}
	}
	p.amigaRotor.listener = g
}

// Two ownship layers occupy both slots on each audible side. Priority-15
// Amiga speech can steal the priority-0 layer's right slot; priority 20 stays.
type rotorRightState uint8

const (
	rightAvailable rotorRightState = iota
	rightSpeech
	rightAwaitUpdate
	rightAwaitReload
)

func (r *amigaRotor) sampleStereo(mappedSpeech bool) (float64, float64) {
	r.frames++
	if r.listener == (rotorStereoGain{}) {
		r.right = rightAvailable
		return 0, 0
	}

	low := &r.voices[1]
	if mappedSpeech && r.voices[0].enabled && low.enabled && r.listener[1] != 0 {
		r.right = rightSpeech
	} else if r.right == rightSpeech {
		r.right = rightAwaitUpdate
	}
	// A surviving left slot arms the new right channel on the next flight
	// update. Its DMA block interrupt restarts the pair on source byte zero.
	if r.right == rightAwaitReload && low.next == 0 && low.remaining <= 0 {
		r.right = rightAvailable
	}
	highSample := r.voices[0].sample(r.clock)
	lowSample := 0
	if r.right != rightAvailable && r.listener[0] == 0 {
		// With neither side allocated, the next request starts a new DMA block.
		low.next, low.held, low.remaining = 0, 0, 0
	} else {
		lowSample = low.sample(r.clock)
	}
	left, right := highSample+lowSample, highSample
	if r.right == rightAvailable {
		right += lowSample
	}
	// Internal samples include the near-field gain of 15, using exact integer
	// waveform contributions before applying each observer's hardware volume.
	if r.listener == (rotorStereoGain{15, 15}) {
		return float64(left), float64(right)
	}
	return float64(left / 15 * r.listener[0]), float64(right / 15 * r.listener[1])
}

// The original derives distance by projecting the larger axis onto its
// bearing, using a 2,048-entry sine table. The packed banks need no angle LUT.
func rotorBearing(y, x int) uint16 {
	if x == 0 && y == 0 {
		return 8190
	} // equal operands select the last arctangent entry
	ax, ay := int(math.Abs(float64(x))), int(math.Abs(float64(y)))
	hi, lo := max(ax, ay), min(ax, ay)
	ratio := min(4095, lo*4096/hi)
	angle := int(math.Atan(float64(ratio)/4096) * (65536 / (2 * math.Pi)))
	if ay > ax {
		angle = 16384 - angle
	}
	if x < 0 {
		angle = 32768 - angle
	}
	if y < 0 {
		angle = -angle
	}
	return uint16(angle)
}

func rotorCos(angle uint16) int {
	index := (angle + 16) >> 5
	return max(-32767, min(32767, int(math.Round(32768*math.Cos(float64(index)*(2*math.Pi/2048))))))
}

func rotorRadius(x, y int) int {
	if x == 0 && y == 0 {
		return 0
	}
	ax, ay := int(math.Abs(float64(x))), int(math.Abs(float64(y)))
	c := rotorCos(rotorBearing(min(ax, ay), max(ax, ay)))
	return max(ax, ay) * 32768 / c
}

func (l RotorListener) levels() rotorStereoGain { return l.levelsAtVolume(32) }

func (l RotorListener) levelsAtVolume(volume int) rotorStereoGain {
	limit := volume * 256
	x, y, z := int(l.Offset[0]), int(l.Offset[1]), int(l.Offset[2])
	// Earlier distance check in the allocator is already outside the audible
	// radius. Reject large world coordinates before any narrow multiplication.
	if limit <= 0 || x < -limit || x > limit || y < -limit || y > limit || z < -limit || z > limit {
		return rotorStereoGain{}
	}
	distance := rotorRadius(rotorRadius(x, z), y)
	if distance >= limit {
		return rotorStereoGain{}
	}
	attenuation := min(32767, (limit-distance)*32768/limit)
	if distance < 32 {
		gain := (attenuation >> 1) * volume >> 15
		return rotorStereoGain{gain, gain}
	}
	const rad = 2 * math.Pi / 65536
	sp, cp := math.Sincos(float64(l.Angles[0]) * rad)
	sh, ch := math.Sincos(float64(l.Angles[1]) * rad)
	sr, cr := math.Sincos(float64(l.Angles[2]) * rad)
	// Camera-frame lateral and depth columns; pitch and roll affect bearing
	// for an elevated or displaced observer. Quantize at the control boundary.
	side := int(math.Floor(float64(x)*(ch*cr-sp*sh*sr) + float64(y)*(-cp*sr) + float64(z)*(sh*cr+sp*ch*sr)))
	depth := int(math.Floor(float64(x)*(-cp*sh) + float64(y)*sp + float64(z)*cp*ch))
	// The original assigns the positive cosine branch to physical AUD0/3
	// (left), and its complement to AUD1/2 (right).
	left := 16384 + (rotorCos(rotorBearing(depth, side)) >> 1)
	return rotorStereoGain{((attenuation * left) >> 15) * volume >> 15, ((attenuation * (32767 - left)) >> 15) * volume >> 15}
}
