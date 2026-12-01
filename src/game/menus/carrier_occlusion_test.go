package menus

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/replay"
)

// Regroup and land from the recorded ANTC3 ending. Compare the parked Cobra
// to the same scene without its model. Both cameras use the same rotor phase.
func TestParkedCobraBehindCarrierTower(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_W54_FILMS")
	if dir == "" {
		t.Skip("requires ANTC3 carrier recording")
	}
	a, err := assets.LoadFrontEndAssets(os.Getenv("GS2000_TEST_MISSIONS"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := replay.OpenFile(filepath.Join(dir, "W54 carrier clipping.g2r"))
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewFilmPlayback(a, f, configuration.Defaults())
	if err != nil {
		t.Fatal(err)
	}
	p := q.Preview()
	for p.Flight.Steps < 11388 {
		if err = q.Step(); err != nil {
			t.Fatal(err)
		}
	}
	if err = q.Resume(); err != nil {
		t.Fatal(err)
	}
	send := func(a Actions) {
		t.Helper()
		if err := q.HandlePractice(a); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 400; i++ {
		if q.Engine.Screen == ScreenQuit {
			send(Actions{Cancel: true})
		}
		if i == 3 || i == 55 {
			key := "g"
			if i == 55 {
				key = "l"
			}
			send(Actions{})
			send(Actions{GPSOpen: true})
			send(Actions{})
			for slot := 1; slot < 5; slot++ {
				for n := 0; p.GPS.Selected != slot && n < 5; n++ {
					send(Actions{GPSKey: "n"})
				}
				if p.GPS.Selected != slot {
					t.Fatal("missing recipient", slot)
				}
				send(Actions{GPSKey: key})
			}
			send(Actions{ViewKey: 1})
			send(Actions{})
		}
		if err := q.AdvancePractice(.02); err != nil {
			t.Fatal(err)
		}
	}
	s := p.Scene
	var ship, air render3d.Instance
	for _, it := range s.Instances {
		if it.ModelID == 64 {
			ship = it
		}
		if it.ID == s.DeckCrew[1] {
			air = it
		}
	}
	if p.Flight.Steps != 11468 || air.ModelID != 123 || air.H0 != 143348 || air.H1 != 479628 {
		t.Fatal("unexpected landing", p.Flight.Steps, air)
	}
	s.Instances = []render3d.Instance{ship, air}
	s.Resolution = "640x480"
	s.View = render3d.FullView()
	for _, floating := range []bool{false, true} {
		s.FloatingGeometry = floating
		for _, phase := range []float64{0, .5} {
			vis, _ := p.presentationVisual(s, phase, true)
			for _, view := range []struct{ deg, dist float64 }{{12, 3200}, {12, 850}, {180, 3200}, {-24, 5500}} {
				dx, dz := view.dist*math.Cos(view.deg*math.Pi/180), view.dist*math.Sin(view.deg*math.Pi/180)
				s.Camera = render3d.Camera{Pose: render3d.Pose{H0: uint32(float64(ship.H0) + 330 + dx), H1: uint32(float64(ship.H1) - 280 + dz), Height: 550}, Angles: [3]uint16{uint16(int32(math.Atan2(-110, view.dist) * 65536 / (2 * math.Pi))), uint16(int32(math.Atan2(dx, -dz) * 65536 / (2 * math.Pi))), 0}}
				draw := func(scene render3d.Scene) []byte {
					t.Helper()
					dst := make([]byte, scene.TargetPixels())
					if _, err := p.Renderer.Draw(scene, &vis, dst); err != nil {
						t.Fatal(err)
					}
					return dst
				}
				with := draw(s)
				without := s
				without.Instances = without.Instances[:1]
				wall := draw(without)
				if view.dist == 850 {
					if !bytes.Equal(with, wall) {
						t.Fatal("visible through near wall", floating, phase)
					}
					continue
				}
				if bytes.Equal(with, wall) {
					t.Fatal("entire aircraft disappeared", view, floating, phase)
				}
				if view.deg == -24 && floating && phase == 0 && with[172*640+332] != wall[172*640+332] {
					t.Fatal("edge-on fuselage escaped its depth range behind tower")
				}
				if view.deg == 12 {
					pixel := 172*640 + 357
					if floating {
						pixel = 169*640 + 364
					}
					if with[pixel] != wall[pixel] {
						t.Fatalf("floating=%v phase=%g at %d,%d: aircraft ink %d over nearer wall %d", floating, phase, pixel%640, pixel/640, with[pixel], wall[pixel])
					}
				}
			}
		}
	}
}
