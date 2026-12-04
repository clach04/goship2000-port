package menus

import (
	sound "gunship2000-assets/game/sounds"
)

// Each reached PC terminal visit produces a rotor release followed by an
// effect. The final visit has no displayed picture and belongs to handoff.
type crashSceneAudio struct {
	visits        [8][2]sceneAudioCommand
	count, played int
}

func (c *FrontEnd) finishCrashAudio() {
	a := &c.crash.audio
	for a.played < a.count {
		c.endingSceneAudio = append(c.endingSceneAudio, a.visits[a.played][:]...)
		a.played++
	}
}

func (c *FrontEnd) playSceneCommand(p *sound.AudioPlayer, q sceneAudioCommand) {
	if q.event == 0x0b {
		p.UpdateRotor(q.argument)
	} else if err := p.PlayGS2Event(q.event, q.argument); err != nil {
		c.reportDiagnostic("audio", err.Error(), err)
	}
}

// Move only reached, qualified pairs to the presentation owner. All other
// callers of these same numeric commands continue through normal routing.
func (c *FrontEnd) collectCrashVisit(p *sound.AudioPlayer, commands []sceneAudioCommand, listener sound.FlightListener) bool {
	b := c.crash
	if b == nil || len(commands) < 2 || commands[0].event != 0x0b || commands[1].landing == noLandingAudio {
		return false
	}
	stop, q := commands[0], commands[1]
	if q.landing == landingStart {
		p.FailedLandingAudio(true, !q.speechInhibited, listener)
	}
	if b.amiga {
		p.UpdateRotor(stop.argument)
	} else if b.audio.count < len(b.audio.visits) {
		b.audio.visits[b.audio.count] = [2]sceneAudioCommand{stop, q}
		b.audio.count++
	}
	return true
}

func (c *FrontEnd) playCrashStageAudio(p *sound.AudioPlayer) {
	b := c.crash
	if b == nil {
		return
	}
	for a := &b.audio; a.played < a.count && a.played <= b.stage(); a.played++ {
		for _, q := range a.visits[a.played] {
			c.playSceneCommand(p, q)
		}
	}
}

// Screen ownership stays in menus; the sound service consumes semantic owners
// and source events without importing screen/controller types.
func syncFrontEndAudio(p *sound.AudioPlayer, c *FrontEnd) {
	syncFrontEndAudioPaused(p, c, false, nil)
}
func syncFrontEndAudioPaused(p *sound.AudioPlayer, c *FrontEnd, forcedPause bool, viewer *ReplayViewer) {
	if c == nil {
		return
	}
	// Playback transport has its own stop/focus state. The recorded engine keeps
	// its source speech/loop gates; viewer pause changes only the PCM transport.
	screenOwner := c.Screen
	if screenOwner == ScreenQuit {
		screenOwner = c.previousScreen
	}
	if screenOwner == ScreenReplay && c.Viewer != nil && c.Viewer.Playback != nil {
		v := c.Viewer
		// Source handoff owns GS2 sound now. Discard menu tails at entry, as live
		// flight does; PLAY's queued menu cue must not replay on a later library exit.
		c.takeAudioCues()
		if v.AudioReset {
			p.StopEffects()
			p.StopRotor()
			// A new playback/rewind is a new sound session. Resume never sets
			// this flag: it retains this driver without replaying initialization.
			p.PlayInitializationStart()
			v.AudioReset = false
		}
		v.Playback.Engine.audioFocusPaused = c.audioFocusPaused
		syncFrontEndAudioPaused(p, v.Playback.Engine, forcedPause || c.Screen == ScreenQuit || v.Stopped, v)
		v.fastSpeechBatch = false
		return
	}
	paused := forcedPause || c.Screen == ScreenQuit || c.audioFocusPaused
	// Live time compression accelerates the simulation only. Replay transport
	// can skip many operations before this frame drains their sound commands.
	fast := viewer != nil && (viewer.Fast || viewer.Next || viewer.DemoSkip > 0 || viewer.fastSpeechBatch || viewer.skipCrash)
	gpsOnly := false
	if v := c.Rendering; v != nil && (c.Screen == ScreenScene || c.Screen == ScreenQuit) {
		// EndSortie also sets both simulation pause flags. The terminal
		// presentation and its soundtrack continue on their own clocks.
		finalized := c.crash != nil && v.Flight != nil && v.Flight.TerminalPresentation.Completed
		paused = paused || !finalized && (v.Paused || v.Flight != nil && v.Flight.Paused)
		gpsOnly = !paused && viewer == nil && v.GPS != nil
		paused = paused || v.GPS != nil
	}
	p.SetEffectsPaused(paused)
	p.SetSpeechTransport(fast, gpsOnly)
	// Final terminal commands precede the GS EXEC/handoff even on DEC->0.
	// They retain GS2 driver IDs; the following GS debrief owns replacement.
	ending := c.endingSceneAudio
	c.endingSceneAudio = nil
	if c.Screen == ScreenDebrief || c.Screen == ScreenFilms || c.Screen == ScreenQuit && (c.previousScreen == ScreenDebrief || c.previousScreen == ScreenFilms) {
		for _, q := range ending {
			if q.event == 0 || q.firingAircraft != "" || q.speech != "" {
				continue
			}
			if q.landing != noLandingAudio && p.FailedLandingAudio(false, false, sound.FlightListener{}) {
				continue // The visual has ended. Consume the final mapped PC cue without starting a tail.
			}
			c.playSceneCommand(p, q)
		}
	}

	screen := c.Screen
	if screen == ScreenQuit {
		screen = c.previousScreen
	}
	if screen == ScreenCrash {
		for i := 0; i < len(ending); i++ {
			if c.collectCrashVisit(p, ending[i:], sound.FlightListener{}) {
				i++
			} else if q := ending[i]; q.event != 0 && q.firingAircraft == "" && q.speech == "" {
				c.playSceneCommand(p, q)
			}
		}
		c.playCrashStageAudio(p)
		return
	}
	owner := "office"
	if screen == ScreenScene || screen == ScreenSceneInitialization {
		// Clear outstanding menu tails once at handoff, without disabling or
		// repeatedly suppressing the independent effect/speech category.
		if p.Status().MusicOwner != "silent" {
			p.StopEffects()
		}
		p.Sync("silent", nil, c.ExitRequested)
		c.takeAudioCues()
		if screen == ScreenSceneInitialization {
			p.ResetFlightEffectVoices()
		}
		if screen == ScreenSceneInitialization && c.SceneEntry != nil && !c.SceneEntry.earlySoundIssued {
			c.SceneEntry.earlySoundIssued = true // Muted entry consumes the action too.
			p.PlayInitializationEarly()
		}
		if screen == ScreenSceneInitialization && c.SceneEntry != nil && c.SceneEntry.soundPending {
			// Native readiness publishes this once after data imports. A cancelled
			// modal or an effects re-enable must not manufacture another start.
			c.SceneEntry.soundPending = false
			p.PlayInitializationStart()
		}
		if c.Rendering != nil && screen == ScreenScene {
			v := c.Rendering
			p.SetRotorListener(flightRotorListener(v, viewer))
			v.syncRotorStates(p)
			focus := v.followedAircraft()
			if viewer != nil && !viewer.Practice && !viewer.Demo && !v.Flight.TerminalPresentation.Active {
				focus = ""
				if !viewer.Map && v.GPS == nil && viewer.Actor >= 0 && viewer.Actor < len(v.Initialized.Entities) {
					focus = v.Initialized.Entities[viewer.Actor].ID
				}
			}
			p.FollowWeaponAudio(focus)
			listener := v.effectListener(viewer)
			listener.TransportSkipped = fast
			r := v.Flight
			terminal := r != nil && r.TerminalPresentation.Active
			if r != nil {
				if fast || terminal && !r.lastEffectTerminal || !r.effectSessionStarted || r.Steps < r.lastEffectStep {
					p.ResetFlightEffectVoices()
				}
				r.effectSessionStarted, r.lastEffectStep, r.lastEffectTerminal = true, r.Steps, terminal
			}
			if terminal && !fast && (viewer == nil || !viewer.skipCrash) && c.crash == nil {
				c.beginCrashPresentation(p.AmigaLandingEffects())
			}
			terminalListener := listener
			if c.crash != nil && viewer != nil {
				// The terminal picture comes from the recorded aircraft, even if
				// the spectator was following a different actor before impact.
				terminalListener = v.effectListener(nil)
			}
			commands := v.takeSceneAudio()
			for i := 0; i < len(commands); i++ {
				if c.collectCrashVisit(p, commands[i:], terminalListener) {
					i++
					continue
				}
				q := commands[i]
				if q.speech != "" {
					if !q.speechInhibited {
						p.PlayFlightSpeech(q.speech)
					}
					continue
				}
				if q.landing != noLandingAudio && p.FailedLandingAudio(q.landing == landingStart && !fast && !r.TerminalPresentation.Completed, !q.speechInhibited, listener) {
					continue
				}
				if !terminal && p.DispatchFlightEffect(q.event, q.occurrence, listener) {
					continue
				}
				if q.event == 0 {
					continue
				}
				if q.firingAircraft != "" {
					if err := p.PlayWingmanWeapon(q.firingAircraft, q.event); err != nil {
						c.reportDiagnostic("audio", err.Error(), err)
					}
					continue
				}
				c.playSceneCommand(p, q)
			}
			c.playCrashStageAudio(p)
			if !fast && !terminal && !paused {
				v.updateFlightSources(p, listener)
			}
		}
		return
	}
	p.StopRotor()
	p.StopInitializationEarly() // Loader failure/return discards only its sustained cue.
	if screen == ScreenDebrief {
		owner = "debrief"
	}
	if screen == ScreenStartup && c.Startup != nil && !c.Startup.Done {
		if c.Startup.Stage == 0 {
			owner = "logo"
		} else {
			owner = "title"
		}
	}
	p.Sync(owner, c.takeAudioCues(), c.ExitRequested)
	if owner == "title" {
		playback := c.Startup
		for _, q := range playback.titleActions[:playback.titleCount] {
			p.PlayIntroAction(q.action, q.offsetFrames)
		}
		playback.titleCount = 0
	}
}
