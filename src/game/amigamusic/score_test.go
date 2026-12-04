package amigamusic

import (
	"encoding/binary"
	"strings"
	"testing"
)

// A made-up score that exercises the verified layout without distributing
// the game module, samples, or an extracted event stream.
const testPattern = 0x940

func syntheticScore(pattern ...byte) []byte {
	b := make([]byte, moduleBytes)
	put := binary.BigEndian.PutUint16
	pos := sampleTable
	for i := 0; i < 14; i++ {
		n := 4
		if i == 13 {
			n = silenceStart - pos - 6
		}
		binary.BigEndian.PutUint32(b[pos:], uint32(n))
		put(b[pos+4:], 8400)
		binary.BigEndian.PutUint32(b[0x1e2+12*i+4:], ^uint32(0))
		pos += 6 + n
	}
	for song := 0; song < 9; song++ {
		a := scoreDirectory + 10*song
		b[a] = 4
		for c := 0; c < 4; c++ {
			put(b[a+2+2*c:], listsStart+0xc6a)
		}
	}
	put(b[listsStart:], testPattern+0xc6a)
	put(b[envTable:], envTable+33+0xc6a)
	copy(b[envTable+32:], []byte{0, 64, 32, 0xc0})
	b[pitchProgram+1] = 0x80
	for i := periodTable; i < 0x868; i += 2 {
		put(b[i:], 1024)
	}
	copy(b[testPattern:], pattern)
	return b
}

func TestDWRejectsMalformedInputs(t *testing.T) {
	base := func() []byte { return syntheticScore(0xa0, 0xe0, 0x04, 0x80) }
	for _, id := range []int{-1, 9} {
		if _, err := newScore(base(), id); err == nil {
			t.Fatalf("song %d accepted", id)
		}
	}
	if _, err := newScore(base()[:moduleBytes-1], 0); err == nil {
		t.Fatal("truncated sample directory accepted")
	}
	cases := []struct {
		name   string
		change func([]byte)
		reason string
	}{
		{"zero rate", func(b []byte) { clear(b[sampleTable+4 : sampleTable+6]) }, "instrument 0"},
		{"zero duration multiplier", func(b []byte) { b[scoreDirectory] = 0 }, "timing"},
		{"sample overrun", func(b []byte) { b[sampleTable] = 255 }, "instrument 0"},
		{"odd loop", func(b []byte) { binary.BigEndian.PutUint32(b[0x1e6:], 1) }, "instrument 0"},
		{"loop beyond end", func(b []byte) { binary.BigEndian.PutUint32(b[0x1e6:], 4) }, "instrument 0"},
		{"invalid head", func(b []byte) { clear(b[scoreDirectory+2 : scoreDirectory+4]) }, "order offset"},
		{"empty head", func(b []byte) { clear(b[listsStart : listsStart+2]) }, "invalid pattern"},
		{"unknown command", func(b []byte) { b[testPattern] = 0x84 }, "unsupported DW command"},
		{"zero time cycle", func(b []byte) { b[testPattern] = 0x80 }, "budget"},
		{"missing operand", func(b []byte) { binary.BigEndian.PutUint16(b[listsStart:], scoreLimit-1+0xc6a); b[scoreLimit-1] = 0x81 }, "truncated score command"},
		{"bad voice index", func(b []byte) { b[testPattern] = 0xbe }, "invalid instrument"},
		{"bad envelope", func(b []byte) { clear(b[envTable : envTable+2]) }, "invalid envelope"},
		{"bad note", func(b []byte) { b[testPattern+2] = 0x77 }, "period index"},
		{"zero period", func(b []byte) { clear(b[periodTable:0x868]) }, "invalid sample period"},
		{"bad replacement order", func(b []byte) { copy(b[testPattern:], []byte{0x89, 0, 1}) }, "replacement order"},
		{"missing duration", func(b []byte) { b[testPattern] = 0x83 }, "before duration"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := base()
			c.change(b)
			s, err := newScore(b, 0)
			if err == nil {
				_, err = s.step(&traceOutput{})
			}
			if err == nil || !strings.Contains(err.Error(), c.reason) {
				t.Fatalf("wanted %q, got %v", c.reason, err)
			}
		})
	}
}

func TestDWAttackAndSignedGate(t *testing.T) {
	// Two consecutive notes followed by a tie expose the original signed gate
	// comparison at 0x4bc. A second DMA enable has no effect on a running voice.
	b := syntheticScore(0x85, 1, 0x88, 255, 0xa0, 0xb0, 0xe0, 0x86, 1, 2, 0x04, 0x05, 0x83, 0x80)
	binary.BigEndian.PutUint16(b[periodTable+8:], 1448)
	s, err := newScore(b, 7)
	if err != nil {
		t.Fatal(err)
	}
	var r traceOutput
	for tick := 1; tick <= 13; tick++ {
		wraps, err := s.step(&r)
		if err != nil {
			t.Fatal(err)
		}
		switch tick {
		case 1:
			if r[0].period != 602 || r[0].volume != 32 || r[0].length != 4 {
				t.Fatalf("attack %+v", r[0])
			}
		case 2:
			if r[0].period != 603 || r[0].volume != 16 || r[0].start != silenceStart {
				t.Fatalf("sustain %+v", r[0])
			}
		case 4, 8:
			if r[0].enable != 1 {
				t.Fatalf("gate closed at %d", tick)
			}
		case 12:
			if r[0].enable != 0 {
				t.Fatal("gate stayed open before order advance")
			}
		case 13:
			if wraps != 15 {
				t.Fatalf("wrap bits %x", wraps)
			}
		}
	}
}

func TestDWDelayedSlideAndReplacement(t *testing.T) {
	b := syntheticScore(0xa0, 0xe1, 0x81, 255, 1, 0, 0x89, 0x15, 0x8e, 0x80)
	// 0x158e resolves to order table 0x924. It contains a single rest.
	binary.BigEndian.PutUint16(b[0x924:], 0x960+0xc6a)
	b[0x960] = 0x82
	b[0x961] = 0x80
	s, err := newScore(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	var r traceOutput
	for tick := 1; tick <= 17; tick++ {
		mask, err := s.step(&r)
		if err != nil {
			t.Fatal(err)
		}
		switch tick {
		case 2:
			if r[0].period != 426 {
				t.Fatal(r[0].period)
			}
		case 3:
			if r[0].period != 427 {
				t.Fatal(r[0].period)
			}
		case 9:
			if mask != 0 || s.state.voices[0].order != 0x924 || r[0].enable != 0 {
				t.Fatal("head replacement or rest failed")
			}
		case 17:
			if mask != 15 {
				t.Fatalf("new order did not wrap: %d", mask)
			}
		}
	}
}
