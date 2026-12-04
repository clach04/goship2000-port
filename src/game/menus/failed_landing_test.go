package menus

import (
	"testing"

	"gunship2000-assets/game/flight"
)

func TestFailedLandingOwnsOnlyGroundContactPresentation(t *testing.T) {
	for _, tc := range []struct {
		cause  string
		status byte
		count  int16
		effect uint16
		mapped bool
	}{
		{"hard-landing", 4, 2, 0x11, true},
		{"rough-contact", 16, 8, 0x28, true},
		{"damage-fuel", 16, 8, 0x28, false},
		{"", 4, 2, 0x11, false},
	} {
		s := flight.State{Terminal: &flight.Terminal{Kind: tc.cause, Status: tc.status, Countdown: tc.count}}
		var presentation terminalPresentation
		for i := int16(0); i < tc.count; i++ {
			commands, err := presentation.advance(&s, terminalPresentationInputs{AudioEnabled: true, View: 3, SpeechInhibited: true})
			if err != nil || len(commands) != 2 || commands[0].event != 0x0b || commands[1].event != tc.effect {
				t.Fatalf("%s iteration %d: %+v, %v", tc.cause, i, commands, err)
			}
			phase := noLandingAudio
			if tc.mapped {
				phase = landingContinue
				if i == 0 {
					phase = landingStart
				}
			}
			if commands[1].landing != phase || (phase == landingStart && !commands[1].speechInhibited) || presentation.RNGCalls != 0 || s.Terminal.Countdown != tc.count-i-1 {
				t.Fatalf("%s iteration %d: %+v, countdown=%d", tc.cause, i, commands, s.Terminal.Countdown)
			}
		}
		if !presentation.Completed {
			t.Fatal(tc.cause)
		}
	}
}
