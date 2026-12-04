package amigaaudio

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"sort"
)

const edition = "Gunship 2000 AGA V3.32 (29 May 1994)"
const frontPool = "fe_snd.bin"
const flightPool = "flight.s8"

type Sample struct {
	ID, Category, Source, SHA256 string
	Offset, Length               int
	Pool                         string
	PoolOffset                   int
	Loop                         *[2]int `json:",omitempty"` // signed mono PCM frame interval, end exclusive
	NominalHz                    int     `json:",omitempty"`
	// These are the six-byte source prefixes, independent of actual DMA lengths.
	PrefixLength uint32 `json:",omitempty"`
	PrefixWord   uint16 `json:",omitempty"`
}

type Descriptor struct {
	Index, TableOffset, Offset, Words, Period, Volume int
	StopCount                                         int32
	Sample                                            string
}

type Phrase struct {
	ID          string
	Offset      int
	Descriptors []int
}

type EffectCall struct {
	Offset, Descriptor, Priority, Flags, Volume, Period int
}

type Sequence struct {
	Index, Offset int
	Header        string
	ChannelChains [4]int
}

type EffectTick struct{ Offset, Period int }
type FrontEffect struct {
	Index, Offset, Words, Duration, Envelope, VolumeTick int
	RawHex                                               string
	Waves                                                []string
	FirstUpdates                                         []EffectTick
}

type FrontEvent struct{ Kind, Selector int }

// The pitch target is Bias+(Reference-StateWord)*Scale. SourceWord is a
// hunk-relative operand in gs2.run. The two inputs have different meanings.
type RotorLayer struct {
	Descriptor, CallOffset, SourceWord, Bias, Reference, Scale int
	TargetVolume, VolumeSlew, PeriodSlew, Flags, Priority      int
}

type Manifest struct {
	Version             int
	Edition, Encoding   string
	PALClock, NTSCClock int
	Resources           map[string]Resource
	Samples             []Sample
	Flight              []Descriptor
	Speech              []Phrase
	FlightCalls         []EffectCall
	Helicopter          []RotorLayer
	FrontEvents         []FrontEvent
	Effects             []FrontEffect
	Songs               []Sequence
	ModuleLength        int
	ModuleSHA256        string
}

func word(b []byte, i int) int    { return int(binary.BigEndian.Uint16(b[i:])) }
func long(b []byte, i int) uint32 { return binary.BigEndian.Uint32(b[i:]) }

func (m *Manifest) front(b []byte) {
	m.ModuleLength = 55904
	m.ModuleSHA256 = digest(b[:m.ModuleLength])
	add := func(id, category string, at, n, hz int, loop *[2]int) {
		m.Samples = append(m.Samples, Sample{ID: id, Category: category, Source: frontPool, Offset: at, Length: n, Pool: frontPool, PoolOffset: at, SHA256: digest(b[at : at+n]), Loop: loop, NominalHz: hz})
	}
	start := 0x1828
	for i := 0; i < 14; i++ {
		length, hz := int(long(b, start)), word(b, start+4)
		sustain := int(int32(long(b, 0x1e2+12*i+4)))
		var loop *[2]int
		if sustain >= 0 {
			loop = &[2]int{sustain, length}
		}
		add(fmt.Sprintf("fe-inst-%02d", i), "music instrument", start+6, length, hz, loop)
		start += 6 + length
	}
	add("fe-dma-silence", "DMA silence", start, 64, 0, &[2]int{0, 64})
	base := start + 64
	for _, addr := range []int{0, 256} {
		add(fmt.Sprintf("fe-slot-%04x", addr), "unused candidate", base+addr, 128, 0, nil)
	}
	seen := map[string]bool{}
	for i := 0; i < 47; i++ {
		p := 0x1228 + 24*i
		row := b[p : p+24]
		e := FrontEffect{Index: i, Offset: p, Words: word(row, 22), Duration: int(row[18]), Envelope: int(row[20]), VolumeTick: int(row[19]), RawHex: hex.EncodeToString(row)}
		// The circular address mask spans eight updates, unless the original
		// timer expires first. Its two pointer operands may include an unused 0.
		control := frontProgram(row)
		for t := 1; t <= 8 && (e.Duration == 0 || t < e.Duration); t++ {
			tick := control.update(t)
			e.FirstUpdates = append(e.FirstUpdates, tick)
			addr := tick.Offset
			n := 2 * e.Words
			id := fmt.Sprintf("fe-fx-%04x-%04x", addr, n)
			if !seen[id] {
				hz := 0
				if addr == 3776 {
					hz = word(b, base+addr-2)
				}
				add(id, "effect DMA window", base+addr, n, hz, &[2]int{0, n})
				seen[id] = true
			}
			if len(e.Waves) == 0 || (len(e.Waves) == 1 && e.Waves[0] != id) {
				e.Waves = append(e.Waves, id)
			}
		}
		m.Effects = append(m.Effects, e)
	}
	for i := 0; i < 9; i++ {
		p := 0x8ba + 10*i
		s := Sequence{Index: i, Offset: p, Header: hex.EncodeToString(b[p : p+2])}
		for c := range s.ChannelChains {
			s.ChannelChains[c] = word(b, p+2+2*c) - 0xc6a
		}
		m.Songs = append(m.Songs, s)
	}
	m.FrontEvents = v332FrontEvents[:]
}

func (m *Manifest) flight(b []byte) ([]byte, error) {
	const table = 0x222c0
	byOffset := map[int][]int{}
	for i, row := range v332Descriptors {
		d := Descriptor{Index: i, TableOffset: table + i*16, Offset: row.Offset, Words: row.Words, Period: row.Period, Volume: row.Volume, StopCount: row.StopCount}
		m.Flight = append(m.Flight, d)
		byOffset[d.Offset] = append(byOffset[d.Offset], i)
	}
	var starts []int
	for offset := range byOffset {
		starts = append(starts, offset)
	}
	sort.Ints(starts)
	// Keep distinct source ranges and descriptors even when their PCM is
	// identical, e.g. flight-03 is also DW instrument 10.
	shared := map[string]Sample{}
	for _, s := range m.Samples {
		shared[s.SHA256] = s
	}
	var pcm []byte
	next := 6
	for i, offset := range starts {
		refs := byOffset[offset]
		first := m.Flight[refs[0]]
		length := 2 * first.Words
		if offset != next || offset+length > len(b) {
			return nil, fmt.Errorf("noncontiguous flight range at %d", offset)
		}
		next = offset + length + 6
		id := fmt.Sprintf("flight-%02d", i)
		s := Sample{ID: id, Category: "flight effect", Source: "flt_snd.bin", Offset: offset, Length: length, Pool: flightPool, PoolOffset: len(pcm), SHA256: digest(b[offset : offset+length]), PrefixLength: long(b, offset-6), PrefixWord: uint16(word(b, offset-2))}
		switch first.Index {
		case 0, 2:
			s.Category = "helicopter"
		case 31, 32:
			s.Category = "cockpit warning"
		default:
			if first.Period == 268 {
				s.Category = "speech component"
			}
		}
		if first.StopCount < 0 {
			s.Loop = &[2]int{0, length}
		}
		for _, n := range refs {
			m.Flight[n].Sample = id
		}
		if other, ok := shared[s.SHA256]; ok {
			s.Pool, s.PoolOffset = other.Pool, other.PoolOffset
		} else {
			pcm = append(pcm, b[offset:offset+length]...)
		}
		shared[s.SHA256] = s
		m.Samples = append(m.Samples, s)
	}
	if next != len(b)+6 {
		return nil, fmt.Errorf("unaccounted flight bank tail")
	}
	phraseOffset := 0x2228c
	for i, indices := range v332Speech {
		m.Speech = append(m.Speech, Phrase{ID: fmt.Sprintf("flight-phrase-%02d", i), Offset: phraseOffset, Descriptors: indices})
		phraseOffset += len(indices) + 1 // one terminator after each reference list
	}
	m.FlightCalls = v332FlightCalls[:]
	// gs2.run 0x152b6..0x15426. Slew factors multiply the signed state
	// word at hunk-relative 0xc67e, then use the high word after doubling.
	m.Helicopter = []RotorLayer{
		{0, 0x1535c, 0xc6ec, 500, 308, 8, 32, 4, 100, 0x6c, 20},
		{2, 0x15402, 0xc6fa, 500, 31, 16, 32, 4, 40, 0x6c, 0},
	}
	return pcm, nil
}
