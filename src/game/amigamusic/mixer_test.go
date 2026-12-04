package amigamusic

import "testing"

func startVoice(p *paula, ch, start, size, period, gain int) {
	p.setRange(ch, start, size)
	p.setPeriod(ch, period)
	p.setVolume(ch, gain)
	p.setDMA(ch, true)
}

func TestDMAFetchAndReload(t *testing.T) {
	// Period 203 corresponds to 2.524 output frames per fetched byte.
	// The phase survives the transition from attack to a different reload.
	p := paula{memory: []byte{1, 2, 3, 4, 0xfd, 0xfe}}
	startVoice(&p, 0, 0, 4, 203, 32)
	p.setRange(0, 4, 2)
	got := make([]int16, 2*25)
	p.mix(got)
	for frame := 0; frame < len(got)/2; frame++ {
		want := int16(0)
		if frame >= 2 {
			// Number of source fetches up through this output bin (its
			// right endpoint is exclusive); first fetch occurs at time 0.
			source := int((int64(frame-2+1)*palClock - 1) / (203 * sampleRate))
			if source >= 4 {
				source = 4 + (source-4)%2
			}
			want = int16(int8(p.memory[source])) * 64
		}
		if got[frame*2] != want || got[frame*2+1] != 0 {
			t.Fatalf("frame %d: %v, want [%d 0]", frame, got[2*frame:2*frame+2], want)
		}
	}
	if p.err != nil {
		t.Fatal(p.err)
	}
}

func TestDMASilentMovementAndPitch(t *testing.T) {
	p := paula{memory: []byte{1, 2, 3, 4, 5, 6, 7, 8}}
	startVoice(&p, 1, 0, 8, 207, 0)
	// Compare against the same voice playing audibly. Its position and
	// output after unmuting at the next fetch must agree exactly.
	q := p
	q.setVolume(1, 63)
	var muted, audible [32]int16
	p.mix(muted[:])
	q.mix(audible[:])
	if muted != [32]int16{} || audible == muted || p.voices[1].next == 0 {
		t.Fatal("silent DMA failed to advance")
	}
	phase := p.voices[1].remaining
	p.setVolume(1, 63)
	p.setPeriod(1, 310)
	q.setPeriod(1, 310)
	if p.voices[1].remaining != phase || p.voices[1].next != q.voices[1].next {
		t.Fatal("register update reset sample phase")
	}
	p.mix(muted[:])
	q.mix(audible[:])
	if muted[6] != 0 || muted[7] == 0 || p.voices[1] != q.voices[1] {
		t.Fatalf("gain restore or routing: %v vs %v", muted, audible)
	}
	for i := 8; i < len(muted); i++ {
		if muted[i] != audible[i] {
			t.Fatal("gain changed cursor")
		}
	}
}

func TestDMAChannelOrderAndRails(t *testing.T) {
	p := paula{memory: []byte{128, 128, 127, 127}}
	startVoice(&p, 0, 0, 2, 200, 64)
	startVoice(&p, 3, 0, 2, 200, 64)
	startVoice(&p, 1, 2, 2, 200, 64)
	startVoice(&p, 2, 2, 2, 200, 64)
	var block [12]int16
	p.mix(block[:])
	if p.err != nil || block[4] != -32768 || block[5] != 32512 {
		t.Fatalf("stereo at both extremes: %v %v", block, p.err)
	}
	// Rewriting DMA enable while it is active must preserve fetch state.
	v := p.voices[2]
	p.setDMA(2, true)
	if v != p.voices[2] {
		t.Fatal("spurious retrigger")
	}
}

func TestDMARejectsInvalidRegisters(t *testing.T) {
	tests := map[string]func(*paula){
		"odd start":        func(p *paula) { p.setRange(0, 1, 2) },
		"short":            func(p *paula) { p.setRange(0, 0, 1) },
		"outside bank":     func(p *paula) { p.setRange(0, 2, 4) },
		"max int":          func(p *paula) { p.setRange(0, int(^uint(0)>>1), 4) },
		"period zero":      func(p *paula) { p.setPeriod(0, 0) },
		"period overflow":  func(p *paula) { p.setPeriod(0, 65536) },
		"volume overflow":  func(p *paula) { p.setVolume(0, 65) },
		"incomplete setup": func(p *paula) { p.setDMA(0, true) },
	}
	for name, f := range tests {
		t.Run(name, func(t *testing.T) {
			p := paula{memory: make([]byte, 4)}
			f(&p)
			if p.err == nil {
				t.Fatal("accepted invalid register")
			}
		})
	}
}
