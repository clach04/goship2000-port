package menus

import (
	"testing"
	"time"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/replay"
	"gunship2000-assets/game/sounds"
)

func TestCrashPCCommandsFollowVisibleStagesAndFinalHandoff(t *testing.T) {
	for _, rough := range []bool{false, true} {
		kind, event := "hard-landing", uint16(0x11)
		due := []time.Duration{0}
		if rough {
			kind, event = "rough-contact", 0x28
			due = []time.Duration{0, 388892, 787501, 1195833, 1633335, 2109725, 2663889}
		}
		prefs := sounds.DefaultAudioPreferences()
		prefs.Editions.Effects = configuration.EditionAmiga // Missing pack resolves to PC.
		p, err := sounds.NewAudioPlayer(&assets.AudioAssets{
			GS2Commands: map[uint16]assets.AudioGS2Command{event: {TrackKey: "impact"}},
			Clips:       map[string]*assets.AudioClip{"impact": {Samples: []int16{9000, 9000}, SampleRate: assets.AudioSampleRate}},
		}, prefs)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Stop)
		c := &FrontEnd{Screen: ScreenCrash, crash: &crashPresentation{kind: kind}}
		for i := 0; i <= len(due); i++ {
			phase := landingContinue
			if i == 0 {
				phase = landingStart
			}
			c.endingSceneAudio = append(c.endingSceneAudio, sceneAudioCommand{event: 0x0b}, sceneAudioCommand{event: event, landing: phase})
		}
		for i, us := range due {
			c.crash.elapsed = us * time.Microsecond
			syncFrontEndAudio(p, c)
			syncFrontEndAudio(p, c)
			st := p.Status()
			if st.CombatCommands != uint64(i+1) || st.LastCombatEvent != event {
				t.Fatalf("%s stage %d at %v: %+v", kind, i, c.crash.elapsed, st)
			}
		}
		c.finishCrashAudio()
		c.crash = nil
		c.Screen = ScreenDebrief
		syncFrontEndAudio(p, c)
		syncFrontEndAudio(p, c)
		st := p.Status()
		if st.CombatCommands != uint64(len(due)+1) || st.LastCombatEvent != event || st.MusicOwner != "debrief" {
			t.Fatalf("%s final command or handoff differs: %+v", kind, st)
		}
	}
}

func TestCompletedFilmRetainsCrashUntilNaturalEndOrExplicitTransport(t *testing.T) {
	for _, transport := range []int{2, 3, 4} {
		c := objectiveController(t, 1, 5, true)
		c.crash = &crashPresentation{kind: "hard-landing"}
		c.Rendering.Flight.State.Terminal = &flight.Terminal{Kind: "hard-landing"}
		v := &ReplayViewer{Playback: &FilmPlayback{Engine: c, Done: true}}
		parent := &FrontEnd{Screen: ScreenReplay, Viewer: v, Library: &FilmLibrary{Store: replay.Store{Root: t.TempDir()}}}
		if err := parent.AdvanceReplay(.1); err != nil || parent.Screen != ScreenReplay || v.Playback.Cursor != 0 {
			t.Fatal("completed mechanical stream consumed more operations or abandoned visual", err)
		}
		if err := parent.activateReplayControl(1); err != nil || !v.Stopped || c.crash == nil {
			t.Fatal("pause lost visual", err)
		}
		if err := parent.activateReplayControl(transport); err != nil {
			t.Fatal(err)
		}
		if transport == 2 {
			if c.crash == nil || v.skipCrash {
				t.Fatal("ordinary replay play dismissed the crash")
			}
			c.crash.elapsed = c.crash.duration()
		} else if c.crash != nil || !v.skipCrash {
			t.Fatal("explicit accelerated transport retained ending")
		}
		if err := parent.AdvanceReplay(.1); err != nil || parent.Screen != ScreenFilms || parent.Viewer != nil || c.crash != nil {
			t.Fatal("viewer ending resources survived handoff", err, transport)
		}
	}
}
