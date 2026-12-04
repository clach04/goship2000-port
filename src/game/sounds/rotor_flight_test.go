package sounds

import (
	"gunship2000-assets/game/amigaaudio"
	"gunship2000-assets/game/assets"
	"slices"
	"testing"
	"time"
)

// Read a standalone speech bank in the retained private speech capture tests.
// Ordinary startup shares one authenticated read across the selected voices.
func openAmigaSpeech(path string) (*amigaSpeech, error) {
	p, err := amigaaudio.Read(path)
	if err != nil {
		return nil, err
	}
	return newAmigaSpeech(p)
}

func TestRotorDriveClockPowerAndDescent(t *testing.T) {
	s := FlightRotorState{Powered: true}
	d := rotorDrive{initialized: true, startupSteps: 11}
	sum := 0
	for step := uint64(0); step < 120; step++ {
		q := rotorElapsed(step)
		if q != 13107 && q != 15291 {
			t.Fatalf("step %d unexpected CIA interval %d", step, q)
		}
		if q == 13107 {
			sum += 6
		} else {
			sum += 7
		}
		before := d.rpm
		d.advance(s, q)
		if d.rpm < before {
			t.Fatal("uncommanded decrease", before, d)
		}
	}
	if sum != 756 || d.engine != 23 || d.rpm != 256 {
		t.Fatalf("stable state: %+v ticks=%d", d, sum)
	}
	// Engine health comes from the two actual source damage categories.
	s.EngineDamage = [2]byte{0, 2}
	d.advance(s, 13107)
	if d.rpm != 133 {
		t.Fatal("twin-engine damage", d)
	}
	s.SingleEngine = true
	for i := 0; i < 32; i++ {
		d.advance(s, 13107)
	}
	if d.rpm != 256 {
		t.Fatal("single engine uses its own drive", d)
	}
	s.Powered = false
	s.Vertical = 0
	d.advance(s, 13107)
	if d.rpm != 241 {
		t.Fatal("ground rundown", d.rpm)
	}
	s.Vertical = -26
	d.advance(s, 13107)
	if d.rpm != 242 {
		t.Fatal("shallow autorotation", d.rpm)
	}
	s.Vertical = -27
	d.advance(s, 13107)
	if d.rpm != 244 {
		t.Fatal("deep autorotation", d.rpm)
	}
}

type projectileRotorWitness struct {
	combatFakeRotor
	releases int
}

func (r *projectileRotorWitness) releaseProjectile() error { r.releases++; return nil }

func TestAmigaFlightRotorOwnership(t *testing.T) {
	p, err := NewAudioPlayer(&assets.AudioAssets{ASoundGS2Data: []byte{1}, GS2Commands: map[uint16]assets.AudioGS2Command{
		0x17: {EventID: 0x17}, 7: {EventID: 7},
	}}, DefaultAudioPreferences())
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	p.amigaRotor, err = newAmigaRotor(syntheticRotorPack())
	if err != nil {
		t.Fatal(err)
	}
	var worker *projectileRotorWitness
	p.openRotor = func(_ []byte, pitch uint16) (rotorPlayback, error) {
		if pitch != 0 {
			t.Fatal("second sustained rotor", pitch)
		}
		worker = &projectileRotorWitness{}
		return worker, nil
	}
	p.PlayInitializationStart()
	if err = p.PlayGS2Event(0x17, 0); err != nil {
		t.Fatal(err)
	}
	if err = p.PlayGS2Event(7, 0); err != nil {
		t.Fatal(err)
	}
	p.UpdateRotor(6)
	p.UpdateRotor(8)
	if !slices.Equal(worker.fixed, []uint16{0x17, 7}) || len(worker.commands) != 0 || worker.releases != 1 {
		t.Fatal("lost GS2 effect or reactivated PC rotor", worker)
	}

	s := FlightRotorState{Step: 200, Powered: true, Airborne: true, Collective: 15}
	p.UpdateFlightRotor(s)
	base := p.Status().AmigaRotor
	if base.Periods != [2]int{916, 756} {
		t.Fatal(base)
	}
	buf := make([]float32, 128)
	p.RenderStereo(buf, 64)
	before := *p.Status().AmigaRotor
	p.SetEffectsPaused(true)
	p.RenderStereo(buf, 64)
	p.UpdateFlightRotor(s)
	if got := *p.Status().AmigaRotor; got != before {
		t.Fatal("paused or repeated draw advanced", got, before)
	}
	p.SetEffectsPaused(false)
	p.SetSoundEffectsEnabled(false)
	p.RenderStereo(buf, 64)
	for _, n := range buf {
		if n != 0 {
			t.Fatal("mute leaked", n)
		}
	}
	if p.Status().AmigaRotor.Frames != before.Frames+64 {
		t.Fatal("mute stopped DMA")
	}
	p.SetSoundEffectsEnabled(true)
	s.Step++
	s.Collective = 31
	p.UpdateFlightRotor(s)
	if p.Status().AmigaRotor.Periods[1] >= 756 {
		t.Fatal("control update lost")
	}
	p.RestoreFlightEffects(14)
	p.UpdateFlightRotor(FlightRotorState{Step: 100, Powered: true, Airborne: true, Collective: 15})
	if got := *p.Status().AmigaRotor; got.Periods != base.Periods || got.Frames != 0 {
		t.Fatal("restore leaked prior phase", got)
	}
	p.StopRotor()
	if got := p.Status().AmigaRotor; got.Active || got.Frames != 0 {
		t.Fatal("menu ownership", got)
	}
	p.SetDeviceClock(false)
	p.UpdateFlightRotor(s)
	if p.Status().AmigaRotor.Active {
		t.Fatal("failed device reactivated owner")
	}
}

// Verify the actual retained OPL driver after the Amiga bank claims sustained
// rotor. F9 and its hardware key-off must not leave a permanent replacement
// noise, nor prevent later independent combat constructors from sounding.
func TestEffectsOnlyRotorWorker(t *testing.T) {
	commands, src := combatCommandFixture(t)
	layout := assets.IslandIce469085.AudioLayout.Drivers["GS2"]
	r, err := openRotorStream(src[layout.DSFile:], 0)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	peak := func(blocks int) float32 {
		t.Helper()
		var result float32
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		for i := 0; i < blocks; i++ {
			select {
			case pcm := <-r.pcm:
				for _, x := range pcm {
					result = max(result, x, -x)
				}
			case <-r.done:
				t.Fatal(r.Status())
			case <-timer.C:
				t.Fatal("worker timed out", r.Status())
			}
		}
		return result
	}
	if v := peak(8); v != 0 {
		t.Fatal("PC rotor leaked on opening", v)
	}
	if err = r.GS2Command(commands[0x17]); err != nil {
		t.Fatal(err)
	}
	if v := peak(50); v == 0 {
		t.Fatal("missing projectile audio")
	}
	if err = r.releaseProjectile(); err != nil {
		t.Fatal(err)
	}
	peak(200) // drain queued PCM and the hardware envelope's release
	if v := peak(20); v != 0 {
		t.Fatal("projectile row rearmed itself", v)
	}
	if err = r.GS2Command(commands[7]); err != nil {
		t.Fatal(err)
	}
	if v := peak(50); v == 0 {
		t.Fatal("missing subsequent combat sound")
	}
	if s := r.Status(); s.Commands != 0 || s.FixedCommands != 2 || s.Failure != "" {
		t.Fatal(s)
	}
}
