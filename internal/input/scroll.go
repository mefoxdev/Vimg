package input

import "math"

// Kinetic scrolling of one axis, in pure functions and a small state struct
// (no window, no clock: the caller passes the frame time dt and a running
// clock now, both in seconds).
//
//   - While the finger drags, the content moves by gain*finger movement. The
//     gain grows smoothly with the finger speed: Gain.
//   - The content movement of the last FlingWindow seconds gives the release
//     speed (Velocity); after the release the content coasts and the speed
//     decays exponentially (Decay) until it falls below FlingMinSpeed. The
//     edges of the content stop it at once.
//   - A new touch stops the coasting (Stop reports whether it was moving, so
//     the tap that stopped it can be ignored).
const (
	// AccelRefSpeed is the finger speed (px/s) at which the gain has grown by
	// one step of Base (gain = Base * (1 + min(speed/AccelRefSpeed, Accel))).
	AccelRefSpeed = 1500.0
	// FlingWindow is how much of the end of the drag decides the release speed.
	FlingWindow = 0.09
	// FlingFriction is the factor the speed is multiplied by in 1/60 s.
	FlingFriction = 0.95
	// FlingMinSpeed (px/s): coasting below it stops.
	FlingMinSpeed = 30.0
	// FlingMaxSpeed (px/s) limits the release speed.
	FlingMaxSpeed = 9000.0
	// speedSmooth is the weight of the newest frame in the finger speed.
	speedSmooth = 0.5
	// histKeep is how long the drag history is kept (seconds).
	histKeep = 0.25
)

// ScrollParams tune one scrolling region.
type ScrollParams struct {
	Base  float64 // content px per finger px at low speed
	Accel float64 // largest extra multiple (0: no acceleration)
}

// Gain is the content movement per finger movement at a finger speed (px/s).
func Gain(p ScrollParams, speed float64) float64 {
	if speed < 0 || math.IsNaN(speed) {
		speed = 0
	}
	return p.Base * (1 + min(speed/AccelRefSpeed, p.Accel))
}

// Decay is the speed after dt seconds of coasting.
func Decay(v, dt float64) float64 {
	return v * math.Pow(FlingFriction, dt*60)
}

// Sample is the content movement D that happened during a frame of length Dt
// ending at time T.
type Sample struct{ T, Dt, D float64 }

// Velocity is the content speed (px/s) over the samples of the last window
// seconds before now; 0 when the finger had stopped.
func Velocity(h []Sample, now, window float64) float64 {
	var sum float64
	first := math.Inf(1)
	for _, s := range h {
		if s.T < now-window {
			continue
		}
		sum += s.D
		first = min(first, s.T-s.Dt)
	}
	if math.IsInf(first, 1) {
		return 0
	}
	span := max(now-first, 1.0/120)
	return sum / span
}

// Scroller is the state of one scrolled axis. Off is the offset into the
// content, 0..max.
type Scroller struct {
	Off      float64
	vel      float64
	speed    float64
	hist     []Sample
	dragging bool
}

func clamp(v, hi float64) float64 { return min(max(v, 0), max(hi, 0)) }

// Moving reports whether the content is coasting.
func (s *Scroller) Moving() bool { return s.vel != 0 }

// Dragging reports whether a finger drag is in progress.
func (s *Scroller) Dragging() bool { return s.dragging }

// Stop ends any drag and coasting and reports whether the content was coasting.
func (s *Scroller) Stop() bool {
	was := s.vel != 0
	s.vel, s.speed, s.hist, s.dragging = 0, 0, nil, false
	return was
}

// Set jumps to an offset (for example to bring an item into view) and stops
// the coasting, so that the two never fight.
func (s *Scroller) Set(off, max float64) {
	s.Stop()
	s.Off = clamp(off, max)
}

// Clamp keeps the offset in 0..max (the content or the view changed); touching
// an edge stops the coasting.
func (s *Scroller) Clamp(max float64) {
	if c := clamp(s.Off, max); c != s.Off {
		s.Off, s.vel = c, 0
	}
}

// Drag moves the content for a finger movement d (positive: towards larger
// coordinates; the content follows the finger, so Off decreases).
func (s *Scroller) Drag(d, dt, now, max float64, p ScrollParams) {
	if dt <= 0 {
		dt = 1.0 / 60
	}
	s.vel = 0
	sp := math.Abs(d) / dt
	if !s.dragging {
		s.speed = sp
	} else {
		s.speed = speedSmooth*sp + (1-speedSmooth)*s.speed
	}
	s.dragging = true
	next := clamp(s.Off-d*Gain(p, s.speed), max)
	s.hist = append(s.hist, Sample{T: now, Dt: dt, D: next - s.Off})
	for len(s.hist) > 0 && s.hist[0].T < now-histKeep {
		s.hist = s.hist[1:]
	}
	s.Off = next // an edge just stops: nothing is passed on
}

// Release ends the drag; the content coasts with the speed of its last moments.
func (s *Scroller) Release(now float64) {
	if !s.dragging {
		return
	}
	v := Velocity(s.hist, now, FlingWindow)
	v = min(max(v, -FlingMaxSpeed), FlingMaxSpeed)
	if math.Abs(v) < FlingMinSpeed {
		v = 0
	}
	s.vel, s.hist, s.dragging, s.speed = v, nil, false, 0
}

// Tick advances the coasting by dt seconds.
func (s *Scroller) Tick(dt, max float64) {
	if s.vel == 0 {
		return
	}
	next := s.Off + s.vel*dt
	if next <= 0 || next >= max {
		s.Off, s.vel = clamp(next, max), 0
		return
	}
	s.Off = next
	if s.vel = Decay(s.vel, dt); math.Abs(s.vel) < FlingMinSpeed {
		s.vel = 0
	}
}

// Nudge moves the content by px (a mouse wheel) and stops the coasting.
func (s *Scroller) Nudge(px, max float64) {
	s.Stop()
	s.Off = clamp(s.Off+px, max)
}
