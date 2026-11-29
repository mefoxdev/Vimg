// Package input turns raw touches into what the editor understands: a single
// pointer (like the mouse) and a two-finger pan / zoom gesture. It has no
// Ebitengine dependency: the caller feeds the touch points of each frame, so
// the rules are tested without a window.
//
// Rules:
//   - One finger that starts on the canvas is a pointer that is down at once
//     (drawing starts at the touch).
//   - One finger that starts elsewhere (buttons, lists, panels) is a tap if it
//     stays within Slop pixels: the click is delivered when the finger lifts.
//     If it moves farther it scrolls what is under it and never clicks.
//   - A second finger turns the gesture into a pan / zoom of the canvas. A
//     stroke that the first finger had begun is cancelled (Cancel is set once).
//     The gesture is driven by one pair of fingers (by ID; a third finger is
//     ignored). When a finger of the pair lifts, the gesture is locked: the
//     remaining finger neither pans nor draws, and the view stays as it is
//     until all fingers are up or a new pair forms (the survivor and another
//     finger). A new pair takes over without any jump: the reference points
//     are recomputed from the current positions and the pinch scale carries on.
package input

import (
	"image"
	"math"
)

// Touch is one finger at one frame.
type Touch struct {
	ID  int
	Pos image.Point
}

// Slop is how far (in logical pixels, about dp) a finger may move and still be
// a tap. A real fingertip wobbles by several millimetres while it taps, so this
// is generous (16 is about 14 dp, 2 mm shy of a centimetre on a phone); a
// smaller value made taps turn into scrolls and "not register".
const Slop = 16

// Output is the result of one frame.
type Output struct {
	// Pointer: the single-finger pointer. Pos is only meaningful while Active
	// or on the frame it ends.
	Active   bool // a pointer is present this frame (Down or the tap/release frame)
	Pos      image.Point
	Down     bool // pressed (the left button of a mouse)
	Pressed  bool // went down this frame
	Released bool // went up this frame

	// Origin is where the current one-finger gesture that started outside the
	// canvas began (valid while OnUI); Begin is true on its first frame. A
	// scrolling region belongs to the touch whose Origin lies in it, for the
	// whole touch, wherever the finger goes.
	OnUI   bool
	Begin  bool
	Origin image.Point

	// Scroll is the finger movement that scrolls panels this frame (positive
	// follows the finger: drag down = positive Y).
	Scroll image.Point

	// Multi gesture.
	Multi       bool
	Cancel      bool // the gesture just became multi-touch: abandon the stroke
	Start       bool // first frame of the multi-touch gesture
	Center      image.Point
	Pan         image.Point // movement of the centre since the last frame
	Dist0, Dist float64     // finger distance at the start and now
}

// Scale is the pinch ratio since the start of the gesture (1 without a pinch).
func (o Output) Scale() float64 {
	if !o.Multi || o.Dist0 < 1 {
		return 1
	}
	return o.Dist / o.Dist0
}

type mode int

const (
	idle mode = iota
	onCanvas
	onUI
	multi
)

// Tracker keeps the state between frames.
type Tracker struct {
	mode    mode
	id      int
	start   image.Point
	last    image.Point
	moved   bool
	tapPend bool // a UI tap waits to be delivered as a release frame
	tapPos  image.Point

	// two-finger gesture: the pair that drives it, and the last values (kept
	// so that a broken pair holds the view still and a new pair continues
	// from them without a jump)
	ids        [2]int
	prevCenter image.Point
	dist0      float64
	lastDist   float64
}

// Update processes the touches of this frame. onCanvas says whether a point
// belongs to the canvas (where touches draw at once).
func (t *Tracker) Update(ts []Touch, onCanvasAt func(image.Point) bool) Output {
	var o Output
	// a tap that was recognised last frame: deliver the release. Touches of
	// this frame are looked at next frame.
	if t.tapPend {
		t.tapPend = false
		o.Active, o.Pos, o.Down, o.Released = true, t.tapPos, true, true
		return o
	}
	switch {
	case len(ts) == 0:
		switch t.mode {
		case onCanvas:
			o.Active, o.Pos, o.Released = true, t.last, true
		case onUI:
			if !t.moved {
				// tap: press now, release next frame
				o.Active, o.Pos, o.Down, o.Pressed = true, t.last, true, true
				t.tapPend, t.tapPos = true, t.last
			}
		}
		t.mode = idle
		t.moved = false
		return o
	case len(ts) >= 2 || t.mode == multi:
		return t.multiFrame(ts)
	}
	// exactly one finger
	f := ts[0]
	switch t.mode {
	case idle:
		t.id, t.start, t.last, t.moved = f.ID, f.Pos, f.Pos, false
		if onCanvasAt != nil && onCanvasAt(f.Pos) {
			t.mode = onCanvas
			o.Active, o.Pos, o.Down, o.Pressed = true, f.Pos, true, true
		} else {
			t.mode = onUI
			o.Active, o.Pos = true, f.Pos // hover only
			o.OnUI, o.Begin, o.Origin = true, true, f.Pos
		}
	case onCanvas:
		t.last = f.Pos
		o.Active, o.Pos, o.Down = true, f.Pos, true
	case onUI:
		if !t.moved && dist(f.Pos, t.start) > Slop {
			t.moved = true
		}
		if t.moved {
			o.Scroll = f.Pos.Sub(t.last)
		}
		t.last = f.Pos
		o.Active, o.Pos = true, f.Pos
		o.OnUI, o.Origin = true, t.start
	}
	return o
}

func dist(a, b image.Point) float64 {
	dx, dy := float64(a.X-b.X), float64(a.Y-b.Y)
	return math.Sqrt(dx*dx + dy*dy)
}

// ZoomFor maps a pinch to a zoom: base is the zoom when the gesture started
// and scale the finger distance ratio. The result is continuous (not
// rounded), limited to lo..hi.
func ZoomFor(base, scale, lo, hi float64) float64 {
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return min(max(base, lo), hi)
	}
	return min(max(base*scale, lo), hi)
}

// multiFrame handles a frame of the two-finger gesture (or of its remains).
func (t *Tracker) multiFrame(ts []Touch) Output {
	var o Output
	if len(ts) == 0 {
		t.mode, t.moved = idle, false
		return o
	}
	find := func(id int) (Touch, bool) {
		for _, f := range ts {
			if f.ID == id {
				return f, true
			}
		}
		return Touch{}, false
	}
	var a, b Touch
	var okA, okB bool
	first := t.mode != multi
	if first {
		// the finger that was already down (if any) plus the first other one
		if t.mode == onCanvas || t.mode == onUI {
			a, okA = find(t.id)
		}
		for _, f := range ts {
			if okA && f.ID == a.ID {
				continue
			}
			if !okA {
				a, okA = f, true
			} else {
				b, okB = f, true
				break
			}
		}
		o.Cancel = t.mode == onCanvas
		o.Start = true
		t.mode = multi
		center := a.Pos.Add(b.Pos).Div(2)
		t.dist0 = max(dist(a.Pos, b.Pos), 1)
		t.lastDist = dist(a.Pos, b.Pos)
		t.prevCenter = center
		t.ids = [2]int{a.ID, b.ID}
		o.Multi, o.Center, o.Dist0, o.Dist = true, center, t.dist0, t.lastDist
		return o
	}
	a, okA = find(t.ids[0])
	b, okB = find(t.ids[1])
	if !(okA && okB) {
		// The pair is incomplete. A survivor plus another finger make a new
		// pair; otherwise the gesture is locked.
		var s0 Touch
		var have bool
		if okA {
			s0, have = a, true
		} else if okB {
			s0, have = b, true
		}
		var other Touch
		var haveOther bool
		for _, f := range ts {
			if have && f.ID == s0.ID {
				continue
			}
			if !have {
				s0, have = f, true
				continue
			}
			other, haveOther = f, true
			break
		}
		if !(have && haveOther) {
			o.Multi, o.Center, o.Dist0, o.Dist = true, t.prevCenter, t.dist0, t.lastDist
			return o
		}
		// new pair: keep the scale and the centre as they are now
		scale := t.lastDist / t.dist0
		a, b = s0, other
		t.ids = [2]int{a.ID, b.ID}
		d := dist(a.Pos, b.Pos)
		t.dist0 = max(d/max(scale, 1e-6), 1)
		t.lastDist = d
		t.prevCenter = a.Pos.Add(b.Pos).Div(2)
		o.Multi, o.Center, o.Dist0, o.Dist = true, t.prevCenter, t.dist0, d
		return o
	}
	center := a.Pos.Add(b.Pos).Div(2)
	d := dist(a.Pos, b.Pos)
	o.Multi, o.Center, o.Dist0, o.Dist = true, center, t.dist0, d
	o.Pan = center.Sub(t.prevCenter)
	t.prevCenter, t.lastDist = center, d
	return o
}
