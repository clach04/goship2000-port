package amigaaudio

import (
	"encoding/binary"
	"slices"
	"testing"
)

// Use one byte per sample frame so both reload windows and the exact envelope
// writes can be checked without copying a commercial sample or its envelope.
func TestFrontEffectDMAEnvelopeAndTimer(t *testing.T) {
	const rate = 8000
	bank := make([]byte, 0x1800)
	binary.BigEndian.PutUint16(bank[8:], 124)
	binary.BigEndian.PutUint16(bank[12:], 2)
	bank[17], bank[19] = 2, 1 // alternate reload selected on the second tick
	binary.BigEndian.PutUint16(bank[0x1690:], 0xc6a+28)
	copy(bank[28:], []byte{2, 4, 0xff})
	pool := 0x1700
	copy(bank[pool:], []byte{1, 254, 3, 252})
	p := Prepared{Manifest: Manifest{ModuleLength: pool, PALClock: rate * 124, Effects: []FrontEffect{{Words: 1, Duration: 4}}}, FrontBank: bank}
	out, err := p.RenderFrontEffect(0, rate)
	if err != nil || len(out) != 480 {
		t.Fatalf("render %d frames: %v", len(out), err)
	}
	for _, x := range []struct {
		n    int
		want []int16
	}{{0, []int16{4, -8, 4, -8}}, {158, []int16{4, -8, 24, -32}}, {318, []int16{24, -32, 8, -16}}, {478, []int16{8, -16}}} {
		if v := out[x.n : x.n+len(x.want)]; !slices.Equal(v, x.want) {
			t.Fatalf("at %d: %v want %v", x.n, v, x.want)
		}
	}
	for _, bad := range []int{-1, 1} {
		if _, err := p.RenderFrontEffect(bad, rate); err == nil {
			t.Fatal("invalid index", bad)
		}
	}
	p.Manifest.Effects[0].Words = 0x500
	if _, err := p.RenderFrontEffect(0, rate); err == nil {
		t.Fatal("out of range DMA accepted")
	}
}
