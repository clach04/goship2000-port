package sounds

// FilmLibraryEntry identifies the port's film shelf, which reuses the PC roster cue.
const FilmLibraryEntry uint16 = 0x100

// IntroAction describes events on the title animation's own timeline.
type IntroAction uint8

const (
	IntroLaunch IntroAction = iota + 1
	IntroImpact
)

func (p *AudioPlayer) PlayIntroAction(action IntroAction, delayFrames int) {
	switch action {
	case IntroLaunch:
		p.PlayIntroEffect(25, delayFrames)
	case IntroImpact:
		p.PlayIntroEffect(45, delayFrames)
	}
}

// Use the original GS4 command before the PC driver's rotary/select alias.
func menuEffectProgram(event uint16) (int, bool) {
	switch event {
	case 0x42:
		return 0, true
	case 0x24:
		return 1, true
	case 0x0d:
		return 2, true
	case 0x0e:
		return 3, true
	case 0x23:
		return 4, true
	case 0x13:
		return 5, true
	case 0x22:
		return 6, true
	case 0x21:
		return 7, true
	}
	return 0, false
}
