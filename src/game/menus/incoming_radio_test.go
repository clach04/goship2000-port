package menus

import (
	"fmt"
	"os"
	"slices"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/sounds"
)

// Use the prepared incoming scenario's live guidance and one-shot warning gate.
// Rotating only the initial player heading puts the same inbound shot in each quadrant.
func TestIncomingRadioThroughFlightMixer(t *testing.T) {
	dir, bank := os.Getenv("GS2000_TEST_AUDIO_PREPARED"), os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if dir == "" || bank == "" {
		t.Skip("requires prepared PC audio and the private Amiga source pack")
	}
	a, err := assets.LoadAudioAssets(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Isolate the radio at the stereo output boundary while keeping the real digital voices.
	radio := &assets.AudioAssets{GS2Digital: a.GS2Digital, AmigaAudioPath: bank}
	for _, ed := range []configuration.AudioEdition{configuration.EditionPC, configuration.EditionAmiga} {
		for _, tc := range []struct {
			name  string
			yaw   uint16
			event uint16
		}{
			{"front", 0, 0x38}, {"left", 0xc000, 0x35}, {"right", 0x4000, 0x36}, {"rear", 0x8000, 0x37},
		} {
			for _, rate := range []int{1, 4} {
				t.Run(fmt.Sprintf("%s/%s/x%d", ed, tc.name, rate), func(t *testing.T) {
					c := developmentScenarioController(t, "n6-incoming")
					v := c.Rendering
					r := v.Flight
					if err := c.Handle(Actions{Cancel: true}); err != nil {
						t.Fatal(err)
					}
					r.State.Pose.Angles[1] = tc.yaw
					v.Initialized.Entities[v.Initialized.PlayerRow].Pose.Angles[1] = tc.yaw
					if rate > 1 {
						r.Compression.Request = int16(rate)
					}
					prefs := sounds.DefaultAudioPreferences()
					prefs.Editions.Speech = ed
					player, err := sounds.NewAudioPlayer(radio, prefs)
					if err != nil {
						t.Fatal(err)
					}
					defer player.Stop()
					player.SetDeviceClock(true)
					v.takeSceneAudio()
					found := false
					for visit := 0; visit < 60 && !found; visit++ {
						if err := c.AdvanceRendering(1.0 / 60); err != nil {
							t.Fatal(err)
						}
						for _, msg := range r.sceneAudio {
							if msg.event >= 0x35 && msg.event <= 0x38 {
								if msg.event != tc.event || found {
									t.Fatalf("unexpected incoming command %02x, want %02x", msg.event, tc.event)
								}
								found = true
							}
						}
						syncFrontEndAudio(player, c)
						if !found {
							buf := make([]float32, 2*829)
							player.RenderStereo(buf, 829)
						}
					}
					if !found || r.Compression.Rate() != rate {
						t.Fatalf("warning %v at rate %d", found, r.Compression.Rate())
					}
					reference, err := sounds.NewAudioPlayer(radio, prefs)
					if err != nil {
						t.Fatal(err)
					}
					defer reference.Stop()
					reference.SetDeviceClock(true)
					if err := reference.PlayGS2Event(tc.event, 0); err != nil {
						t.Fatal(err)
					}
					frames := 2 * assets.AudioSampleRate
					got, want := make([]float32, 2*frames), make([]float32, 2*frames)
					for at := 0; at < frames; at += 512 {
						n := min(512, frames-at)
						player.RenderStereo(got[2*at:], n)
						reference.RenderStereo(want[2*at:], n)
					}
					// A second, independently generated contact call can follow the warning
					// in the same update. Compare through its last audible sample.
					last := len(want)
					for last > 0 && want[last-1] == 0 {
						last--
					}
					if last == 0 || !slices.Equal(got[:last], want[:last]) {
						t.Fatalf("full %s warning differs at final stereo output", tc.name)
					}
				})
			}
		}
	}
}
