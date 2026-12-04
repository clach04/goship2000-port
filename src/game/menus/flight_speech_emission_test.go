package menus

import (
	"os"
	"reflect"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/sounds"
)

func TestRadioNoticeAdmissionSurvivesSpeechSelection(t *testing.T) {
	for _, tc := range []struct {
		name       string
		edition    configuration.AudioEdition
		muted      bool
		wantStarts uint64
	}{
		{"PC", configuration.EditionPC, false, 0},
		{"Amiga", configuration.EditionAmiga, false, 1},
		{"muted", configuration.EditionAmiga, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pack := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
			if tc.edition == configuration.EditionAmiga && pack == "" {
				t.Skip("set GOSHIP_AMIGA_REFERENCE_PACK to the privately prepared Amiga pack")
			}
			c := objectiveController(t, 1, 5, true)
			v := c.Rendering
			f := v.Flight
			f.Combat.DrainEvents()
			v.takeSceneAudio()
			f.Notifications = combat.NotificationState{}
			f.SpeechEnabled = true
			prefs := sounds.DefaultAudioPreferences()
			prefs.Editions.Speech, prefs.SpeechMuted = tc.edition, tc.muted
			player, err := sounds.NewAudioPlayer(&assets.AudioAssets{AmigaAudioPath: pack}, prefs)
			if err != nil {
				t.Fatal(err)
			}
			defer player.Stop()
			syncFrontEndAudio(player, c)
			var want combat.NotificationState
			for actor := 1; actor <= 3; actor++ {
				f.Combat.Events = append(f.Combat.Events, combat.Event{Kind: "notification", Actor: actor, Notification: 4})
				want.Queue(4, int16(actor), 0)
			}
			v.collectCombatEvents()
			if len(f.sceneAudio) != 3 || f.Notifications.Rows != want.Rows {
				t.Fatalf("requests %d and notices %v, want three requests and %v", len(f.sceneAudio), f.Notifications.Rows, want.Rows)
			}
			for _, q := range f.sceneAudio {
				if q.speech != sounds.TakingDamage {
					t.Fatalf("wrong event %+v", q)
				}
			}
			syncFrontEndAudio(player, c)
			pcm := make([]float32, 4096)
			player.RenderStereo(pcm, len(pcm)/2)
			if s := player.Status(); s.SpeechStarts != tc.wantStarts || s.SpeechPending != 0 {
				t.Fatalf("starts %d pending %d", s.SpeechStarts, s.SpeechPending)
			}
			heard := false
			for _, sample := range pcm {
				heard = heard || sample != 0
			}
			if heard != (tc.wantStarts != 0) {
				t.Fatalf("speech audible %v", heard)
			}
			v.advanceCombatNotifications(false)
			for i := 0; i < 3; i++ {
				c.Frame(false)
				if v.Error != nil {
					t.Fatal(v.Error)
				}
				if len(f.sceneAudio) != 0 || f.Notifications.Rows != want.Rows {
					t.Fatal("draw emitted or mutated notices")
				}
			}
			f.Notifications.Recall()
			v.advanceCombatNotifications(false)
			for _, q := range v.takeSceneAudio() {
				if q.speech != "" {
					t.Fatal("recall emitted speech")
				}
			}
			t.Logf("three occurrences, history %v, speech starts %d", want.Rows, tc.wantStarts)
		})
	}
}

func TestCargoSpeechOnActualRelease(t *testing.T) {
	c := objectiveController(t, 1, 5, true)
	v := c.Rendering
	if err := c.openGPS(); err != nil {
		t.Fatal(err)
	}
	v.takeSceneAudio()
	ship := &v.Initialized.Stores.Ships[v.Initialized.PlayerRow]
	original := ship.Flags
	if original&0xf8 != 8 {
		t.Fatalf("generated cargo mission flags %02x", original)
	}
	before := v.Flight.Notifications
	if err := c.handleGPS(Actions{GPSKey: "c", Selector1: true}); err != nil {
		t.Fatal(err)
	}
	if ship.Flags != original {
		t.Fatal("cancelled release changed payload")
	}
	v.GPS.Low = false
	if err := c.handleGPS(Actions{GPSKey: "c"}); err != nil {
		t.Fatal(err)
	}
	if ship.Flags != original&7 {
		t.Fatalf("cargo remained %02x", ship.Flags)
	}
	if q := v.takeSceneAudio(); !reflect.DeepEqual(q, []sceneAudioCommand{{speech: sounds.CargoDropped}}) {
		t.Fatalf("successful release: %+v", q)
	}
	if err := c.handleGPS(Actions{GPSKey: "c"}); err != nil {
		t.Fatal(err)
	}
	if len(v.takeSceneAudio()) != 0 || v.Flight.Notifications != before {
		t.Fatal("empty release or new text")
	}
}
