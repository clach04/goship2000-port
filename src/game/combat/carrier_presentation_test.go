package combat

import (
	"gunship2000-assets/game/render3d"
	state "gunship2000-assets/game/state"
	"gunship2000-assets/game/world"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCarrierTurnKeepsBladeOutsideIsland(t *testing.T) {
	dir := os.Getenv("GS2000_TEST_MISSIONS")
	if dir == "" {
		t.Skip("requires prepared carrier geometry")
	}
	b, err := world.Load(filepath.Join(dir, "world"))
	if err != nil {
		t.Fatal(err)
	}
	ship := state.InitializedEntity{ModelID: 64, Visible: true, Pose: state.InitializedPose{H0: 143360, H1: 479232, Height: 65535}}
	s := &State{assets: b, init: &state.InitializedMission{Switches: 0x1000, Entities: []state.InitializedEntity{ship, {ModelID: 123, FlightSlot: 2}}}}
	s.init.Entities[1].Object.Raw[1] = 1
	s.EnableCarrierClearance()
	for _, tc := range []struct {
		x, z       int
		intersects bool
	}{{623, 420, true}, {677, 355, false}, {505, 564, false}, {1000, 1000, false}} {
		in := render3d.Instance{ModelID: 123, Pose: render3d.Pose{H0: ship.Pose.H0 + uint32(tc.x), H1: ship.Pose.H1 + uint32(tc.z), Height: 600}}
		before := in.Pose
		var frac render3d.PoseFraction
		s.ClearDisplayedRotor(2, &in, &frac)
		if (in.Pose != before) != tc.intersects {
			t.Fatal(tc, in.Pose, before)
		}
		if d := math.Hypot(float64(in.H0-ship.Pose.H0)-465+frac.Position[0], float64(in.H1-ship.Pose.H1)-300+frac.Position[2]); d < float64(s.carrierIsland.rotors[2].radius) {
			t.Fatal("rotor still intersects", tc, d)
		}
	}
}
