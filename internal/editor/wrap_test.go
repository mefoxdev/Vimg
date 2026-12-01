package editor

import "testing"

func TestStrokeWrapPixelsAndLine(t *testing.T) {
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetWrap(true)
		s.Set(-1, -1, cRed)
		s.Set(9, 8, cRed)
	})
	if at(e, 7, 7) != cRed || at(e, 1, 0) != cRed {
		t.Fatal("Set did not wrap")
	}
	// without wrap the same writes are ignored
	e2 := newEd(t, 8, 8)
	draw(t, e2, func(s *Stroke) { s.Set(-1, -1, cRed); s.Set(9, 8, cRed) })
	if count(e2, cRed) != 0 {
		t.Fatal("pixels outside the canvas were written without wrap")
	}
	// a line leaving the right edge comes back on the left
	e3 := newEd(t, 8, 8)
	draw(t, e3, func(s *Stroke) { s.SetWrap(true); s.Line(5, 3, 10, 3, cRed) })
	for _, x := range []int{5, 6, 7, 0, 1, 2} {
		if at(e3, x, 3) != cRed {
			t.Fatalf("x %d not drawn", x)
		}
	}
	if count(e3, cRed) != 6 {
		t.Fatalf("%d pixels", count(e3, cRed))
	}
}

func TestStrokeWrapBrushAndSelection(t *testing.T) {
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.SetBrush(Brush{Size: 3}); s.SetWrap(true); s.Freehand(0, 0, cRed) })
	if count(e, cRed) != 9 || at(e, 7, 7) != cRed || at(e, 1, 1) != cRed || at(e, 7, 1) != cRed {
		t.Fatalf("wrapped brush: %d pixels", count(e, cRed))
	}
	// the selection mask still limits wrapped pixels
	e = newEd(t, 8, 8)
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 3, 3)
	drawOn(t, e, 0, 0, sel, func(s *Stroke) { s.SetWrap(true); s.Set(-1, 0, cRed); s.Set(8, 0, cRed) })
	if at(e, 7, 0) == cRed || at(e, 0, 0) != cRed {
		t.Fatal("selection mask ignored by a wrapped pixel")
	}
	// undo restores wrapped pixels as well
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.SetWrap(true); s.Line(6, 0, 9, 0, cRed) })
	e.Undo()
	if count(e, cRed) != 0 {
		t.Fatal("undo left wrapped pixels")
	}
}
