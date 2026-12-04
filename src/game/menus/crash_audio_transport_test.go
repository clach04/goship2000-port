package menus

import (
	"os"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/sounds"
)

// EndSortie freezes the isolated engine before the viewer returns to its
// library. That mechanical pause must not freeze the terminal soundtrack.
func TestReplayCrashAudioAfterFinalLogicalOperation(t *testing.T) {
	pack := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if pack == "" {
		t.Skip("set GOSHIP_AMIGA_REFERENCE_PACK to the privately prepared Amiga pack")
	}
	c := objectiveController(t, 1, 5, true)
	v := c.Rendering
	r := v.Flight
	r.Combat.DrainEvents()
	v.takeSceneAudio()
	r.RequireTerminalAck = true
	r.State.Terminal = &flight.Terminal{Kind: "hard-landing", Status: 4, Countdown: 2}
	prefs := sounds.DefaultAudioPreferences()
	prefs.Editions.Effects, prefs.Editions.Speech = configuration.EditionAmiga, configuration.EditionAmiga
	player, err := sounds.NewAudioPlayer(&assets.AudioAssets{AmigaAudioPath: pack}, prefs)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Stop()
	parent := &FrontEnd{Screen: ScreenReplay, Viewer: &ReplayViewer{Playback: &FilmPlayback{Engine: c}, Actor: 0, cameraKnown: true}}
	// Put the observational VCR camera far outside audible range. The
	// terminal cockpit image still belongs to the recorded aircraft.
	parent.Viewer.camera.H0 = r.State.Pose.H0 + 1<<20
	runVisit := func() {
		commands, err := r.TerminalPresentation.advance(r.State, terminalPresentationInputs{View: 3, AudioEnabled: true})
		if err != nil {
			t.Fatal(err)
		}
		r.sceneAudio = append(r.sceneAudio, commands...)
		syncFrontEndAudio(player, parent)
	}
	runVisit()
	runVisit()
	v.Paused, r.Paused = true, true
	syncFrontEndAudio(player, parent)
	syncFrontEndAudio(player, parent)
	const rate = assets.AudioSampleRate
	parent.Viewer.Stopped = true
	syncFrontEndAudio(player, parent)
	frozen := make([]float32, 2*rate)
	player.RenderStereo(frozen, rate)
	for _, sample := range frozen {
		if sample != 0 {
			t.Fatal("explicit viewer pause continued its soundtrack")
		}
	}
	parent.Viewer.Stopped = false
	syncFrontEndAudio(player, parent)
	pcm := make([]float32, 2*(3500-60)*rate/1000)
	player.RenderStereo(pcm, len(pcm)/2)
	s := player.Status()
	if s.SpeechStarts != 1 || s.AmigaEffects == nil || s.AmigaEffects.Started != 7 || s.AmigaEffects.Completed != 7 || s.AmigaEffects.Active != 0 || s.AmigaEffects.Dropped != 0 || s.AmigaEffects.Replaced != 0 || s.MusicOwner != "silent" {
		t.Fatalf("completed film lost soundtrack ownership: %+v, effects %+v", s, s.AmigaEffects)
	}
	for i, start := range []int{650, 851, 1033, 1212, 1391, 1575, 1750} {
		from, to := 2*rate*start/1000, 2*rate*(start+50)/1000
		audible := false
		for _, sample := range pcm[from:to] {
			if sample != 0 {
				audible = true
				break
			}
		}
		if !audible {
			t.Fatalf("silence in attack window %d at %d ms", i, start)
		}
	}
	parent.Screen = ScreenOffice
	syncFrontEndAudio(player, parent)
	if player.Status().MusicOwner != "office" {
		t.Fatal("viewer exit did not release soundtrack")
	}
}
