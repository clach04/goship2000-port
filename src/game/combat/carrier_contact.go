package combat

import (
	"gunship2000-assets/game/render3d"
	gamestate "gunship2000-assets/game/state"
	"gunship2000-assets/game/world"
	"math"
)

// The raised first contact region of carrier model 64 is its rectangular island.
// Keep source geometry and ship rows immutable. A destroyed/replaced ship no
// longer supplies a wall. Ordinary bases never enter this contact path.
type carrierRotor struct {
	radius, height int32
	modelID        int
}
type carrierIsland struct {
	mastBounds                   carrierBox
	masts                        []carrierBox
	deck                         int32
	padding                      int32
	rotors                       [5]carrierRotor
	rows                         []int
	left, right, aft, fore, roof int32
}

// EnableCarrierArrival makes accepted carrier movement own berth arrival.
func (s *State) EnableCarrierArrival() { s.carrierArrival = true }

// EnableCoordinatedRoutes selects the recorded group-start and final deck approach policy.
func (s *State) EnableCoordinatedRoutes(berths [5]NavigationPoint) {
	s.coordinatedRoutes = true
	s.carrierBerths = berths
}

func (s *State) EnableCarrierClearance() {
	const carrierModel = 64
	if s.init.Switches&0x1000 == 0 || len(s.assets.Models) <= carrierModel {
		return
	}
	g := s.assets.Geometries[s.assets.Models[carrierModel]]
	if g == nil || len(g.Heights) < 2 {
		return
	}
	r := g.Heights[0]
	if len(r.Points) != 5 || r.Points[0] != r.Points[4] || r.Plane[0] != 0 || r.Plane[2] != 0 || r.Plane[1] == 0 {
		return
	}
	left, right := r.Points[0][0], r.Points[0][0]
	aft, fore := r.Points[0][1], r.Points[0][1]
	for i, v := range r.Points[:4] {
		next := r.Points[i+1]
		if (next[0] == v[0]) == (next[1] == v[1]) {
			return
		}
		left, right = min(left, v[0]), max(right, v[0])
		aft, fore = min(aft, v[1]), max(fore, v[1])
	}
	x, z := left+(right-left)/2, aft+(fore-aft)/2
	roof, err := world.RegionHeight(g.Heights, x, z, 32767)
	deck, e := world.RegionHeight(g.Heights[1:], x, z, 32767)
	if err != nil || e != nil || roof <= deck || deck <= 0 {
		return
	}
	island := &carrierIsland{deck: int32(deck), left: int32(left), right: int32(right), aft: int32(aft), fore: int32(fore), roof: int32(roof)}
	for i, e := range s.init.Entities {
		if e.ModelID == carrierModel {
			island.rows = append(island.rows, i)
			continue
		}
		if e.FlightSlot < 1 || e.FlightSlot >= len(island.rotors) || e.ModelID < 0 || e.ModelID >= len(s.assets.Models) {
			continue
		}
		mesh := s.assets.Geometries[s.assets.Models[e.ModelID]]
		if mesh == nil {
			continue
		}
		// Extent is the painter's metric, measured in different units.
		// A vertex's Manhattan length bounds its projection at every attitude.
		rotorPoints := 0
		switch e.Object.Raw[1] {
		case 1:
			rotorPoints = 8
		case 2:
			rotorPoints = 10
		}
		for j, v := range mesh.Vertices {
			x, y, z := int32(v[0]), int32(v[1]), int32(v[2])
			island.padding = max(island.padding, max(x, -x)+max(y, -y)+max(z, -z))
			if j < rotorPoints {
				rotor := &island.rotors[e.FlightSlot]
				rotor.modelID, rotor.height = e.ModelID, y
				rotor.radius = max(rotor.radius, int32(math.Ceil(math.Hypot(float64(x), float64(z)))))
			}
		}
	}
	if len(island.rows) > 0 {
		s.carrierIsland = island
	}
}

func (s *State) clearCarrierContact(e *gamestate.InitializedEntity, before gamestate.InitializedPose) {
	island := s.carrierIsland
	if island == nil || e.FlightSlot <= 0 || e.FlightSlot >= len(island.rotors) || !e.Visible || e.Kind < 0x20 || e.Kind > 0x26 || e.Participation >= 2 || e.ModelID < 0 || e.ModelID >= len(s.assets.Models) {
		return
	}
	g := s.assets.Geometries[s.assets.Models[e.ModelID]]
	if g == nil || len(g.Vertices) == 0 {
		return
	}
	for _, row := range island.rows {
		ship := &s.init.Entities[row]
		if !ship.Visible || ship.ModelID != 64 {
			continue
		}
		x, z := int32(e.Pose.H0-ship.Pose.H0), int32(e.Pose.H1-ship.Pose.H1)
		y := int32(int16(e.Pose.Height)) - int32(int16(ship.Pose.Height))
		extent := island.padding
		if x+extent < island.left || x-extent > island.right || z+extent < island.aft || z-extent > island.fore || y-extent > island.roof {
			continue
		}
		// Use the same fixed-point model orientation as the aircraft display.
		// Its origin alone can be clear while a rotor tip or tail enters the island.
		m := render3d.Rotation(e.Pose.Angles, s.assets.Sine, false)
		left, right, aft, fore, bottom := x, x, z, z, y
		for _, v := range g.Vertices {
			offset := func(axis int) int32 {
				return (int32(v[0])*int32(m[axis][0]) + int32(v[1])*int32(m[axis][1]) + int32(v[2])*int32(m[axis][2])) >> 14
			}
			vx, vz := x+offset(0), z+offset(2)
			left, right = min(left, vx), max(right, vx)
			aft, fore = min(aft, vz), max(fore, vz)
			bottom = min(bottom, y+offset(1))
		}
		// Include all visual blade phases without reading presentation state.
		if rotor := island.rotors[e.FlightSlot]; rotor.radius > 0 && rotor.modelID == e.ModelID {
			cx := x + (rotor.height * int32(m[0][1]) >> 14)
			cz := z + (rotor.height * int32(m[2][1]) >> 14)
			left, right = min(left, cx-rotor.radius), max(right, cx+rotor.radius)
			aft, fore = min(aft, cz-rotor.radius), max(fore, cz+rotor.radius)
		}
		if right <= island.left || left >= island.right || fore <= island.aft || aft >= island.fore || bottom >= island.roof {
			continue
		}
		// At a corner berth the X and Z maxima can belong to different
		// vertices. A separating plane can prove the entire rotated model
		// and swept rotor clear even though their bounding rectangle overlaps.
		if s.carrierArrival && s.carrierBerths[e.FlightSlot] == (NavigationPoint{H0: e.Pose.H0, H1: e.Pose.H1}) &&
			island.clearBerthCorner(x, z, m, g.Vertices, e.Object.Raw[1]) {
			continue
		}
		if bottom+int32(int16(before.Height)-int16(e.Pose.Height)) >= island.roof {
			e.Pose.Height += uint16(island.roof - bottom)
		} else {
			// Resolve just the penetrating axis; tangential movement, controls
			// and existing route/engagement decisions remain with their owners.
			west, east, south, north := right-island.left, island.right-left, fore-island.aft, island.fore-aft
			switch min(west, east, south, north) {
			case west:
				e.Pose.H0 -= uint32(west)
			case east:
				e.Pose.H0 += uint32(east)
			case south:
				e.Pose.H1 -= uint32(south)
			case north:
				e.Pose.H1 += uint32(north)
			}
		}
		s.syncDeath(e)
	}
}

// ClearDisplayedRotor bends only the interior of a displayed turn around the
// nearest island corner. The span endpoints and the flight state stay with
// their logical owners. A circular footprint covers every animated blade phase.
func (s *State) ClearDisplayedRotor(slot int, in *render3d.Instance, frac *render3d.PoseFraction) {
	island := s.carrierIsland
	if island == nil || slot <= 0 || slot >= len(island.rotors) {
		return
	}
	rotor := island.rotors[slot]
	if rotor.modelID != in.ModelID || rotor.radius == 0 {
		return
	}
	for _, row := range island.rows {
		ship := &s.init.Entities[row]
		if !ship.Visible || ship.ModelID != 64 {
			continue
		}
		x, z := float64(int32(in.H0-ship.Pose.H0))+frac.Position[0], float64(int32(in.H1-ship.Pose.H1))+frac.Position[2]
		y := float64(int32(int16(in.Height))-int32(int16(ship.Pose.Height))) + frac.Position[1]
		r := float64(rotor.radius) + 1 // animated vertex rounding
		extent := r + math.Abs(float64(rotor.height))
		if x < float64(island.left)-extent || x > float64(island.right)+extent || z < float64(island.aft)-extent || z > float64(island.fore)+extent || y > float64(island.roof)+extent {
			continue
		}
		m := render3d.Rotation(in.Angles, s.assets.Sine, false)
		hub := float64(rotor.height) / 16384
		x += hub * float64(m[0][1])
		z += hub * float64(m[2][1])
		if y+hub*float64(m[1][1])-r*math.Hypot(float64(m[1][0]), float64(m[1][2]))/16384 > float64(island.roof) {
			continue
		}
		cx := max(float64(island.left), min(float64(island.right), x))
		cz := max(float64(island.aft), min(float64(island.fore), z))
		dx, dz := x-cx, z-cz
		d := math.Hypot(dx, dz)
		if dx == 0 || dz == 0 || d >= r {
			continue
		}
		for _, axis := range []struct {
			pos   *uint32
			rem   *float64
			delta float64
		}{{&in.H0, &frac.Position[0], dx}, {&in.H1, &frac.Position[2], dz}} {
			v := float64(*axis.pos) + *axis.rem + axis.delta*(r/d-1)
			*axis.pos = uint32(math.Round(v))
			*axis.rem = v - float64(*axis.pos)
		}
	}
}

func (c *carrierIsland) clearBerthCorner(x, z int32, m render3d.Matrix, vertices []world.Vertex, callback byte) bool {
	dx := float64(max(c.left, min(x, c.right)) - x)
	dz := float64(max(c.aft, min(z, c.fore)) - z)
	if dx == 0 || dz == 0 {
		return false
	}
	// Project into the model frame. A unit of clearance also covers
	// truncation at the contact controller's fixed-point boundary.
	distance := math.Hypot(dx, dz)
	var axis [3]float64
	for j := range axis {
		axis[j] = (dx*float64(m[0][j]) + dz*float64(m[2][j])) / (16384 * distance)
	}
	tips := 0
	switch callback {
	case 1:
		tips = 8
	case 2:
		tips = 10
	}
	for i, v := range vertices {
		y := float64(v[1]) * axis[1]
		extent := float64(v[0])*axis[0] + y + float64(v[2])*axis[2]
		if i < tips {
			extent = y + math.Hypot(float64(v[0]), float64(v[2]))*math.Hypot(axis[0], axis[2])
		}
		if extent >= distance-2 {
			return false
		}
	}
	return true
}
