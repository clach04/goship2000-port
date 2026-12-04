package amigaaudio

import (
	"fmt"
	"math/bits"
)

// V3.32 front driver, fe_snd.bin at 0x1228. Period arithmetic wraps as a
// 68000 word before the hardware minimum is applied. The reload mask selects
// the address for the *next* DMA loop, not an unconditional restart.
type frontRegisters struct {
	row                 []byte
	period              int16
	modMask, reloadMask byte
}

func frontProgram(row []byte) frontRegisters {
	return frontRegisters{row, int16(word(row, 8)), row[16], row[17]}
}
func (s *frontRegisters) update(tick int) EffectTick {
	r := s.row
	if n := int(r[15]); n != 0 && tick%n == 0 {
		s.period += int16(word(r, 4+2*int(s.modMask&1)))
		s.modMask = bits.RotateLeft8(s.modMask, -1)
	}
	s.period += int16(word(r, 0))
	if n := int(r[14]); n != 0 && tick%n == 0 {
		s.period = int16(word(r, 2))
	}
	offset := word(r, 10+int(s.reloadMask&1)*2)
	s.reloadMask = bits.RotateLeft8(s.reloadMask, -1)
	return EffectTick{offset, max(124, int(s.period))}
}

// RenderFrontEffect prepares one finite original program from the verified
// source bank. Its result has the amplitude of the original occupied side;
// menu centering or intro placement is a separate playback decision.
func (p *Prepared) RenderFrontEffect(index, rate int) ([]int16, error) {
	if index < 0 || index >= len(p.Manifest.Effects) || rate < 8000 || rate > 96000 {
		return nil, fmt.Errorf("invalid Amiga effect %d or output rate %d", index, rate)
	}
	e := p.Manifest.Effects[index]
	bank := p.FrontBank
	if e.Offset < 0 || e.Offset > len(bank)-24 || e.Duration <= 1 || e.Duration > 255 || e.Words <= 0 || e.Words > 32767 || p.Manifest.ModuleLength < 0 || p.Manifest.ModuleLength > len(bank) || p.Manifest.PALClock <= 0 {
		return nil, fmt.Errorf("invalid Amiga effect record %d", index)
	}
	r := frontProgram(bank[e.Offset : e.Offset+24])
	ep := 0x1690 + 2*int(r.row[20])
	if ep > len(bank)-2 {
		return nil, fmt.Errorf("invalid Amiga effect envelope index %d", index)
	}
	start := word(bank, ep) - 0xc6a
	if start < 0 || start >= len(bank) {
		return nil, fmt.Errorf("invalid Amiga effect envelope %d", index)
	}
	env := start
	// Round cumulative boundaries rather than approximating 49,716/50.
	boundary := func(tick int) int { return (tick*rate + 25) / 50 }
	out := make([]int16, boundary(e.Duration-1))
	var phase int64
	var address, bytesLeft, held, volume int
	updateIn := byte(1)
	for tick := 1; tick < e.Duration; tick++ {
		v := r.update(tick)
		reload := p.Manifest.ModuleLength + v.Offset
		if reload > len(bank)-2*e.Words {
			return nil, fmt.Errorf("invalid Amiga effect %d DMA window", index)
		}
		updateIn--
		if updateIn == 0 {
			updateIn = r.row[19]
			if env >= len(bank) {
				return nil, fmt.Errorf("unterminated Amiga effect %d envelope", index)
			}
			if bank[env] == 128 {
				env = start
			}
			val := bank[env]
			if val < 128 {
				if val > 64 {
					return nil, fmt.Errorf("invalid Amiga effect %d volume %d", index, val)
				}
				volume = int(val)
				env++
			}
		}
		for n := boundary(tick - 1); n < boundary(tick); n++ {
			for phase <= 0 {
				if bytesLeft == 0 {
					address, bytesLeft = reload, 2*e.Words
				}
				held = int(int8(bank[address]))
				address++
				bytesLeft--
				phase += int64(rate) * int64(v.Period)
			}
			out[n] = int16(held * volume * 2)
			phase -= int64(p.Manifest.PALClock)
		}
	}
	return out, nil
}
