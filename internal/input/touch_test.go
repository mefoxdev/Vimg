package input

import (
	"image"
	"math"
	"testing"
)

func pt(x, y int) image.Point { return image.Pt(x, y) }

func tch(id, x, y int) Touch { return Touch{ID: id, Pos: pt(x, y)} }

// canvas is the square (100,100)-(300,300).
func canvas(p image.Point) bool { return p.In(image.Rect(100, 100, 300, 300)) }

func TestCanvasTouchDrawsAtOnce(t *testing.T) {
	var tr Tracker
	o := tr.Update([]Touch{tch(1, 150, 150)}, canvas)
	if !o.Pressed || !o.Down || o.Pos != pt(150, 150) || o.Multi {
		t.Fatalf("first frame %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 160, 155)}, canvas)
	if o.Pressed || !o.Down || o.Released || o.Pos != pt(160, 155) {
		t.Fatalf("move %+v", o)
	}
	o = tr.Update(nil, canvas)
	if !o.Released || o.Down || o.Pos != pt(160, 155) {
		t.Fatalf("lift %+v", o)
	}
	if o = tr.Update(nil, canvas); o.Active {
		t.Fatalf("nothing after the release %+v", o)
	}
}

func TestUITapClicksOnLift(t *testing.T) {
	var tr Tracker
	o := tr.Update([]Touch{tch(1, 20, 20)}, canvas)
	if o.Pressed || o.Down || !o.Active || o.Pos != pt(20, 20) {
		t.Fatalf("a UI touch only hovers at first: %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 23, 22)}, canvas) // within the slop
	if o.Pressed || o.Scroll != (image.Point{}) {
		t.Fatalf("small wobble %+v", o)
	}
	o = tr.Update(nil, canvas)
	if !o.Pressed || !o.Down || o.Pos != pt(23, 22) {
		t.Fatalf("tap press %+v", o)
	}
	o = tr.Update(nil, canvas)
	if !o.Released || !o.Down || o.Pressed {
		t.Fatalf("tap release %+v", o)
	}
	if o = tr.Update(nil, canvas); o.Active || o.Pressed || o.Released {
		t.Fatalf("idle after tap %+v", o)
	}
}

func TestUIDragScrollsAndNeverClicks(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 20, 200)}, canvas)
	o := tr.Update([]Touch{tch(1, 20, 225)}, canvas) // 25 px: beyond the slop
	if o.Scroll != pt(0, 25) || !o.OnUI || o.Origin != pt(20, 200) {
		t.Fatalf("first scroll step %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 20, 240)}, canvas)
	if o.Scroll != pt(0, 15) || o.Origin != pt(20, 200) || o.Begin {
		t.Fatalf("scroll %+v", o)
	}
	for i := 0; i < 3; i++ {
		if o = tr.Update(nil, canvas); o.Pressed || o.Released || o.Down {
			t.Fatalf("a drag must not click: %+v", o)
		}
	}
	// the next touch is a fresh gesture
	tr.Update([]Touch{tch(2, 20, 20)}, canvas)
	if o = tr.Update(nil, canvas); !o.Pressed {
		t.Fatalf("tap after a drag %+v", o)
	}
}

func TestSecondFingerCancelsTheStroke(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 150, 150)}, canvas)
	o := tr.Update([]Touch{tch(1, 150, 150), tch(2, 250, 150)}, canvas)
	if !o.Multi || !o.Cancel || !o.Start || o.Down || o.Pressed || o.Dist0 != 100 || o.Scale() != 1 || o.Center != pt(200, 150) {
		t.Fatalf("multi start %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 150, 160), tch(2, 250, 160)}, canvas)
	if !o.Multi || o.Cancel || o.Start || o.Pan != pt(0, 10) || o.Scale() != 1 {
		t.Fatalf("pan %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 100, 160), tch(2, 300, 160)}, canvas)
	if o.Scale() != 2 || o.Pan != (image.Point{}) {
		t.Fatalf("pinch %+v", o)
	}
}

func TestMultiOnUIDoesNotCancel(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 20, 20)}, canvas)
	if o := tr.Update([]Touch{tch(1, 20, 20), tch(2, 40, 20)}, canvas); !o.Multi || o.Cancel {
		t.Fatalf("%+v", o)
	}
}

func TestLiftingOneFingerDoesNotDraw(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 150, 150), tch(2, 250, 150)}, canvas)
	for i := 0; i < 3; i++ {
		o := tr.Update([]Touch{tch(2, 250, 150)}, canvas) // one finger left, on the canvas
		if o.Pressed || o.Down || !o.Multi {
			t.Fatalf("remaining finger must not draw: %+v", o)
		}
	}
	if o := tr.Update(nil, canvas); o.Active || o.Released || o.Multi {
		t.Fatalf("all up %+v", o)
	}
	// after all fingers are up a new touch draws again
	if o := tr.Update([]Touch{tch(3, 150, 150)}, canvas); !o.Pressed {
		t.Fatalf("fresh touch %+v", o)
	}
}

func TestPendingTapDefersTheNextTouch(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 20, 20)}, canvas)
	tr.Update(nil, canvas) // press frame
	// a finger lands on the canvas on the release frame
	o := tr.Update([]Touch{tch(2, 150, 150)}, canvas)
	if !o.Released || o.Pressed {
		t.Fatalf("release first %+v", o)
	}
	if o = tr.Update([]Touch{tch(2, 150, 150)}, canvas); !o.Pressed {
		t.Fatalf("then the new touch starts %+v", o)
	}
}

func TestNilCanvasFunc(t *testing.T) {
	var tr Tracker
	if o := tr.Update([]Touch{tch(1, 5, 5)}, nil); o.Pressed {
		t.Fatal("without a canvas every touch is UI")
	}
}

func TestZoomFor(t *testing.T) {
	cases := []struct {
		base, scale, want float64
	}{{8, 1, 8}, {8, 1.5, 12}, {8, 0.5, 4}, {8, 0.001, 0.25}, {8, 100, 64}, {3, 1.2, 3.5999999999999996}, {3, 0, 3}, {1, 0.4, 0.4}, {3, math.Inf(1), 3}}
	for _, c := range cases {
		if got := ZoomFor(c.base, c.scale, 0.25, 64); got != c.want {
			t.Errorf("ZoomFor(%v, %v) = %v, want %v", c.base, c.scale, got, c.want)
		}
	}
}

// pair starts a two-finger gesture on the canvas and returns the tracker.
func pairStart(t *testing.T) (*Tracker, Output) {
	t.Helper()
	tr := &Tracker{}
	tr.Update([]Touch{tch(1, 150, 200)}, canvas)
	o := tr.Update([]Touch{tch(1, 150, 200), tch(2, 250, 200)}, canvas)
	if !o.Multi || !o.Start || !o.Cancel || o.Center != pt(200, 200) {
		t.Fatalf("start %+v", o)
	}
	return tr, o
}

func TestPartialLiftLocksTheGesture(t *testing.T) {
	tr, _ := pairStart(t)
	o := tr.Update([]Touch{tch(1, 160, 200), tch(2, 260, 200)}, canvas)
	if o.Pan != pt(10, 0) {
		t.Fatalf("pan %+v", o)
	}
	// finger 1 lifts first; finger 2 keeps moving far away
	for _, x := range []int{270, 300, 400, 500} {
		o = tr.Update([]Touch{tch(2, x, 220)}, canvas)
		if !o.Multi || o.Pan != (image.Point{}) || o.Scale() != 1 || o.Down || o.Pressed || o.Active || o.Cancel || o.Start {
			t.Fatalf("locked frame %+v", o)
		}
		if o.Center != pt(210, 200) {
			t.Fatalf("centre must hold: %+v", o)
		}
	}
	o = tr.Update(nil, canvas)
	if o.Released || o.Active || o.Multi {
		t.Fatalf("lifting the survivor must do nothing: %+v", o)
	}
	// and a fresh single touch draws again
	o = tr.Update([]Touch{tch(3, 150, 150)}, canvas)
	if !o.Pressed {
		t.Fatalf("a fresh touch must draw: %+v", o)
	}
}

func TestScaleHeldWhenLocked(t *testing.T) {
	tr, _ := pairStart(t)
	o := tr.Update([]Touch{tch(1, 100, 200), tch(2, 300, 200)}, canvas)
	if o.Scale() != 2 {
		t.Fatalf("scale %v", o.Scale())
	}
	o = tr.Update([]Touch{tch(1, 100, 200)}, canvas)
	if o.Scale() != 2 || o.Pan != (image.Point{}) {
		t.Fatalf("locked scale %+v", o)
	}
}

func TestNewPairContinuesWithoutAJump(t *testing.T) {
	tr, _ := pairStart(t)
	tr.Update([]Touch{tch(1, 100, 200), tch(2, 300, 200)}, canvas) // scale 2
	tr.Update([]Touch{tch(2, 300, 200)}, canvas)                   // locked
	// a new finger joins the survivor far away: no pan, same scale
	o := tr.Update([]Touch{tch(2, 300, 200), tch(3, 300, 280)}, canvas)
	if !o.Multi || o.Pan != (image.Point{}) || o.Scale() != 2 || o.Start {
		t.Fatalf("new pair jumped: %+v", o)
	}
	// from there the pair moves normally
	o = tr.Update([]Touch{tch(2, 305, 200), tch(3, 305, 280)}, canvas)
	if o.Pan != pt(5, 0) || o.Scale() != 2 {
		t.Fatalf("new pair move %+v", o)
	}
	o = tr.Update([]Touch{tch(2, 305, 200), tch(3, 305, 360)}, canvas) // spread x2
	if o.Scale() != 4 {
		t.Fatalf("pinch on the new pair %v", o.Scale())
	}
}

func TestThirdFingerIsIgnoredAndLiftingItDoesNotJump(t *testing.T) {
	tr, _ := pairStart(t)
	o := tr.Update([]Touch{tch(1, 150, 200), tch(2, 250, 200), tch(3, 20, 20)}, canvas)
	if o.Pan != (image.Point{}) || o.Scale() != 1 {
		t.Fatalf("third finger down %+v", o)
	}
	o = tr.Update([]Touch{tch(3, 30, 40), tch(2, 250, 200), tch(1, 150, 200)}, canvas) // order changed
	if o.Pan != (image.Point{}) || o.Scale() != 1 {
		t.Fatalf("reordered %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 155, 200), tch(2, 255, 200)}, canvas) // third lifted
	if o.Pan != pt(5, 0) || o.Scale() != 1 {
		t.Fatalf("third finger up %+v", o)
	}
}

func TestPairChangeWithThreeFingers(t *testing.T) {
	tr, _ := pairStart(t)
	tr.Update([]Touch{tch(1, 150, 200), tch(2, 250, 200), tch(3, 200, 300)}, canvas)
	// finger 1 lifts, 2 and 3 remain: they become the pair, no jump
	o := tr.Update([]Touch{tch(2, 250, 200), tch(3, 200, 300)}, canvas)
	if o.Pan != (image.Point{}) || o.Scale() != 1 || o.Cancel {
		t.Fatalf("pair change %+v", o)
	}
	o = tr.Update([]Touch{tch(2, 260, 210), tch(3, 210, 310)}, canvas)
	if o.Pan != pt(10, 10) || o.Scale() != 1 {
		t.Fatalf("after the change %+v", o)
	}
}

func TestFingersSwapOrderDoesNotMove(t *testing.T) {
	tr, _ := pairStart(t)
	o := tr.Update([]Touch{tch(2, 250, 200), tch(1, 150, 200)}, canvas)
	if o.Pan != (image.Point{}) || o.Scale() != 1 {
		t.Fatalf("%+v", o)
	}
}

func TestQuickSecondTapLeavesNoStroke(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 150, 200)}, canvas)
	// a second finger touches for a single frame
	o := tr.Update([]Touch{tch(1, 152, 200), tch(2, 250, 200)}, canvas)
	if !o.Cancel {
		t.Fatalf("%+v", o)
	}
	o = tr.Update([]Touch{tch(1, 160, 200)}, canvas)
	if o.Down || o.Pressed || o.Pan != (image.Point{}) || !o.Multi {
		t.Fatalf("first finger must stay quiet: %+v", o)
	}
	o = tr.Update(nil, canvas)
	if o.Released || o.Active {
		t.Fatalf("%+v", o)
	}
}

func TestTwoFingersOnUIThenLiftingOneStaysQuiet(t *testing.T) {
	var tr Tracker
	tr.Update([]Touch{tch(1, 20, 20)}, canvas)
	o := tr.Update([]Touch{tch(1, 20, 20), tch(2, 40, 20)}, canvas)
	if !o.Multi || o.Cancel {
		t.Fatalf("%+v", o)
	}
	o = tr.Update([]Touch{tch(2, 40, 90)}, canvas)
	if o.Scroll != (image.Point{}) || o.Pressed || o.Down {
		t.Fatalf("%+v", o)
	}
	tr.Update(nil, canvas)
	if o = tr.Update(nil, canvas); o.Pressed || o.Active {
		t.Fatalf("no tap after a gesture: %+v", o)
	}
}
