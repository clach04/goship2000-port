// Package amigamusic prepares the music in the verified AGA front-end bank.
package amigamusic

import (
	"encoding/binary"
	"fmt"
)

// Coordinates are byte offsets in the V3.32 module. Its order lists and
// envelope table contain signed word displacements relative to A3.
const (
	scoreDirectory = 0x8ba
	listsStart     = 0x914
	scoreLimit     = 0xfcc
	periodTable    = 0x7d8
	pitchProgram   = 0x888
	envTable       = 0x1788
	sampleTable    = 0x1828
	silenceStart   = 0xda20
	moduleBytes    = silenceStart + 64
)

// Range writes latch the DMA reload address and byte count. Enabling the
// channel starts that range. Later writes leave the active fetch in progress.
type registers interface {
	setDMA(ch int, enabled bool)
	setRange(ch, start, length int)
	setPeriod(ch, period int)
	setVolume(ch, volume int)
}

type instrument struct{ start, length, loop, basePeriod int }

// All score state affecting subsequent ticks is comparable. The module,
// immutable instrument definitions and external wrap notification are separate.
type scoreState struct {
	voices    [4]scoreVoice
	transpose int8
}

type scoreVoice struct {
	order, orderPos, pc             int
	duration, left                  int
	instrument, note                byte
	transpose                       int8
	reload                          bool
	env, envPos                     int
	envRate, envLeft                byte
	pitchPos                        bool // the default pitch program consists of two entries
	slide                           bool
	slideRate                       int8
	slideWait                       byte
	slideTotal                      int16
	vibrato, vibRising, vibPositive bool
	vibStep, vibDepth, vibLevel     byte
}

type score struct {
	data        []byte
	instruments [14]instrument
	speed       int
	state       scoreState
}

func wordAt(b []byte, at int) int   { return int(binary.BigEndian.Uint16(b[at:])) }
func relative(b []byte, at int) int { return int(int16(binary.BigEndian.Uint16(b[at:]))) - 0xc6a }

func newScore(module []byte, song int) (*score, error) {
	if len(module) != moduleBytes || song < 0 || song >= 9 {
		return nil, fmt.Errorf("invalid DW module length %d or song %d", len(module), song)
	}
	s := &score{data: module}
	pos := sampleTable
	for i := range s.instruments {
		if pos+6 > silenceStart {
			return nil, fmt.Errorf("truncated instrument %d", i)
		}
		length := binary.BigEndian.Uint32(module[pos:])
		hz := wordAt(module, pos+4)
		loop := int(int32(binary.BigEndian.Uint32(module[0x1e2+12*i+4:])))
		pos += 6
		if length == 0 || length%2 != 0 || length > uint32(silenceStart-pos) {
			return nil, fmt.Errorf("invalid instrument %d sample length %d", i, length)
		}
		if loop < -1 || loop >= int(length) || (loop >= 0 && loop%2 != 0) {
			return nil, fmt.Errorf("invalid instrument %d reload offset %d", i, loop)
		}
		// The driver stores the quotient of DIVU.W as an unsigned word.
		if hz == 0 || 3579545/hz > 65535 {
			return nil, fmt.Errorf("invalid instrument %d base rate %d", i, hz)
		}
		s.instruments[i] = instrument{pos, int(length), loop, 3579545 / hz}
		pos += int(length)
	}
	if pos != silenceStart || module[pitchProgram] != 0 || module[pitchProgram+1] != 0x80 {
		return nil, fmt.Errorf("unsupported DW sample directory or pitch program")
	}
	songAt := scoreDirectory + 10*song
	s.speed = int(module[songAt])
	if s.speed == 0 || s.speed > 127 || module[songAt+1] != 0 {
		return nil, fmt.Errorf("unsupported song %d timing", song)
	}
	for ch := range s.state.voices {
		v := &s.state.voices[ch]
		v.order = relative(module, songAt+2+2*ch)
		if _, err := s.nextPattern(v); err != nil {
			return nil, fmt.Errorf("song %d channel %d: %w", song, ch, err)
		}
		v.left = 1
	}
	return s, nil
}

func (s *score) nextPattern(v *scoreVoice) (bool, error) {
	at := v.order + v.orderPos
	if v.order < listsStart || at+2 > scoreLimit || at&1 != 0 {
		return false, fmt.Errorf("invalid order offset %#x", at)
	}
	wrapped := wordAt(s.data, at) == 0
	if wrapped {
		at = v.order
		v.orderPos = 0
	}
	pc := relative(s.data, at)
	if pc < listsStart || pc >= scoreLimit {
		return false, fmt.Errorf("order %#x gives invalid pattern %#x", at, pc)
	}
	v.orderPos += 2
	v.pc = pc
	return wrapped, nil
}

// step advances exactly one PAL music update, in hardware-channel order.
// A set bit means the corresponding voice encountered its order terminator.
func (s *score) step(out registers) (uint8, error) {
	var wraps uint8
	for ch := range s.state.voices {
		v := &s.state.voices[ch]
		if v.reload {
			inst := s.instruments[v.instrument]
			if inst.loop < 0 {
				out.setRange(ch, silenceStart, 64)
			} else {
				out.setRange(ch, inst.start+inst.loop, inst.length-inst.loop)
			}
			v.reload = false
		}
		v.left--
		var err error
		switch v.left {
		case 0:
			var wrapped bool
			wrapped, err = s.commands(ch, v, out)
			if wrapped {
				wraps |= 1 << ch
			}
		case 1:
			if v.pc < listsStart || v.pc+1 >= scoreLimit {
				return 0, fmt.Errorf("channel %d: truncated gate lookahead at %#x", ch, v.pc)
			}
			// CMP.B #$e0; BLT (0x4b8). A positive note followed by a
			// tie also holds DMA open, as heard in the office cue.
			next := s.data[v.pc]
			if next != 0x83 && !(int8(next) >= -32 && s.data[v.pc+1] == 0x83) {
				out.setDMA(ch, false)
			}
		default:
			err = s.sustain(ch, v, out)
		}
		if err != nil {
			return 0, fmt.Errorf("channel %d at module offset %#x: %w", ch, v.pc, err)
		}
	}
	return wraps, nil
}

func (s *score) period(v *scoreVoice) (int, error) {
	index := int(v.note + byte(s.state.transpose) + byte(v.transpose))
	at := periodTable + 2*index
	if at+2 > 0x868 {
		return 0, fmt.Errorf("invalid period index %d", index)
	}
	// 68000 MULU.W followed by LSR.L #10, see module offsets 0x524–0x534.
	p := int(uint32(wordAt(s.data, at)) * uint32(s.instruments[v.instrument].basePeriod) >> 10)
	if p < 1 || p > 65535 {
		return 0, fmt.Errorf("invalid sample period %d", p)
	}
	return p, nil
}

func (s *score) sustain(ch int, v *scoreVoice, out registers) error {
	p, err := s.period(v)
	if err != nil {
		return err
	}
	v.pitchPos = !v.pitchPos // the two executed pitch entries both add zero
	if v.slide {
		if v.slideWait > 0 {
			v.slideWait--
		} else {
			v.slideTotal += int16(v.slideRate)
			p -= int(v.slideTotal)
		}
	}
	if v.vibrato {
		if v.vibRising {
			v.vibLevel += v.vibStep
			if v.vibLevel == v.vibDepth {
				v.vibRising = false
			}
		} else {
			v.vibLevel -= v.vibStep
			if v.vibLevel == 0 {
				v.vibRising = true
				v.vibPositive = !v.vibPositive
			}
		}
		delta := int(int8(v.vibLevel))
		if v.vibPositive {
			p += delta
		} else {
			p -= delta
		}
	}
	if p < 1 || p > 65535 {
		return fmt.Errorf("invalid modulated period %d", p)
	}
	out.setPeriod(ch, p)
	// Initial rests have no envelope. The first note installs a valid cursor.
	if v.envPos == 0 {
		return nil
	}
	if v.envLeft != 0 {
		v.envLeft--
		return nil
	}
	if v.envPos >= sampleTable {
		return fmt.Errorf("unterminated volume envelope")
	}
	a := s.data[v.envPos]
	v.envLeft = v.envRate
	if a&0x80 == 0 {
		v.envPos++
	}
	out.setVolume(ch, min(64, int(a&127)*32/64))
	return nil
}
