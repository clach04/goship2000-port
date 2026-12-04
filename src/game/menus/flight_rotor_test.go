package menus

import (
	"os"
	"testing"

	"gunship2000-assets/game/assets"
	"gunship2000-assets/game/configuration"
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/sounds"
)

func TestRotorTelemetryOwnshipAndBatchedControls(t *testing.T) {
	r := &FlightRuntime{State: &flight.State{Rotor: 1, Collective: 23, Vertical: -20, RadarAltitude: 22}, Systems: flight.NewSystems([]int16{70, 0}, []bool{true, false})}
	p := &RenderingPreview{Flight: r}
	r.Systems.Damage[0], r.Systems.Damage[2], r.Systems.Damage[7] = 2, 1, 2
	s := p.flightRotorState()
	if !s.Powered || !s.Airborne || s.Collective != 23 || s.Vertical != -20 || s.RotorDamage != 2 || s.EngineDamage != [2]byte{1, 2} {
		t.Fatal(s)
	}
	for _, idx := range []int{3, 9} {
		r.Systems.Damage[idx] = 2
		if p.flightRotorState().Powered {
			t.Fatal("failed supply remained powered", idx)
		}
		r.Systems.Damage[idx] = 0
	}
	r.Systems.Fuel[0] = 0
	if p.flightRotorState().Powered {
		t.Fatal("empty player borrowed follower fuel")
	}
	r.Systems.Fuel[0] = 70
	// A stalled presentation thread cannot grow unbounded history while
	// traversing a film. The newest complete accepted poses survive.
	for i := 1; i <= 180; i++ {
		r.Steps = uint64(i)
		r.State.Collective = int16(i % 32)
		p.recordRotorState()
	}
	h := &r.rotorHistory
	if h.count != 16 {
		t.Fatal(h.count)
	}
	for i := uint64(165); i <= 180; i++ {
		row := h.latest[i%16]
		if row.Step != i || row.Collective != int16(i%32) {
			t.Fatal(i, row)
		}
	}
}

func TestAmigaFlightControlBatchEquivalence(t *testing.T) {
	path := os.Getenv("GOSHIP_AMIGA_REFERENCE_PACK")
	if path == "" {
		t.Skip("requires private prepared V3.32 flight bank")
	}
	var want sounds.AmigaRotorStatus
	for _, batch := range []int{1, 2, 4, 16} {
		prefs := sounds.DefaultAudioPreferences()
		prefs.Editions.Rotor = configuration.EditionAmiga
		player, err := sounds.NewAudioPlayer(&assets.AudioAssets{AmigaAudioPath: path}, prefs)
		if err != nil {
			t.Fatal(err)
		}
		r := &FlightRuntime{State: &flight.State{}, Systems: flight.NewSystems([]int16{100}, []bool{true})}
		p := &RenderingPreview{Flight: r}
		p.syncRotorStates(player)
		for step := 1; step <= 160; step++ {
			r.Steps = uint64(step)
			r.State.Collective = int16((step / 3) % 32)
			r.State.Rotor = 1
			if step >= 66 && step < 100 {
				r.State.Rotor = 0
			}
			p.recordRotorState()
			if step%batch == 0 {
				p.syncRotorStates(player)
				p.syncRotorStates(player)
			}
		}
		status := player.Status().AmigaRotor
		if status == nil || !status.Active || status.Periods[0] == 0 {
			t.Fatal("missing active drive", batch, status)
		}
		if batch == 1 {
			want = *status
		} else if *status != want {
			t.Fatal("batch or duplicate draw lost an intermediate transition", batch, status, want)
		}
		player.Stop()
	}
}
