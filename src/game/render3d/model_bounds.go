package render3d

import "gunship2000-assets/game/world"

// ModelAxes returns the instance-to-world axes used for this display pose.
// Flight contact uses the fixed model transform and no fractional angles.
func ModelAxes(angles [3]uint16, sine []int16, fraction [3]float64, floating bool) (axes [3][3]float64) {
	if floating {
		return floatRotation(angles, fraction, false)
	}
	fixed := Rotation(angles, sine, false)
	for i, row := range fixed {
		for j, v := range row {
			axes[i][j] = float64(v) / 16384
		}
	}
	return
}

// ModelBounds projects vertices in original world units, relative to their origin.
func ModelBounds(vertices []world.Vertex, axes [3][3]float64) (low, high [3]float64) {
	for n, v := range vertices {
		for axis, row := range axes {
			d := row[0]*float64(v[0]) + row[1]*float64(v[1]) + row[2]*float64(v[2])
			if n == 0 || d < low[axis] {
				low[axis] = d
			}
			if n == 0 || d > high[axis] {
				high[axis] = d
			}
		}
	}
	return
}

// DisplayBounds includes the instance's actual animated blades, using the
// same vertex stream and transform as the upcoming draw.
func (r *Renderer) DisplayBounds(visual *VisualState, in Instance, fraction PoseFraction, floating bool) (low, high [3]float64) {
	g := r.Assets.Geometries[r.Assets.Models[in.ModelID]]
	f := frame{state: visual}
	return ModelBounds(f.vertexStream(g, in.ID), ModelAxes(in.Angles, r.Assets.Sine, fraction.Angles, floating))
}
