package combat

import (
	"math"

	"gunship2000-assets/game/render3d"
	"gunship2000-assets/game/state"
	"gunship2000-assets/game/world"
)

type carrierBox struct{ low, high [3]float64 }

// EnableCarrierMastClearance derives immutable ship-local volumes from model
// 64's upper wire primitives. Bound short pieces of each strut separately:
// the open space between masts and the space under a crossbar are flyable.
func (s *State) EnableCarrierMastClearance() {
	island := s.carrierIsland
	if island == nil {
		return
	}
	g := s.assets.Geometries[s.assets.Models[64]]
	seen := make(map[[2]int]bool)
	var visit func([]world.Group)
	visit = func(groups []world.Group) {
		for _, group := range groups {
			visit(group.Children)
			p := group.Primitive
			if p == nil || (p.Opcode != 0x82 && p.Opcode != 0x83) {
				continue
			}
			for i, a := range p.Indices {
				b := p.Indices[(i+1)%len(p.Indices)]
				key := [2]int{min(a, b), max(a, b)}
				if seen[key] || a < 0 || b < 0 || a >= len(g.Vertices) || b >= len(g.Vertices) {
					continue
				}
				seen[key] = true
				island.addMastEdge(g.Vertices[a], g.Vertices[b])
			}
		}
	}
	visit(g.DirectGroups)
	visit(g.PlaneGroups)
	if len(island.masts) > 0 {
		island.mastBounds = island.masts[0]
		for _, box := range island.masts[1:] {
			for i := range box.low {
				island.mastBounds.low[i] = min(island.mastBounds.low[i], box.low[i])
				island.mastBounds.high[i] = max(island.mastBounds.high[i], box.high[i])
			}
		}
	}
}

func (island *carrierIsland) addMastEdge(u, v world.Vertex) {
	if u[1] > v[1] {
		u, v = v, u
	}
	if int32(v[1]) <= island.roof {
		return
	}
	start := 0.0
	if int32(u[1]) < island.roof {
		start = float64(island.roof-int32(u[1])) / float64(int(v[1])-int(u[1]))
	}
	var delta [3]float64
	length := 0.0
	for axis := range delta {
		delta[axis] = float64(int(v[axis]) - int(u[axis]))
		length = max(length, math.Abs(delta[axis]))
	}
	count := max(1, int(math.Ceil((1-start)*length/48)))
	for j := 0; j < count; j++ {
		var volume carrierBox
		for axis, d := range delta {
			first := float64(u[axis]) + d*(start+(1-start)*float64(j)/float64(count))
			last := float64(u[axis]) + d*(start+(1-start)*float64(j+1)/float64(count))
			volume.low[axis], volume.high[axis] = min(first, last)-1, max(first, last)+1
		}
		island.masts = append(island.masts, volume)
	}
}

func shipLocal(p, ship state.InitializedPose) [3]float64 {
	return [3]float64{float64(int32(p.H0 - ship.H0)), float64(int(int16(p.Height)) - int(int16(ship.Height))), float64(int32(p.H1 - ship.H1))}
}

// Slab intersection with the obstacle expanded by the moving footprint.
func (b carrierBox) blocks(start, end [3]float64, footprint carrierBox, margin float64) bool {
	enter, leave := 0.0, 1.0
	for axis, a := range start {
		lo := b.low[axis] - footprint.high[axis] - margin
		hi := b.high[axis] - footprint.low[axis] + margin
		d := end[axis] - a
		if d == 0 {
			if a <= lo || a >= hi {
				return false
			}
			continue
		}
		t0, t1 := (lo-a)/d, (hi-a)/d
		enter, leave = max(enter, min(t0, t1)), min(leave, max(t0, t1))
		if enter >= leave {
			return false
		}
	}
	return true
}

func (b carrierBox) separating(start, end [3]float64, footprint carrierBox, margin float64) bool {
	nearest := math.Inf(1)
	var motion float64
	for i := range start {
		low := start[i] + footprint.high[i] + margin - b.low[i]
		high := b.high[i] - start[i] - footprint.low[i] + margin
		if low <= 0 || high <= 0 {
			return false
		}
		if low < nearest {
			nearest, motion = low, start[i]-end[i]
		}
		if high < nearest {
			nearest, motion = high, end[i]-start[i]
		}
	}
	return motion > 0
}

type mastSweep struct {
	island     *carrierIsland
	ship       state.InitializedPose
	vertices   []world.Vertex
	bladeCount int
	sine       []int16
}

func (s mastSweep) blocked(from, to state.InitializedPose, guardWall bool) bool {
	start, end := shipLocal(from, s.ship), shipLocal(to, s.ship)
	var turn [3]int16
	travel := 0
	for i := range turn {
		turn[i] = int16(to.Angles[i] - from.Angles[i])
		travel += int(math.Abs(float64(turn[i])))
	}
	// The angular distance to the middle pose bounds the motion of every
	// vertex throughout the interval, including turns with no translation.
	steps := max(1, (travel+1023)/1024)
	margin := 1 + float64(s.island.padding)*(float64(travel)/float64(2*steps)+48)*(2*math.Pi/65536)
	obstacles := s.island.masts
	wall := s.island.lowerWall()
	for j := 0; j < steps; j++ {
		t := (float64(j) + 0.5) / float64(steps)
		var a, b [3]float64
		var angles [3]uint16
		for i := range a {
			a[i] = start[i] + (end[i]-start[i])*float64(j)/float64(steps)
			b[i] = start[i] + (end[i]-start[i])*float64(j+1)/float64(steps)
			angles[i] = from.Angles[i] + uint16(int(math.Round(t*float64(turn[i]))))
		}
		axes := render3d.ModelAxes(angles, s.sine, [3]float64{}, false)
		var body carrierBox
		body.low, body.high = render3d.ModelBounds(s.vertices, axes)
		// Native ring animation rotates each prefix vertex in its own local
		// horizontal plane. Include its full sweep and the attached faces.
		for _, v := range s.vertices[:s.bladeCount] {
			radius := math.Hypot(float64(v[0]), float64(v[2]))
			for i, row := range axes {
				hub := float64(v[1]) * row[1]
				r := radius * math.Hypot(row[0], row[2])
				body.low[i] = min(body.low[i], hub-r)
				body.high[i] = max(body.high[i], hub+r)
			}
		}
		hits := func(box carrierBox) bool {
			if !box.blocks(a, b, body, margin) {
				return false
			}
			// A controller can begin flush against the lower wall. Rounding
			// clearance must still permit an outward step at fixed attitude.
			return !(travel == 0 && guardWall && box.separating(a, b, body, margin))
		}
		if guardWall && hits(wall) {
			return true
		}
		for _, box := range obstacles {
			if hits(box) {
				return true
			}
		}
	}
	return false
}

func (c *carrierIsland) lowerWall() carrierBox {
	return carrierBox{[3]float64{float64(c.left), float64(c.deck), float64(c.aft)}, [3]float64{float64(c.right), float64(c.roof), float64(c.fore)}}
}

// Try deflections of the controller's step, in order of forward progress.
// Prefer the open side of the mast on ties. Level travel and retaining the
// previous attitude let a descending or turning aircraft translate clear
// before its normal controller requests the descent or turn again.
func (s mastSweep) steer(from, want state.InitializedPose) state.InitializedPose {
	dx, dz := float64(int32(want.H0-from.H0)), float64(int32(want.H1-from.H1))
	distance := math.Hypot(dx, dz)
	if distance < 1 {
		dx, dz = -1, 0
	} else {
		dx, dz = dx/distance, dz/distance
	}
	step := max(4.0, min(max(distance, math.Abs(float64(int16(want.Height-from.Height)))), 96.0))
	origin := shipLocal(from, s.ship)
	// Pick the nearer side of the obstructing mast, rather than steering
	// around the centre of the entire ship.
	var closest [3]float64
	best := math.Inf(1)
	for _, box := range s.island.masts {
		var mid [3]float64
		score := 0.0
		for i := range mid {
			mid[i] = (box.low[i] + box.high[i]) / 2
			d := mid[i] - origin[i]
			score += d * d
		}
		if score < best {
			best, closest = score, mid
		}
	}
	side := 1.0
	if -dz*(origin[0]-closest[0])+dx*(origin[2]-closest[2]) < 0 {
		side = -1
	}
	for _, attitude := range [][3]uint16{want.Angles, from.Angles} {
		for _, turn := range [...]int{0, 1, -1, 2, -2, 3, -3, 4, -4, 6, -6, 8} {
			sin, cos := math.Sincos(side * float64(turn) * math.Pi / 8)
			p := want
			p.Angles = attitude
			p.H0 = from.H0 + uint32(int(math.Round((dx*cos-dz*sin)*step)))
			p.H1 = from.H1 + uint32(int(math.Round((dz*cos+dx*sin)*step)))
			for _, height := range [...]uint16{want.Height, from.Height} {
				p.Height = height
				if !s.blocked(from, p, true) {
					return p
				}
			}
		}
	}
	p := from
	p.Height += uint16(min(16.0, step))
	if !s.blocked(from, p, true) {
		return p
	}
	return from
}

func (s *State) clearCarrierMasts(e *state.InitializedEntity, before state.InitializedPose) {
	c := s.carrierIsland
	if !e.Visible || e.Participation >= 2 || e.FlightSlot <= 0 || e.FlightSlot >= len(c.rotors) || e.Kind < 0x20 || e.Kind > 0x26 || e.Pose == before || e.ModelID < 0 || e.ModelID >= len(s.assets.Models) {
		return
	}
	mesh := s.assets.Geometries[s.assets.Models[e.ModelID]]
	if mesh == nil {
		return
	}
	for _, row := range c.rows {
		ship := &s.init.Entities[row]
		if !ship.Visible || ship.ModelID != 64 {
			continue
		}
		a, b := shipLocal(before, ship.Pose), shipLocal(e.Pose, ship.Pose)
		if !c.mastBounds.blocks(a, b, carrierBox{}, float64(c.padding)+3) {
			continue
		}
		count := 0
		switch e.Object.Raw[1] {
		case 1:
			count = 8
		case 2:
			count = 10
		}
		sweep := mastSweep{c, ship.Pose, mesh.Vertices, min(count, len(mesh.Vertices)), s.assets.Sine}
		if sweep.blocked(before, e.Pose, false) {
			e.Pose = sweep.steer(before, e.Pose)
			s.syncDeath(e)
		}
	}
}
