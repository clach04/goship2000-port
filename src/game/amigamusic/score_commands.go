package amigamusic

import "fmt"

func (s *score) read(v *scoreVoice, n int) ([]byte, error) {
	if v.pc < listsStart || v.pc+n > scoreLimit {
		return nil, fmt.Errorf("truncated score command at %#x", v.pc)
	}
	a := s.data[v.pc : v.pc+n]
	v.pc += n
	return a, nil
}

// commands consumes the zero-time setup for one note, rest or tie. The
// operation budget also rejects malformed cycles of empty patterns.
func (s *score) commands(ch int, v *scoreVoice, out registers) (bool, error) {
	wrapped := false
	v.slide = false
	for i := 0; i < 512; i++ {
		at := v.pc
		a, err := s.read(v, 1)
		if err != nil {
			return false, err
		}
		op := a[0]
		switch {
		case op < 0x80:
			if v.duration == 0 || v.env == 0 {
				return false, fmt.Errorf("attack before duration or envelope at %#x", at)
			}
			v.note = op
			p, err := s.period(v)
			if err != nil {
				return false, err
			}
			inst := s.instruments[v.instrument]
			v.envPos = v.env + 1
			v.envLeft = v.envRate
			out.setRange(ch, inst.start, inst.length)
			out.setPeriod(ch, p)
			out.setVolume(ch, min(64, int(s.data[v.env]&127)*32/64))
			out.setDMA(ch, true)
			v.reload = true
			v.left = v.duration
			return wrapped, nil
		case op >= 0xe0:
			v.duration = s.speed * (int(op) - 0xdf)
		case op >= 0xb0:
			v.instrument = op - 0xb0
			if int(v.instrument) >= len(s.instruments) {
				return false, fmt.Errorf("invalid instrument %d", v.instrument)
			}
		case op >= 0xa0:
			env := relative(s.data, envTable+2*int(op-0xa0))
			if env <= envTable+32 || env >= sampleTable {
				return false, fmt.Errorf("invalid envelope offset %#x", env)
			}
			v.env = env
			v.envRate = s.data[env-1]
		case op == 0x80:
			w, err := s.nextPattern(v)
			if err != nil {
				return false, err
			}
			wrapped = wrapped || w
		case op == 0x81:
			a, err := s.read(v, 2)
			if err != nil {
				return false, err
			}
			v.slide = true
			v.slideRate = int8(a[0])
			v.slideWait = a[1]
			v.slideTotal = 0
		case op == 0x82 || op == 0x83:
			if v.duration == 0 {
				return false, fmt.Errorf("rest or tie before duration at %#x", at)
			}
			if op == 0x82 {
				out.setRange(ch, silenceStart, 64)
				out.setDMA(ch, false)
			}
			v.left = v.duration
			return wrapped, nil
		case op == 0x85 || op == 0x88:
			a, err := s.read(v, 1)
			if err != nil {
				return false, err
			}
			if op == 0x85 {
				s.state.transpose = int8(a[0])
			} else {
				v.transpose = int8(a[0])
			}
		case op == 0x86:
			a, err := s.read(v, 2)
			if err != nil {
				return false, err
			}
			v.vibrato = true
			v.vibRising = true
			v.vibPositive = true
			v.vibLevel = 0
			v.vibStep = a[0]
			v.vibDepth = a[1]
		case op == 0x89:
			a, err := s.read(v, 2)
			if err != nil {
				return false, err
			}
			v.order = relative(a, 0)
			v.orderPos = 0
			if v.order < listsStart || v.order+2 > scoreLimit || v.order&1 != 0 {
				return false, fmt.Errorf("invalid replacement order %#x", v.order)
			}
		default:
			return false, fmt.Errorf("unsupported DW command %#02x at %#x", op, at)
		}
	}
	return false, fmt.Errorf("DW control operation budget exhausted")
}
