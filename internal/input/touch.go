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
//     The gesture lasts until every finger is up, so lifting one finger of two
//     does not start drawing with the other.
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

// Slop is how far (in pixels) a finger may move and still be a tap.
const Slop = 10

// Output is the result of one frame.
type Output struct {
	// Pointer: the single-finger pointer. Pos is only meaningful while Active
	// or on the frame it ends.
	Active   bool // a pointer is present this frame (Down or the tap/release frame)
	Pos      image.Point
	Down     bool // pressed (the left button of a mouse)
	Pressed  bool // went down this frame
	Released bool // went up this frame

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

	prevCenter image.Point
	dist0      float64
	ids        [2]int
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
	case len(ts) >= 2:
		a, b := ts[0], ts[1]
		center := a.Pos.Add(b.Pos).Div(2)
		dist := dist(a.Pos, b.Pos)
		if t.mode != multi {
			o.Cancel = t.mode == onCanvas
			o.Start = true
			t.mode = multi
			t.dist0 = max(dist, 1)
			t.prevCenter = center
		}
		o.Multi, o.Center, o.Dist0, o.Dist = true, center, t.dist0, dist
		o.Pan = center.Sub(t.prevCenter)
		t.prevCenter = center
		return o
	}
	// exactly one finger
	f := ts[0]
	switch t.mode {
	case multi:
		// fingers are being lifted: stay quiet until all are up
		o.Multi = true
		return o
	case idle:
		t.id, t.start, t.last, t.moved = f.ID, f.Pos, f.Pos, false
		if onCanvasAt != nil && onCanvasAt(f.Pos) {
			t.mode = onCanvas
			o.Active, o.Pos, o.Down, o.Pressed = true, f.Pos, true, true
		} else {
			t.mode = onUI
			o.Active, o.Pos = true, f.Pos // hover only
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
	}
	return o
}

func dist(a, b image.Point) float64 {
	dx, dy := float64(a.X-b.X), float64(a.Y-b.Y)
	return math.Sqrt(dx*dx + dy*dy)
}

// ZoomFor maps a pinch to an integer zoom: base is the zoom when the gesture
// started and scale the finger distance ratio. Pixel art zooms in whole steps.
func ZoomFor(base int, scale float64, lo, hi int) int {
	if scale <= 0 {
		return min(max(base, lo), hi)
	}
	z := int(float64(base)*scale + 0.5)
	return min(max(z, lo), hi)
}
