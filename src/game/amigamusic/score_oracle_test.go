package amigamusic

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type traceRegister struct{ enable, start, length, period, volume int }
type traceOutput [4]traceRegister

func (r *traceOutput) setDMA(c int, b bool) {
	r[c].enable = 0
	if b {
		r[c].enable = 1
	}
}
func (r *traceOutput) setPeriod(c, n int)   { r[c].period = n }
func (r *traceOutput) setVolume(c, n int)   { r[c].volume = n }
func (r *traceOutput) setRange(c, a, n int) { r[c].start = a; r[c].length = n }

// TestDWReferenceRegisters compares the independent, previously captured
// per-update Flod reference with the native decoder. The privately supplied
// trace addresses index concatenated samples rather than the DW file.
func TestDWReferenceRegisters(t *testing.T) {
	dir := os.Getenv("GOSHIP_DW_TRACES")
	path := os.Getenv("GOSHIP_DW_MODULE")
	if dir == "" || path == "" {
		t.Skip("requires private AGA.3a DW traces and module")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for song := 0; song < 9; song++ {
		t.Run(fmt.Sprint(song), func(t *testing.T) {
			s, err := newScore(data, song)
			if err != nil {
				t.Fatal(err)
			}
			file, err := os.Open(filepath.Join(dir, fmt.Sprintf("tick-%d.jsonl.gz", song)))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			stream, err := gzip.NewReader(file)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()
			var regs traceOutput
			for ch := range regs {
				regs[ch].period = 50
			}
			var first [4]int
			count := 0
			var signedGateTicks []int
			scan := bufio.NewScanner(stream)
			for scan.Scan() {
				var row [3]json.RawMessage
				if err := json.Unmarshal(scan.Bytes(), &row); err != nil {
					t.Fatal(err)
				}
				var tick int
				var expected [4][11]int
				if err := json.Unmarshal(row[0], &tick); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(row[2], &expected); err != nil {
					t.Fatal(err)
				}
				count++
				if tick != count {
					t.Fatal("trace tick discontinuity")
				}
				mask, err := s.step(&regs)
				if err != nil {
					t.Fatalf("tick %d: %v", tick, err)
				}
				for ch, v := range s.state.voices {
					if first[ch] == 0 && mask&(1<<ch) != 0 {
						first[ch] = tick
					}
					r := regs[ch]
					addr := 0
					for _, inst := range s.instruments {
						if r.start >= inst.start && r.start < inst.start+inst.length {
							addr += r.start - inst.start
							break
						}
						addr += inst.length
					}
					actual := [11]int{ch, v.pc, v.order, v.orderPos, int(v.instrument), v.left, r.enable, addr, r.length, r.period, r.volume}
					// Flod reads instruction bytes as volume while no envelope has ever
					// started. These writes are to disabled channels. Compare every audible
					// volume and every other register, including during rests.
					if v.envPos == 0 && r.enable == 0 {
						actual[10] = expected[ch][10]
					}
					// The original 68000 signed gate lookahead skips DMA clear for
					// note 0x22 immediately followed by tie at 0xa8f. UADE also
					// changes the period without a fresh DMA start on this attack.
					if song == 0 && ch == 3 && v.pc == 0xa8f && v.left == 1 {
						if r.enable != 1 || expected[ch][6] != 0 {
							t.Fatal("original vs Flod gate control lost")
						}
						signedGateTicks = append(signedGateTicks, tick)
						expected[ch][6] = 1
					}
					if actual != expected[ch] {
						t.Fatalf("tick %d ch %d native %v expected %v state %+v", tick, ch, actual, expected[ch], v)
					}
				}
			}
			if err := scan.Err(); err != nil {
				t.Fatal(err)
			}
			if len(signedGateTicks) > 0 {
				t.Logf("original signed gate, different from Flod at ticks %v", signedGateTicks)
			}
			if count == 0 {
				t.Fatal("no ticks read")
			}
			t.Logf("ticks=%d four-channel snapshots=%d first channel wraps=%v", count, count*4, first)
		})
	}
}
