package input

import (
	"image"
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
	o := tr.Update([]Touch{tch(1, 20, 215)}, canvas) // 15 px: beyond the slop
	if o.Scroll != pt(0, 15) {
		t.Fatalf("first scroll step %+v", o)
	}
	o = tr.Update([]Touch{tch(1, 20, 230)}, canvas)
	if o.Scroll != pt(0, 15) {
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
		base  int
		scale float64
		want  int
	}{{8, 1, 8}, {8, 1.5, 12}, {8, 0.5, 4}, {8, 0.01, 1}, {8, 100, 64}, {3, 1.2, 4}, {3, 0, 3}, {1, 0.4, 1}}
	for _, c := range cases {
		if got := ZoomFor(c.base, c.scale, 1, 64); got != c.want {
			t.Errorf("ZoomFor(%d, %v) = %d, want %d", c.base, c.scale, got, c.want)
		}
	}
}
