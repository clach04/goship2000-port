package menus

import (
	"math"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/sounds"
)

func TestTitleActionsFollowFrameCrossings(t *testing.T) {
	for _, hz := range []int{4, 10, 20, 60, 144} {
		a := testStartupAssets()
		a.Stages[1].Frames = make([]assets.StartupFrame, 480)
		for i := range a.Stages[1].Frames {
			a.Stages[1].Frames[i].HoldSeconds = .05
		}
		p, err := NewStartupPlayback(a)
		if err != nil {
			t.Fatal(err)
		}
		p.Skip()
		next := 0
		wanted := []struct {
			frame  int
			action sounds.IntroAction
		}{{466, sounds.IntroLaunch}, {468, sounds.IntroLaunch}, {474, sounds.IntroImpact}}
		for update := 0; !p.Done; update++ {
			p.Advance(1 / float64(hz))
			for _, q := range p.titleActions[:p.titleCount] {
				if next == len(wanted) {
					t.Fatalf("%d Hz extra attack", hz)
				}
				expected := wanted[next]
				at := float64(update)/float64(hz) + float64(q.offsetFrames)/assets.AudioSampleRate
				if q.action != expected.action || math.Abs(at-float64(expected.frame)*.05) > .51/assets.AudioSampleRate {
					t.Fatalf("%d Hz event %d at %.7f seconds, want GST frame %d", hz, q.action, at, expected.frame)
				}
				next++
			}
			p.titleCount = 0
		}
		if next != len(wanted) {
			t.Fatalf("%d Hz emitted %d actions", hz, next)
		}
	}
}

func TestSkippingTitleCancelsUndrainedActions(t *testing.T) {
	a := testStartupAssets()
	a.Stages[1].Frames = make([]assets.StartupFrame, 480)
	a.Stages[1].Frames[466].HoldSeconds = .1
	a.Stages[1].Frames[474].HoldSeconds = 1
	p, err := NewStartupPlayback(a)
	if err != nil {
		t.Fatal(err)
	}
	p.Skip()
	p.Advance(0)
	if p.Frame != 466 || p.titleCount != 1 {
		t.Fatal(p.Frame, p.titleCount)
	}
	p.Skip()
	p.Advance(.25)
	if !p.Done || p.titleCount != 0 {
		t.Fatal("skipped title leaked an action")
	}
}
