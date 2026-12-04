package menus

import (
	"gunship2000-assets/game/combat"
	"gunship2000-assets/game/flight"
	"gunship2000-assets/game/sounds"
	"gunship2000-assets/game/state"
	"testing"
)

func TestFlightAudioBatchedContactAndLossObservations(t *testing.T) {
	v := &RenderingPreview{Flight: &FlightRuntime{Combat: &combat.State{}, State: &flight.State{}}, Initialized: &state.InitializedMission{Entities: make([]state.InitializedEntity, 4)}}
	r := v.Flight
	r.Combat.Slots[0] = combat.Projectile{Flags: 1, Target: 2}
	v.Initialized.Entities[2].Object.Raw[12] = 46
	r.Combat.Events = []combat.Event{
		{Kind: "launch", Slot: 0}, {Kind: "sound", Command: 7, Slot: 0}, {Kind: "sound", Command: 0x10, Slot: 0, SoundSubject: 3}, {Kind: "impact", Slot: 0, Target: 2}, {Kind: "sound", Command: 0x10, Slot: -1, SoundSubject: 3}, {Kind: "terrain-impact", Slot: 0},
	}
	v.collectCombatEvents()
	r.Combat.Slots[0] = combat.Projectile{Flags: 2}
	r.Combat.Events = []combat.Event{{Kind: "launch", Slot: 0}, {Kind: "sound", Command: 7, Slot: 0}, {Kind: "sound", Command: 0x10, Slot: 0, SoundSubject: 2}}
	v.collectCombatEvents()
	q := v.takeSceneAudio()
	want := []sounds.FlightAction{sounds.TrackedRelease, sounds.TrackedContact, sounds.TargetLoss, sounds.ShortRelease, sounds.ShortContact}
	if len(q) != len(want) {
		t.Fatal(q)
	}
	for i, a := range want {
		if q[i].occurrence.Action != a {
			t.Fatal(i, q[i])
		}
	}
	if q[0].occurrence.Owner == q[3].occurrence.Owner || q[2].occurrence.Model != 46 {
		t.Fatal(q)
	}
	for _, e := range r.CombatEvents {
		if e.SoundSubject != 0 {
			t.Fatal("observation retained in diagnostic state")
		}
	}
	r.SystemFlags = 0
	v.applyFlightCommand(9, nil)
	if len(v.takeSceneAudio()) != 0 {
		t.Fatal("unavailable bay")
	}
	r.SystemFlags = 1
	v.applyFlightCommand(9, nil)
	if got := v.takeSceneAudio(); len(got) != 1 || got[0].occurrence.Action != sounds.BayToggled || got[0].event != 0 {
		t.Fatal(got)
	}
}

func TestFlightSpatialObservationsSurviveBatch(t *testing.T) {
	v := &RenderingPreview{Flight: &FlightRuntime{Combat: &combat.State{}}, Initialized: &state.InitializedMission{Entities: make([]state.InitializedEntity, 3)}}
	contact := state.InitializedPose{H0: 5000, Height: 23, H1: 140}
	target := state.InitializedPose{H0: 5200, H1: 110}
	r := v.Flight
	r.Combat.Slots[0] = combat.Projectile{Flags: 1, Target: 2, Pose: target}
	v.Initialized.Entities[2].Object.Raw[12] = 46
	r.Combat.Events = []combat.Event{
		{Kind: "sound", Command: 0x10, Slot: 0, SoundSubject: 3, SoundPose: contact},
		{Kind: "sound", Command: 0x10, Slot: -1, SoundSubject: 3, SoundPose: target},
		{Kind: "wreckmodel-ready", Target: 2, SoundSubject: 3, Pose: target},
		{Kind: "wreckmodel-ready", Target: 1, Pose: contact}, // Unrelated replacement.
	}
	v.collectCombatEvents()
	q := v.takeSceneAudio()
	if len(q) != 3 {
		t.Fatal(q)
	}
	for i, want := range []sounds.FlightAction{sounds.TrackedContact, sounds.TargetLoss, sounds.AircraftWreck} {
		if q[i].occurrence.Action != want {
			t.Fatal(i, q)
		}
	}
	if q[0].occurrence.Source != soundPoint(contact, 0) || q[1].occurrence.Source != soundPoint(target, 0) || q[2].occurrence.Source != soundPoint(target, 0) || q[2].event != 0 {
		t.Fatal(q)
	}
	for _, e := range r.CombatEvents {
		if e.SoundSubject != 0 || e.SoundPose != (state.InitializedPose{}) {
			t.Fatal(e)
		}
	}
	v.collectCombatEvents()
	if len(v.takeSceneAudio()) != 0 || len(r.CombatEvents) != 4 {
		t.Fatal("repeat or history change")
	}
}
