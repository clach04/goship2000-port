package menus

import "gunship2000-assets/game/sounds"

// Retain one observation per accepted flight step, including steps batched by
// time compression. Sixteen is the maximum normal flight batch. A long replay
// seek discards earlier, inaudible control history and restores at its destination.
type flightRotorHistory struct {
	latest [16]sounds.FlightRotorState
	count  int
}

func (p *RenderingPreview) flightRotorState() sounds.FlightRotorState {
	r := p.Flight
	s := r.State
	d := r.Systems.Damage
	airborne := s.RadarAltitude > 2
	single := false
	if init := p.Initialized; init != nil {
		if r.Steps == 0 {
			airborne = init.Switches&0x800 != 0
		}
		if init.PlayerRow >= 0 && init.PlayerRow < len(init.Entities) {
			selector := init.Entities[init.PlayerRow].SerializedAircraftSelector & 7
			single = selector == 3 || selector == 5
		}
	}
	return sounds.FlightRotorState{
		Step: r.Steps, Collective: s.Collective, Vertical: s.Vertical, Airborne: airborne,
		Powered:     s.Rotor != 0 && len(r.Systems.Fuel) > 0 && r.Systems.Fuel[0] > 0 && d[9] == 0 && d[3]&3 != 2,
		RotorDamage: d[0], EngineDamage: [2]byte{d[2], d[7]}, SingleEngine: single,
	}
}

func (p *RenderingPreview) recordRotorState() {
	h := &p.Flight.rotorHistory
	s := p.flightRotorState()
	h.latest[s.Step%uint64(len(h.latest))] = s
	h.count = min(h.count+1, len(h.latest))
}

func (p *RenderingPreview) syncRotorStates(player *sounds.AudioPlayer) {
	if p.Flight == nil || p.Flight.State == nil {
		return
	}
	h := &p.Flight.rotorHistory
	if h.count == 0 {
		player.UpdateFlightRotor(p.flightRotorState())
		return
	}
	for i := h.count - 1; i >= 0; i-- {
		step := p.Flight.Steps - uint64(i)
		player.UpdateFlightRotor(h.latest[step%uint64(len(h.latest))])
	}
	h.count = 0
}
