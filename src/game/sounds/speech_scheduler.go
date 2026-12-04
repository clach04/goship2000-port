package sounds

import "gunship2000-assets/game/assets"

type speechPriority uint8

const (
	routinePriority speechPriority = iota
	targetPriority
	missionPriority
	warningPriority
	emergencyPriority
)

type speechDirection uint8

const (
	noBearing speechDirection = iota
	targetBearing
	threatBearing
)

const (
	wingmanCooldown = 3 * assets.AudioSampleRate / 2
	pendingLifetime = 3 * assets.AudioSampleRate
	finishGrace     = assets.AudioSampleRate / 10
)

type speechRequest struct {
	amiga     bool // owns a Paula channel while this mapped source is playing
	clip      speechClip
	key       uint16
	priority  speechPriority
	direction speechDirection
	exclusive int // 1..6 grants a per-phrase cooldown at actual start.
	requested uint64
}

// The audio player mutex owns this state. All durations use output frames.
type speechScheduler struct {
	mappedFrame          bool // ownership of the most recently mixed frame, including a final sample
	active               speechRequest
	queue                [3]speechRequest
	count                int
	phase, clock, starts uint64
	eligible             [6]uint64
}

func (s *speechScheduler) reset() {
	*s = speechScheduler{starts: s.starts}
}

func (s *speechScheduler) remove(i int) {
	copy(s.queue[i:s.count-1], s.queue[i+1:s.count])
	s.count--
	s.queue[s.count] = speechRequest{}
}

func (s *speechScheduler) start(r speechRequest) {
	s.active = r
	s.phase = 0
	s.starts++
	if r.exclusive != 0 {
		s.eligible[r.exclusive-1] = s.clock + wingmanCooldown
	}
}

func (s *speechScheduler) offer(r speechRequest) {
	if len(r.clip.pcm) == 0 {
		return
	}
	if r.exclusive != 0 && s.clock < s.eligible[r.exclusive-1] {
		return
	}
	r.requested = s.clock
	for i := 0; i < s.count; {
		q := s.queue[i]
		switch {
		case s.clock-q.requested >= pendingLifetime:
			s.remove(i)
		case q.key == r.key:
			return
		case r.direction != noBearing && r.direction == q.direction:
			s.remove(i)
		default:
			i++
		}
	}
	if len(s.active.clip.pcm) == 0 && s.count == 0 {
		s.start(r)
		return
	}
	if len(s.active.clip.pcm) != 0 && s.active.key == r.key {
		return
	}
	// Incoming directions share a spoken prefix. Finish the active warning so
	// its direction is audible; only the latest pending threat bearing matters.
	// Target acquisition retains its immediate correction.
	urgent := r.priority >= warningPriority && r.priority > s.active.priority
	changedTarget := r.direction == targetBearing && s.active.direction == targetBearing
	remaining := uint64(0)
	if len(s.active.clip.pcm) > 0 {
		remaining = uint64(len(s.active.clip.pcm))*s.active.clip.scale - s.phase
	}
	if (urgent || changedTarget) && remaining > finishGrace*s.active.clip.step {
		s.start(r)
		return
	}

	i := 0
	for i < s.count && s.queue[i].priority >= r.priority {
		i++
	}
	if i == len(s.queue) {
		return
	}
	if s.count < len(s.queue) {
		s.count++
	}
	copy(s.queue[i+1:s.count], s.queue[i:s.count-1])
	s.queue[i] = r
}

func (s *speechScheduler) sample() float64 {
	if len(s.active.clip.pcm) == 0 {
		for s.count > 0 {
			r := s.queue[0]
			s.remove(0)
			if s.clock-r.requested < pendingLifetime {
				s.start(r)
				break
			}
		}
	}
	s.clock++
	s.mappedFrame = s.active.amiga
	c := s.active.clip
	if len(c.pcm) == 0 {
		return 0
	}
	v := c.pcm[s.phase/c.scale]
	s.phase += c.step
	if s.phase >= uint64(len(c.pcm))*c.scale {
		s.active = speechRequest{}
	}
	return float64(v)
}
