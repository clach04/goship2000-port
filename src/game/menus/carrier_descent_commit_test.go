package menus

import (
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/replay"
	"os"
	"path/filepath"
	"testing"
)

// Use the same ANTC3 flight and real berth in both branches. Place the returning
// Cobra at the edge of its normal arrival radius, adjacent to the aft approach.
func TestCarrierDescentRequiresAcceptedFinalLeg(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_W54_FILMS")
	if dir == "" {
		t.Skip("requires the ANTC3 carrier film")
	}
	a, err := assets.LoadFrontEndAssets(os.Getenv("GS2000_TEST_MISSIONS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		masts bool
	}{{"coordinated", false}, {"mast clearance", true}} {
		t.Run(test.name, func(t *testing.T) {
			f, err := replay.OpenFile(filepath.Join(dir, "W54 carrier clipping.g2r"))
			if err != nil {
				t.Fatal(err)
			}
			q, err := NewFilmPlayback(a, f, configuration.Defaults())
			if err != nil {
				t.Fatal(err)
			}
			for q.Preview().Flight.Steps < 11100 {
				if err := q.Step(); err != nil {
					t.Fatal(err)
				}
			}
			if err = q.Resume(); err != nil {
				t.Fatal(err)
			}
			p := q.Preview()
			var berths [5]combat.NavigationPoint
			for i, b := range p.carrierBerths {
				berths[i] = combat.NavigationPoint{H0: b.H0, H1: b.H1}
			}
			p.Flight.Combat.EnableCoordinatedRoutes(berths)
			if test.masts {
				p.Flight.Combat.EnableCarrierMastClearance()
				p.Flight.Combat.EnableCarrierArrival()
			}
			send := func(a Actions) {
				t.Helper()
				if err := q.HandlePractice(a); err != nil {
					t.Fatal(err)
				}
			}
			send(Actions{})
			send(Actions{GPSOpen: true})
			send(Actions{})
			for n := 0; p.GPS.Selected != 1 && n < 5; n++ {
				send(Actions{GPSKey: "n"})
			}
			if p.GPS.Selected != 1 {
				t.Fatal("Cobra unavailable")
			}
			send(Actions{GPSKey: "b"})
			if test.masts {
				send(Actions{GPSKey: "n"})
				if p.GPS.Selected != 2 {
					t.Fatal("second follower unavailable")
				}
				send(Actions{GPSKey: "b"})
				q := p.Flight.Navigation[2].Point(1)
				if q.H0 != berths[2].H0 || q.H1 != berths[2].H1 {
					t.Fatal("second return did not target its own berth", q, berths[2])
				}
			}
			send(Actions{ViewKey: 1})
			send(Actions{})
			aircraft := &p.Initialized.Entities[1]
			berth := berths[1]
			if aircraft.ModelID != 123 || aircraft.Kind != 0x22 || p.Flight.Navigation[1].Point(1).H0 != berth.H0 || p.Flight.Navigation[1].Point(1).H1 != berth.H1 {
				t.Fatal("return did not target the Cobra's assigned berth")
			}
			for n := 0; aircraft.Participation != 1 && n < 10; n++ {
				if err := q.AdvancePractice(.1); err != nil {
					t.Fatal(err)
				}
			}
			if aircraft.Participation != 1 || aircraft.Kind != 0x22 {
				t.Fatalf("return approach not active: %+v", aircraft.Pose)
			}
			aircraft.Pose.H0, aircraft.Pose.H1 = berth.H0+64, berth.H1+64
			aircraft.Pose.Height, aircraft.Pose.Angles = 815, [3]uint16{0, 16384, 0}
			p.Flight.CombatEvents = nil // bounded diagnostic stream
			entered, landed := false, false
			arrivals := 0
			for n := 0; n < 700; n++ {
				if q.Engine.Screen == ScreenQuit {
					send(Actions{Cancel: true})
					send(Actions{})
				}
				if err := q.AdvancePractice(.1); err != nil {
					t.Fatal(err)
				}
				if n == 0 && test.masts && (aircraft.Kind != 0x22 || aircraft.ControlRaw[0] == 0) {
					t.Fatal("redirect consumed return", aircraft.Pose, aircraft.Kind)
				}
				if !entered && aircraft.Kind == 0x26 {
					if aircraft.Pose.H0 != berth.H0 || aircraft.Pose.H1 != berth.H1 {
						t.Fatalf("step %d entered descent at %v, berth %v", p.Flight.Steps, aircraft.Pose, berth)
					}
					t.Logf("step %d began descent at %v", p.Flight.Steps, aircraft.Pose)
					entered = true
					if !test.masts {
						return
					} // historical control ends at the original final snap
				}
				for _, ev := range p.Flight.CombatEvents {
					if ev.Actor == 1 && ev.Source == "EB1B:route complete" {
						arrivals++
					}
				}
				p.Flight.CombatEvents = nil
				if entered && aircraft.Kind == 0x20 && aircraft.Participation == 0 && !landed {
					if aircraft.Pose.H0 != berth.H0 || aircraft.Pose.H1 != berth.H1 || aircraft.Pose.Height != 360 {
						t.Fatal("touchdown outside berth", aircraft.Pose)
					}
					t.Logf("step %d touchdown %v", p.Flight.Steps, aircraft.Pose)
					landed = true
				}
				other := p.Initialized.Entities[2]
				if landed && other.Kind == 0x20 && other.Pose.Height <= 362 && other.Pose.H0 == berths[2].H0 && other.Pose.H1 == berths[2].H1 {
					t.Logf("step %d paired return complete, second berth %v, Cobra arrivals %d", p.Flight.Steps, other.Pose, arrivals)
					if arrivals != 1 {
						t.Fatalf("route completion count %d", arrivals)
					}
					return
				}
			}
			t.Fatalf("return incomplete: tick %d slot1 %v kind %x, slot2 %v kind %x, events %d", p.Flight.Steps, aircraft.Pose, aircraft.Kind, p.Initialized.Entities[2].Pose, p.Initialized.Entities[2].Kind, arrivals)
		})
	}
}
