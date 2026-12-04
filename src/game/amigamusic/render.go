package amigamusic

import "fmt"

// Bounds measures decoded stereo frames from the first output sample.
// LoopEndFrame is exclusive and is also the total stored frame count.
type Bounds struct {
	FirstCompletionFrame int
	LoopStartFrame       int
	LoopEndFrame         int
}

type performance struct {
	score *score
	paula paula
}

func (p *performance) advance(block []int16) (uint8, error) {
	wraps, err := p.score.step(&p.paula)
	if err != nil {
		return 0, err
	}
	if p.paula.err != nil {
		return 0, p.paula.err
	}
	p.paula.mix(block)
	return wraps, nil
}

type cycleState struct {
	score  scoreState
	voices [4]dmaVoice
}

// RenderSong renders the initial attack and one exact joint repeating cycle.
// The callback receives borrowed, interleaved stereo S16 for one score tick.
// A caller must discard its partial output on any error.
func RenderSong(module []byte, song int, emit func(interleaved []int16) error) (Bounds, error) {
	s, err := newScore(module, song)
	if err != nil {
		return Bounds{}, err
	}
	if emit == nil {
		return Bounds{}, fmt.Errorf("song %d: missing PCM destination", song)
	}
	p := performance{score: s, paula: paula{memory: module}}
	const maxTicks = 16384 // longest verified attack plus full cycle: 6,145 ticks
	history := make(map[cycleState]int)
	var heard uint8
	var bounds Bounds
	var pcm [tickFrames * 2]int16
	for tick := 1; tick <= maxTicks; tick++ {
		wraps, err := p.advance(pcm[:])
		if err != nil {
			return Bounds{}, fmt.Errorf("song %d tick %d: %w", song, tick, err)
		}
		if err = emit(pcm[:]); err != nil {
			return Bounds{}, err
		}
		frame := tick * tickFrames
		heard |= wraps
		if heard == 15 && bounds.FirstCompletionFrame == 0 {
			bounds.FirstCompletionFrame = frame
		}
		// Structural equality includes all future-dependent state. The map
		// compares the complete key even when its internal hashes collide.
		state := cycleState{s.state, p.paula.voices}
		if previous, ok := history[state]; ok {
			if heard != 15 {
				return Bounds{}, fmt.Errorf("song %d repeated before all channels completed", song)
			}
			bounds.LoopStartFrame, bounds.LoopEndFrame = previous, frame
			return bounds, nil
		}
		history[state] = frame
	}
	return Bounds{}, fmt.Errorf("song %d has no verified cycle within %d ticks", song, maxTicks)
}
