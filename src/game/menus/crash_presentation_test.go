package menus

import (
	"bytes"
	"gunship2000-assets/game/flight"
	"image"
	"testing"
	"time"
)

func TestCrashPicturesHaveOriginalDwellBoundaries(t *testing.T) {
	// Proportionally scaled DOS palette boundaries from the first faded image.
	ends := []time.Duration{388892, 787501, 1195833, 1633335, 2109725, 2663889, 3500000}
	q := crashPresentation{kind: "rough-contact"}
	for i, end := range ends {
		q.elapsed = end*time.Microsecond - time.Nanosecond
		if q.stage() != i || q.finished() {
			t.Fatalf("before boundary %d: stage %d, finished %v", i, q.stage(), q.finished())
		}
		q.elapsed++
		if i < 6 && q.stage() != i+1 || q.finished() != (i == 6) {
			t.Fatalf("at boundary %d: stage %d, finished %v", i, q.stage(), q.finished())
		}
	}
}

func TestCrashHardFadePreservesReachedImage(t *testing.T) {
	q := crashPresentation{kind: "hard-landing", amiga: true}
	wreck := image.NewRGBA(image.Rect(0, 0, 1, 1))
	copy(wreck.Pix, []byte{200, 120, 40, 255})
	q.capture(0, wreck)
	wreck.Pix[0] = 0
	q.capture(0, wreck)
	for _, tc := range []struct {
		at  time.Duration
		red byte
	}{{2850 * time.Millisecond, 200}, {3175 * time.Millisecond, 100}, {3500 * time.Millisecond, 0}} {
		q.elapsed = tc.at
		dst := q.draw(wreck)
		if dst != wreck || dst.Pix[0] != tc.red || dst.Pix[3] != 255 || q.frames[0].Pix[0] != 200 {
			t.Fatalf("at %v pixels=%v", tc.at, dst.Pix)
		}
		if again := q.draw(wreck); again.Pix[0] != tc.red {
			t.Fatal("redraw changed the picture")
		}
	}
}

func TestCrashAutomaticHandoffAfterLogicalResult(t *testing.T) {
	for _, tc := range []struct {
		kind     string
		amiga    bool
		visits   int
		duration time.Duration
	}{
		{"rough-contact", false, 8, 3500 * time.Millisecond},
		{"rough-contact", true, 8, 3500 * time.Millisecond},
		{"hard-landing", false, 2, 741940 * time.Microsecond},
		{"hard-landing", true, 2, 3500 * time.Millisecond},
	} {
		t.Run(tc.kind+map[bool]string{true: "-amiga", false: "-pc"}[tc.amiga], func(t *testing.T) {
			c := developmentScenarioController(t, "n6-unsafe-contact")
			r := c.Rendering.Flight
			if tc.kind == "hard-landing" {
				r.State.Pose.Angles[2] = 0
				r.State.Vertical = -16
				r.SystemFlags |= 5
			}
			r.RequireTerminalAck = true
			if err := c.Handle(Actions{Cancel: true}); err != nil {
				t.Fatal(err)
			}
			if err := c.Handle(Actions{}); err != nil {
				t.Fatal(err)
			}
			var q *crashPresentation
			var frame *image.RGBA
			var visible, prev time.Duration
			var err error
			staged := false
			dts := [...]time.Duration{17 * time.Millisecond, 100 * time.Millisecond, 33 * time.Millisecond, 42 * time.Millisecond}
			for i := 0; i < 200 && c.Screen != ScreenDebrief; i++ {
				dt := dts[i%len(dts)]
				if q != nil {
					prev = visible
					visible += dt
					// Fresh, repeated and held control input never replaces automatic
					// progression with debrief acknowledgement or Alt+E.
					if err = c.Handle(Actions{AnyKey: true, Selector1: true, Selector1Down: true, Skip: true, EndMission: true}); err != nil {
						t.Fatal(err)
					}
				}
				if err = c.advanceCrashClock(dt.Seconds()); err != nil {
					t.Fatal(err)
				}
				if c.Screen == ScreenDebrief {
					break
				}
				if err = c.AdvanceRendering(dt.Seconds()); err != nil {
					t.Fatal(err)
				}
				c.beginCrashPresentation(tc.amiga)
				if c.crash != nil {
					if q == nil {
						q = c.crash
					} else if c.crash != q {
						t.Fatal("crash owner restarted")
					}
					frame, err = c.renderRGBA(false, frame)
					if err != nil {
						t.Fatal(err)
					}
				}
				c.MarkScenePresented()
				if c.Screen == ScreenCrash && !staged {
					pending, err := c.Store.PendingSortie()
					if err != nil || pending == nil || pending.Proposal == nil {
						t.Fatalf("no staged result: %v", err)
					}
					if c.Debrief != nil || c.Rendering == nil || !r.TerminalPresentation.Completed || c.crash.finished() {
						t.Fatal("invalid staging boundary")
					}
					staged = true
				}
			}
			if !staged || c.Screen != ScreenDebrief || c.Debrief == nil || c.Rendering != nil || c.crash != nil || int(r.TerminalPresentation.Frames) != tc.visits {
				t.Fatalf("handoff: staged=%v screen=%v, visits=%d", staged, c.Screen, r.TerminalPresentation.Frames)
			}
			if prev >= tc.duration || visible < tc.duration || q.elapsed != tc.duration {
				t.Fatalf("deadline %v, window (%v,%v], clock %v", tc.duration, prev, visible, q.elapsed)
			}
			for i, f := range q.frames {
				if (f != nil) != (i < tc.visits-1) {
					t.Fatalf("missing/unexpected picture %d", i)
				}
				if i > 0 && f != nil && bytes.Equal(q.frames[i-1].Pix, f.Pix) {
					t.Fatalf("duplicate reached picture %d", i)
				}
			}
		})
	}
}

func TestCrashClockHonoursPauseAndKeepsEntryVariant(t *testing.T) {
	r := &FlightRuntime{RequireTerminalAck: true, State: &flight.State{Terminal: &flight.Terminal{Kind: "hard-landing"}}}
	r.TerminalPresentation = terminalPresentation{Active: true, Frames: 1}
	child := &FrontEnd{Screen: ScreenScene, Rendering: &RenderingPreview{Flight: r}}
	child.beginCrashPresentation(true)
	q := child.crash
	if q == nil {
		t.Fatal("missing crash")
	}
	q.capture(0, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	advance := func(c *FrontEnd, seconds float64, want time.Duration) {
		t.Helper()
		if err := c.advanceCrashClock(seconds); err != nil || q.elapsed != want {
			t.Fatalf("elapsed=%v, want %v, err=%v", q.elapsed, want, err)
		}
	}
	child.beginCrashPresentation(false) // Later device/resource decisions cannot shorten an active wreck.
	if child.crash != q || q.duration() != 3500*time.Millisecond {
		t.Fatal("entry choice was replaced")
	}
	r.Paused = true
	advance(child, 3, 0)
	r.Paused = false
	advance(child, .25, 250*time.Millisecond)
	child.Screen = ScreenQuit
	advance(child, 30, 250*time.Millisecond)
	child.Screen = ScreenScene
	view := &FrontEnd{Screen: ScreenReplay, Viewer: &ReplayViewer{Playback: &FilmPlayback{Engine: child}, Stopped: true}}
	advance(view, 30, 250*time.Millisecond)
	view.Viewer.Stopped = false
	// Finishing the logical engine marks it paused. Cosmetic time still runs.
	r.TerminalPresentation.Completed = true
	r.Paused = true
	advance(view, .5, 750*time.Millisecond)
	// The host modal clock discards the preceding blocked interval on return.
	var clock flightWindowClock
	_, elapsed := clock.frame(20, true)
	advance(view, elapsed, 750*time.Millisecond)
	_, elapsed = clock.frame(4, false)
	advance(view, elapsed, 750*time.Millisecond)
	_, elapsed = clock.frame(.125, false)
	advance(view, elapsed, 875*time.Millisecond)
}

func TestShortCrashPictureCadence(t *testing.T) {
	for _, hz := range []int{10, 24, 30, 60, 0} {
		c := &FrontEnd{Screen: ScreenScene, crash: &crashPresentation{kind: "rough-contact"}}
		q := c.crash
		q.capture(0, image.NewRGBA(image.Rect(0, 0, 1, 1)))
		intervals := []time.Duration{17 * time.Millisecond, 100 * time.Millisecond, 33 * time.Millisecond, 42 * time.Millisecond}
		if hz != 0 {
			intervals = []time.Duration{time.Second / time.Duration(hz)}
		}
		var wall, previous time.Duration
		stage, pictures := 0, 1
		for i := 0; !q.finished() && i < 250; i++ {
			previous = wall
			dt := intervals[i%len(intervals)]
			wall += dt
			if err := c.advanceCrashClock(dt.Seconds()); err != nil {
				t.Fatal(err)
			}
			if reached := q.stage(); reached != stage {
				if reached != stage+1 {
					t.Fatalf("%d Hz: picture %d followed %d", hz, reached, stage)
				}
				stage = reached
				pictures++
			}
		}
		if pictures != 7 || previous >= 3500*time.Millisecond || wall < 3500*time.Millisecond || !q.finished() {
			t.Fatalf("%d Hz: %d pictures, visible deadline in (%v, %v]", hz, pictures, previous, wall)
		}
	}
}
