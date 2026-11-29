package ui

import (
	"math"
	"testing"
)

func TestToLogicalFloors(t *testing.T) {
	c := &Context{Scale: 3}
	for _, tc := range [][4]int{{0, 0, 0, 0}, {2, 5, 0, 1}, {3, 6, 1, 2}, {-1, -4, -1, -2}} {
		if x, y := c.ToLogical(tc[0], tc[1]); x != tc[2] || y != tc[3] {
			t.Fatalf("%v -> %d,%d", tc, x, y)
		}
	}
	if x, y := (&Context{}).ToLogical(7, 9); x != 7 || y != 9 {
		t.Fatal("scale 0 means 1")
	}
}

// Text is measured at the size it is drawn at (device pixels) but reported in
// logical pixels: the layout does not change with the scale.
func TestTextWidthIsInLogicalPixels(t *testing.T) {
	c := New()
	w1 := c.TextWidth("Export PNG, 16x16")
	for _, k := range []int{2, 3} {
		c.Scale = k
		if w := c.TextWidth("Export PNG, 16x16"); math.Abs(w-w1) > 0.03*w1 {
			t.Fatalf("scale %d: width %v, at scale 1 %v", k, w, w1)
		}
	}
	c.Scale = 3
	if s := c.FitText("a rather long label for a small button", 60); c.TextWidth(s) > 60 {
		t.Fatalf("FitText overflows: %q", s)
	}
}
