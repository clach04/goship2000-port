package amigamusic

import "fmt"

const (
	sampleRate = 44100
	tickFrames = sampleRate / 50
	palClock   = 3546895
)

// A register write changes the programmed range. DMA latches that range on
// enable and on exhaustion of the current extent (the last byte is inclusive
// in playback, end is its exclusive address).
type dmaVoice struct {
	reload, reloadEnd int
	next, end         int
	period, volume    int
	enabled           bool
	startDelay        int
	remaining         int64 // chip-clock numerator, denominator sampleRate
	held              int16 // last signed-byte DAC contribution, at fetch gain
}

type paula struct {
	memory []byte
	voices [4]dmaVoice
	err    error // first invalid DW register write
}

func (p *paula) setRange(ch, addr, length int) {
	if addr < 0 || length < 2 || length%2 != 0 || addr%2 != 0 || addr > len(p.memory)-length {
		p.reject(ch, "DMA extent", addr, length)
		return
	}
	p.voices[ch].reload, p.voices[ch].reloadEnd = addr, addr+length
}

func (p *paula) setPeriod(ch, period int) {
	if period < 124 || period > 65535 {
		p.reject(ch, "period", period)
		return
	}
	p.voices[ch].period = period
}

func (p *paula) setVolume(ch, volume int) {
	if volume < 0 || volume > 64 {
		p.reject(ch, "volume", volume)
		return
	}
	p.voices[ch].volume = volume
}

func (p *paula) reject(ch int, reg string, args ...int) {
	if p.err == nil {
		p.err = fmt.Errorf("channel %d: invalid %s %v", ch, reg, args)
	}
}

func (p *paula) setDMA(ch int, enable bool) {
	v := &p.voices[ch]
	if v.enabled == enable {
		return
	}
	if enable && (v.reloadEnd <= v.reload || v.period == 0) {
		p.reject(ch, "DMA start", v.reload, v.reloadEnd, v.period)
		return
	}
	v.enabled = enable
	v.next, v.end = v.reload, v.reloadEnd
	v.remaining = 0
	v.startDelay = 0
	if enable {
		// First fetch after two output frames in the approved 44.1 kHz profile.
		v.startDelay = 2
	}
}

// Advance in exact multiples of 1/sampleRate chip clocks. Remainder follows
// the DMA channel across changes of period, gain and reload extent.
func (v *dmaVoice) sample(memory []byte) int16 {
	if !v.enabled {
		return v.held
	}
	if v.startDelay > 0 {
		v.startDelay--
		return v.held
	}
	if v.remaining < palClock {
		v.held = int16(int8(memory[v.next])) * int16(v.volume) * 2
		v.next++
		if v.next == v.end {
			v.next, v.end = v.reload, v.reloadEnd
		}
		v.remaining += int64(v.period) * sampleRate
	}
	v.remaining -= palClock
	return v.held
}

func (p *paula) mix(stereo []int16) {
	for frame := 0; frame < len(stereo); frame += 2 {
		// Each signed contribution is [-16384,16256] at full volume.
		// Summing in int32 and converting once gives exact stereo S16.
		stereo[frame] = int16(int32(p.voices[0].sample(p.memory)) + int32(p.voices[3].sample(p.memory)))
		stereo[frame+1] = int16(int32(p.voices[1].sample(p.memory)) + int32(p.voices[2].sample(p.memory)))
	}
}
