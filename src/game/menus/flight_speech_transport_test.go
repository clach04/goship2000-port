package menus

import (
	"os"
	"slices"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/sounds"
)

func TestLiveCompressionRetainsSpeechCursor(t *testing.T) {
	pack := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if pack == "" {
		t.Skip("set GOSHIP_AMIGA_REFERENCE_PACK to the privately prepared Amiga pack")
	}
	capture := func(compress bool) []float32 {
		c := objectiveController(t, 1, 5, true)
		v := c.Rendering
		r := v.Flight
		r.SpeechEnabled = true
		r.Combat.DrainEvents()
		v.takeSceneAudio()
		prefs := sounds.DefaultAudioPreferences()
		prefs.Editions.Speech = configuration.EditionAmiga
		player, err := sounds.NewAudioPlayer(&assets.AudioAssets{AmigaAudioPath: pack}, prefs)
		if err != nil {
			t.Fatal(err)
		}
		defer player.Stop()
		syncFrontEndAudio(player, c)
		// Begin the utterance at x2, then change live rate while it is sounding.
		if compress {
			r.Compression.Increase()
		}
		r.Combat.Events = append(r.Combat.Events, combat.Event{Kind: "notification", Actor: 1, Notification: 4})
		v.collectCombatEvents()
		output := make([]float32, 3*4096)
		for i := range 3 {
			if compress && i == 1 {
				r.Compression.Increase()
			}
			if compress && i == 2 {
				r.Compression.Reset()
			}
			syncFrontEndAudio(player, c)
			player.RenderStereo(output[i*4096:(i+1)*4096], 2048)
			if st := player.Status(); st.SpeechStarts != 1 || st.SpeechPending != 0 {
				t.Fatalf("compressed=%v rate=%d starts=%d pending=%d", compress, r.Compression.Rate(), st.SpeechStarts, st.SpeechPending)
			}
		}
		return output
	}
	plain, compressed := capture(false), capture(true)
	if !slices.Equal(plain, compressed) {
		t.Fatal("changing live compression changed the spoken PCM")
	}
}

func TestReplaySkipBatchDiscardsSpeech(t *testing.T) {
	pack := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if pack == "" {
		t.Skip("set GOSHIP_AMIGA_REFERENCE_PACK to the privately prepared Amiga pack")
	}
	c := objectiveController(t, 1, 5, true)
	c.Rendering.Flight.SpeechEnabled = true
	prefs := sounds.DefaultAudioPreferences()
	prefs.Editions.Speech = configuration.EditionAmiga
	player, err := sounds.NewAudioPlayer(&assets.AudioAssets{AmigaAudioPath: pack}, prefs)
	if err != nil {
		t.Fatal(err)
	}
	defer player.Stop()
	viewer := &ReplayViewer{Playback: &FilmPlayback{Engine: c}, Actor: -1}
	parent := &FrontEnd{Screen: ScreenReplay, Viewer: viewer}
	offer := func() {
		c.Rendering.Flight.sceneAudio = append(c.Rendering.Flight.sceneAudio, sceneAudioCommand{speech: sounds.TakingDamage})
		syncFrontEndAudio(player, parent)
	}
	viewer.Fast = true
	offer()
	viewer.Fast = false
	viewer.Next = true
	offer()
	viewer.Next = false
	viewer.fastSpeechBatch = true
	offer()
	if player.Status().SpeechStarts != 0 || viewer.fastSpeechBatch {
		t.Fatal("replay skip or a completed fast batch played speech")
	}
	offer()
	if player.Status().SpeechStarts != 1 {
		t.Fatal("normal playback failed to resume speech")
	}
}
