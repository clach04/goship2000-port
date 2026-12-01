package combat

import (
	"math"

	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
)

func displayOrigin(in render3d.Instance, ship state.InitializedPose, fraction render3d.PoseFraction) [3]float64 {
	return [3]float64{float64(int32(in.H0-ship.H0)) + fraction.Position[0], float64(int(int16(in.Height))-int(int16(ship.Height))) + fraction.Position[1], float64(int32(in.H1-ship.H1)) + fraction.Position[2]}
}

// ClearDisplayedWall operates after the rotor animation selected its private
// vertex stream. Move only an interior pose whose endpoints clear the same
// face. Keep corner turns under the existing corner controller.
func (s *State) ClearDisplayedWall(renderer *render3d.Renderer, visual *render3d.VisualState, from, to render3d.Instance, in *render3d.Instance, frac *render3d.PoseFraction, floating bool) {
	c := s.carrierIsland
	if c == nil || in.ModelID < 0 || in.ModelID >= len(s.assets.Models) || s.assets.Geometries[s.assets.Models[in.ModelID]] == nil {
		return
	}
	for _, row := range c.rows {
		ship := &s.init.Entities[row]
		if !ship.Visible || ship.ModelID != 64 {
			continue
		}
		at := displayOrigin(*in, ship.Pose, *frac)
		box := c.lowerWall()
		if !box.blocks(at, at, carrierBox{}, float64(c.padding)+2) {
			continue
		}
		lo, hi := renderer.DisplayBounds(visual, *in, *frac, floating)
		if at[1]+lo[1] >= box.high[1] || at[1]+hi[1] <= box.low[1] {
			continue
		}
		for _, axis := range [...]int{0, 2} {
			other := 2 - axis
			if at[other] < box.low[other] || at[other] > box.high[other] {
				continue
			}
			side := 0
			delta := 0.0
			switch {
			case at[axis] < box.low[axis]:
				side = -1
				delta = box.low[axis] - (at[axis] + hi[axis])
			case at[axis] > box.high[axis]:
				side = 1
				delta = box.high[axis] - (at[axis] + lo[axis])
			}
			if float64(side)*delta <= 0 {
				continue
			}
			clearEndpoint := func(endpoint render3d.Instance) bool {
				origin := displayOrigin(endpoint, ship.Pose, render3d.PoseFraction{})
				l, h := renderer.DisplayBounds(visual, endpoint, render3d.PoseFraction{}, floating)
				return origin[1]+l[1] >= box.high[1] || origin[1]+h[1] <= box.low[1] ||
					(side < 0 && origin[axis]+h[axis] <= box.low[axis]) ||
					(side > 0 && origin[axis]+l[axis] >= box.high[axis])
			}
			if !clearEndpoint(from) || !clearEndpoint(to) {
				continue
			}
			pos := &in.H0
			if axis == 2 {
				pos = &in.H1
			}
			if floating {
				v := float64(*pos) + frac.Position[axis] + delta
				*pos = uint32(math.Round(v))
				frac.Position[axis] = v - float64(*pos)
			} else {
				*pos += uint32(side * int(math.Ceil(math.Abs(delta))))
			}
			break
		}
	}
}
