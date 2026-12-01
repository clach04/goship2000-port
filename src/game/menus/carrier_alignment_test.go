package menus

import (
	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/replay"
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Both branches start with the same verified film and ordinary isolated Resume.
// The experimental branch changes only the route policy, never the pose or plan.
func TestBlockedFinalApproachKeepsAssignedBerths(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_W54_FILMS")
	if dir == "" {
		t.Skip("requires the carrier approach film")
	}
	a, err := assets.LoadFrontEndAssets(os.Getenv("GS2000_TEST_MISSIONS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range []bool{false, true} {
		f, err := replay.OpenFile(filepath.Join(dir, "W54 carrier clipping.g2r"))
		if err != nil {
			t.Fatal(err)
		}
		q, err := NewFilmPlayback(a, f, configuration.Defaults())
		if err != nil {
			t.Fatal(err)
		}
		for q.Preview().Flight.Steps < 9962 {
			if err = q.Step(); err != nil {
				t.Fatal(err)
			}
		}
		if err = q.Resume(); err != nil {
			t.Fatal(err)
		}
		p := q.Preview()
		if current {
			var berths [5]combat.NavigationPoint
			for i, b := range p.carrierBerths {
				berths[i] = combat.NavigationPoint{H0: b.H0, H1: b.H1}
			}
			p.Flight.Combat.EnableCoordinatedRoutes(berths)
			p.Flight.Combat.EnableCarrierMastClearance()
		}
		closest := math.Inf(1)
		minGap := 9999
		landed := [5]int{}
		var last int
		for int(p.Flight.Steps) < 10180 {
			if err = q.Engine.AdvanceRendering(.02); err != nil {
				t.Fatal(err)
			}
			k := int(p.Flight.Steps)
			if last == k {
				continue
			}
			last = k
			crew := p.Initialized.Entities
			var low, high [5]int
			for _, i := range []int{3, 4} {
				v := crew[i]
				if v.Kind == 0x20 && v.Pose.Height == 362 && landed[i] == 0 {
					landed[i] = k
				}
				g := p.Renderer.Assets.Geometries[p.Renderer.Assets.Models[v.ModelID]]
				m := render3d.Rotation(v.Pose.Angles, p.Renderer.Assets.Sine, false)
				low[i], high[i] = 9999, -9999
				for _, pt := range g.Vertices {
					h := int(v.Pose.Height) + (int(m[1][0])*int(pt[0])+int(m[1][1])*int(pt[1])+int(m[1][2])*int(pt[2]))/16384
					low[i] = min(low[i], h)
					high[i] = max(high[i], h)
				}
			}
			d := math.Hypot(float64(int32(crew[3].Pose.H0-crew[4].Pose.H0)), float64(int32(crew[3].Pose.H1-crew[4].Pose.H1)))
			closest = min(d, closest)
			if d < 390 && landed[4] == 0 {
				minGap = min(minGap, max(low[3]-high[4], low[4]-high[3]))
			}
			if k == 9963 || k == 10086 {
				t.Logf("current=%t tick=%d positions=%v %v navigation=%+v", current, k, crew[3].Pose, crew[4].Pose, p.Flight.Combat.FilmState().Navigation[3])
			}
		}
		t.Logf("current=%t parked ticks=%v minimum horizontal distance=%.2f close-pass vertical clearance=%d", current, landed, closest, minGap)
		for _, i := range []int{3, 4} {
			if i == 3 && !current {
				if landed[3] != 0 {
					t.Fatal("historical hold lost")
				}
				continue
			}
			v := p.Initialized.Entities[i]
			b := p.carrierBerths[i]
			if landed[i] == 0 || math.Hypot(float64(int32(v.Pose.H0-b.H0)), float64(int32(v.Pose.H1-b.H1))) > 16 {
				t.Fatalf("slot %d landed %d pose %v berth %v", i, landed[i], v.Pose, b)
			}
		}
		if current && minGap <= 0 {
			t.Fatal("overlapping approach", minGap)
		}
	}
}

func TestCoordinatedRouteFilmProfiles(t *testing.T) {
	for _, c := range []struct {
		profile           string
		authored, current bool
	}{{replay.CoordinatedRoutesCompatibility, false, true}, {replay.CoordinatedRoutesAuthoredCompatibility, true, true}, {replay.RouteAcquisitionCompatibility, false, false}, {replay.RouteAcquisitionAuthoredCompatibility, true, false}} {
		f := replay.Film{}
		f.Header.Simulation = c.profile
		engine := FrontEnd{simulationProfile: c.profile}
		if f.Authored() != c.authored || engine.coordinatedRoutesProfile() != c.current || !engine.routeAcquisitionProfile() || !f.EnginePowerMechanics() {
			t.Fatal(c)
		}
	}
}

func TestRecordedHelicopterGroupFirstDispatch(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_W54_FILMS")
	if dir == "" {
		t.Skip("requires ANTC1 moving helicopter group film")
	}
	a, err := assets.LoadFrontEndAssets(os.Getenv("GS2000_TEST_MISSIONS"))
	if err != nil {
		t.Fatal(err)
	}
	for _, current := range []bool{false, true} {
		f, err := replay.OpenFile(filepath.Join(dir, "W54 H Group no mov.g2r"))
		if err != nil {
			t.Fatal(err)
		}
		q, err := NewFilmPlayback(a, f, configuration.Defaults())
		if err != nil {
			t.Fatal(err)
		}
		if err = q.Resume(); err != nil {
			t.Fatal(err)
		}
		p := q.Preview()
		if current {
			p.Flight.Combat.EnableCoordinatedRoutes([5]combat.NavigationPoint{})
		}
		start := p.Initialized.Entities[28].Pose
		for p.Flight.Steps < 8 {
			if err = q.Engine.AdvanceRendering(.02); err != nil {
				t.Fatal(err)
			}
		}
		leader := p.Initialized.Entities[28]
		t.Logf("current=%t tick=%d leader %v -> %v phase=%d", current, p.Flight.Steps, start, leader.Pose, leader.Participation)
		if !current {
			if leader.Participation != 4 {
				t.Fatal("historical early retirement missing")
			}
			continue
		}
		if leader.Participation != 1 || int32(start.H0-leader.Pose.H0) < 100 {
			t.Fatal("initialized group failed to progress")
		}
		for _, m := range p.Initialized.Entities[29:35] {
			if m.LeaderRow != 28 || m.Participation != 1 {
				t.Fatal("member detached", m.RuntimeRow, m.Participation, m.LeaderRow)
			}
		}
	}
}
