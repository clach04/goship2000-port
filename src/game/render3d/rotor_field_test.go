package render3d

import "testing"

func TestRotorShadePreservesFieldRecipe(t *testing.T) {
	for _, c := range []struct {
		owner SurfaceOwner
		ink   byte
		want  SurfaceOwner
	}{{SurfaceFieldSide, 0x26, SurfaceFieldSide}, {SurfaceFieldTop, 0x8c, rotorTopOnce}, {rotorTopOnce, 0x8d, rotorTopTwice}, {SurfaceFieldSide, 0x20, SurfaceOpaque}, {SurfaceOpaque, 0x8c, SurfaceOpaque}} {
		if got := rotorFieldStyle(c.owner, c.ink); got != c.want {
			t.Fatal(c, got)
		}
	}
}
