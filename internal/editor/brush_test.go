package editor

import "testing"

func count(e *Editor, c byte) int {
	n := 0
	for _, p := range pixels(e, 0, 0) {
		if p == c {
			n++
		}
	}
	return n
}

func at(e *Editor, x, y int) byte { return pixels(e, 0, 0)[y*e.Doc.W+x] }

func TestBrushSquareAndRoundShapes(t *testing.T) {
	for _, tc := range []struct {
		size  int
		round bool
		want  int
	}{{1, false, 1}, {2, false, 4}, {3, false, 9}, {16, false, 256}, {3, true, 5}, {5, true, 21}, {1, true, 1}} {
		e := newEd(t, 40, 40)
		draw(t, e, func(s *Stroke) {
			s.SetBrush(Brush{Size: tc.size, Round: tc.round})
			s.Freehand(20, 20, cRed)
		})
		if n := count(e, cRed); n != tc.want {
			t.Errorf("size %d round %v: %d pixels, want %d", tc.size, tc.round, n, tc.want)
		}
	}
	// size is clamped
	if (Brush{Size: 99}).Normalized().Size != MaxBrush || (Brush{Size: -3}).Normalized().Size != 1 {
		t.Fatal("size not clamped")
	}
	// the 3x3 brush is centered on the point
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.SetBrush(Brush{Size: 3}); s.Freehand(4, 4, cRed) })
	if at(e, 3, 3) != cRed || at(e, 5, 5) != cRed || at(e, 2, 4) == cRed || at(e, 6, 4) == cRed {
		t.Fatal("3x3 brush not centered")
	}
}

func TestBrushLineAndOutlineThickness(t *testing.T) {
	e := newEd(t, 16, 16)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 3})
		s.Line(2, 8, 12, 8, cRed)
	})
	// 11 points + 2 for the brush = 13 wide, 3 rows
	if n := count(e, cRed); n != 39 {
		t.Fatalf("thick line has %d pixels, want 39", n)
	}
	e = newEd(t, 16, 16)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 2})
		s.Shape(ShapeRect, false, 3, 3, 12, 12, cRed)
	})
	if at(e, 3, 3) != cRed || at(e, 3, 4) != cRed || at(e, 4, 4) != cRed || at(e, 8, 8) == cRed {
		t.Fatal("thick rectangle outline")
	}
	// filled shapes ignore the brush size
	e = newEd(t, 16, 16)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 5})
		s.Shape(ShapeRect, true, 4, 4, 7, 7, cRed)
	})
	if count(e, cRed) != 16 {
		t.Fatalf("filled rect with a big brush: %d pixels", count(e, cRed))
	}
}

func TestBrushRespectsSelection(t *testing.T) {
	e := newEd(t, 16, 16)
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 4, 4, 8, 8)
	drawOn(t, e, 0, 0, sel, func(s *Stroke) {
		s.SetBrush(Brush{Size: 7, Sym: SymBoth})
		s.Freehand(4, 4, cRed)
		s.Shape(ShapeLine, false, 0, 0, 15, 15, cRed)
	})
	for i, p := range pixels(e, 0, 0) {
		if p == cRed && !sel.Contains(i) {
			t.Fatalf("pixel %d written outside the selection", i)
		}
	}
	if count(e, cRed) == 0 {
		t.Fatal("nothing drawn inside the selection")
	}
}

func TestBrushOneUndoStepAndCancel(t *testing.T) {
	e := newEd(t, 16, 16)
	before := append([]byte(nil), pixels(e, 0, 0)...)
	s, _ := e.BeginStroke(0, 0, nil)
	s.SetBrush(Brush{Size: 4, Round: true, Sym: SymV, Perfect: true})
	for i := 0; i < 12; i++ {
		s.Freehand(i, i/2, cRed)
	}
	s.Shape(ShapeRect, true, 1, 1, 5, 5, cRed)
	if !s.Commit() || e.Hist.Len() != 1 {
		t.Fatalf("history %d, want 1", e.Hist.Len())
	}
	if !e.Undo() || string(pixels(e, 0, 0)) != string(before) {
		t.Fatal("undo did not restore the layer")
	}
	// cancel puts everything back, also the mirrored pixels
	s, _ = e.BeginStroke(0, 0, nil)
	s.SetBrush(Brush{Size: 3, Sym: SymBoth})
	s.Freehand(2, 3, cRed)
	s.Freehand(9, 6, cRed)
	e.CancelStroke()
	if string(pixels(e, 0, 0)) != string(before) || e.Hist.Len() != 0 {
		t.Fatal("cancel left pixels behind")
	}
}

func TestPixelPerfectRemovesCorners(t *testing.T) {
	// an L-shaped path (0,0) (1,0) (1,1): the corner (1,0) goes
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 1, Perfect: true})
		s.Freehand(0, 0, cRed)
		s.Freehand(1, 0, cRed)
		s.Freehand(1, 1, cRed)
	})
	if at(e, 1, 0) == cRed || at(e, 0, 0) != cRed || at(e, 1, 1) != cRed || count(e, cRed) != 2 {
		t.Fatalf("corner not removed, %d pixels", count(e, cRed))
	}
	// without the option the corner stays
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 1})
		s.Freehand(0, 0, cRed)
		s.Freehand(1, 0, cRed)
		s.Freehand(1, 1, cRed)
	})
	if count(e, cRed) != 3 {
		t.Fatal("plain freehand must keep every pixel")
	}
	// a staircase drawn pixel by pixel becomes a clean diagonal
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 1, Perfect: true})
		for i := 0; i < 6; i++ {
			s.Freehand(i, i, cRed)
			s.Freehand(i+1, i, cRed)
		}
		s.Freehand(6, 6, cRed)
	})
	for i := 0; i < 7; i++ {
		if at(e, i, i) != cRed {
			t.Fatalf("diagonal pixel %d missing", i)
		}
	}
	if count(e, cRed) != 7 {
		t.Fatalf("staircase left %d pixels, want 7", count(e, cRed))
	}
	// the option does not apply to bigger brushes
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 2, Perfect: true})
		s.Freehand(1, 1, cRed)
		s.Freehand(2, 1, cRed)
		s.Freehand(2, 2, cRed)
	})
	if at(e, 2, 1) != cRed {
		t.Fatal("pixel-perfect must be off for size 2")
	}
}

func TestPixelPerfectKeepsOldPixelsAndRevisits(t *testing.T) {
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.Set(1, 0, cBlack) })
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 1, Perfect: true})
		s.Freehand(0, 0, cRed)
		s.Freehand(1, 0, cRed) // overwrites black
		s.Freehand(1, 1, cRed) // the corner goes: black comes back
	})
	if at(e, 1, 0) != cBlack {
		t.Fatal("the removed corner must get its old color back")
	}
	// the corner pixel is kept when an earlier point painted it too
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 1, Perfect: true})
		s.Freehand(1, 0, cRed)
		s.Freehand(2, 0, cRed)
		s.Freehand(2, 1, cRed) // (2,0) corner of (1,0)-(2,0)-(2,1): removed
		s.Freehand(1, 1, cRed)
		s.Freehand(1, 0, cRed) // path comes around to the start
	})
	if at(e, 1, 0) != cRed {
		t.Fatal("revisited pixel lost")
	}
}

func TestFreehandBreakDoesNotConnect(t *testing.T) {
	e := newEd(t, 16, 4)
	draw(t, e, func(s *Stroke) {
		s.Freehand(1, 1, cRed)
		s.FreehandBreak()
		s.Freehand(12, 1, cRed)
	})
	if count(e, cRed) != 2 {
		t.Fatalf("a break must not draw the connecting line: %d pixels", count(e, cRed))
	}
}

func TestSymmetry(t *testing.T) {
	cases := []struct {
		sym  Symmetry
		want [][2]int
	}{
		{SymNone, [][2]int{{1, 2}}},
		{SymV, [][2]int{{1, 2}, {6, 2}}},
		{SymH, [][2]int{{1, 2}, {1, 4}}},
		{SymBoth, [][2]int{{1, 2}, {6, 2}, {1, 4}, {6, 4}}},
	}
	for _, c := range cases {
		e := newEd(t, 8, 7)
		draw(t, e, func(s *Stroke) { s.SetBrush(Brush{Sym: c.sym}); s.Freehand(1, 2, cRed) })
		if count(e, cRed) != len(c.want) {
			t.Errorf("%v: %d pixels, want %d", c.sym, count(e, cRed), len(c.want))
		}
		for _, p := range c.want {
			if at(e, p[0], p[1]) != cRed {
				t.Errorf("%v: pixel %v missing", c.sym, p)
			}
		}
	}
	// a point on the axis of an odd canvas is not drawn twice (no diff)
	e := newEd(t, 7, 7)
	draw(t, e, func(s *Stroke) { s.SetBrush(Brush{Sym: SymBoth}); s.Freehand(3, 3, cRed) })
	if count(e, cRed) != 1 {
		t.Fatal("center pixel")
	}
	if Symmetry(0).Next() != SymV || SymV.Next() != SymH || SymH.Next() != SymBoth || SymBoth.Next() != SymNone {
		t.Fatal("symmetry cycle")
	}
}

func TestSymmetryShapesEraserAndBrush(t *testing.T) {
	e := newEd(t, 10, 10)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Size: 2, Sym: SymBoth})
		s.Line(0, 0, 3, 0, cRed)
		s.Shape(ShapeEllipse, true, 2, 2, 4, 4, cBlack)
	})
	// pixelwise mirror symmetry of the whole result
	for y := 0; y < 10; y++ {
		for x := 0; x < 10; x++ {
			if at(e, x, y) != at(e, 9-x, y) || at(e, x, y) != at(e, x, 9-y) {
				t.Fatalf("not symmetric at %d,%d", x, y)
			}
		}
	}
	if count(e, cRed) == 0 || count(e, cBlack) == 0 {
		t.Fatal("nothing drawn")
	}
	// eraser: mirrored writes of the transparent index
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.Shape(ShapeRect, true, 0, 0, 7, 7, cRed) })
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Sym: SymV})
		i, _ := s.EraseIndex()
		s.Freehand(2, 3, i)
	})
	if at(e, 2, 3) != cClear || at(e, 5, 3) != cClear || count(e, cClear) != 2 {
		t.Fatal("mirrored erase")
	}
}

func TestSymmetryMasksMirroredPixels(t *testing.T) {
	e := newEd(t, 8, 8)
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 3, 7) // left half only
	drawOn(t, e, 0, 0, sel, func(s *Stroke) {
		s.SetBrush(Brush{Sym: SymV})
		s.Freehand(1, 1, cRed)
	})
	if count(e, cRed) != 1 || at(e, 1, 1) != cRed {
		t.Fatal("the mirror image outside the selection must not be drawn")
	}
}

func TestDitherFill(t *testing.T) {
	e := newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) { s.ShapeFill(ShapeRect, FillDither, 1, 1, 4, 4, cRed, cBlack) })
	for y := 1; y <= 4; y++ {
		for x := 1; x <= 4; x++ {
			want := byte(cRed)
			if (x+y)%2 == 1 {
				want = cBlack
			}
			if at(e, x, y) != want {
				t.Fatalf("dither at %d,%d = %d, want %d", x, y, at(e, x, y), want)
			}
		}
	}
	if count(e, cRed) != 8 || count(e, cBlack) != 8 {
		t.Fatal("checkerboard counts")
	}
	// ellipse and symmetry: the checkerboard is the same at mirrored pixels
	e = newEd(t, 8, 8)
	draw(t, e, func(s *Stroke) {
		s.SetBrush(Brush{Sym: SymV})
		s.ShapeFill(ShapeEllipse, FillDither, 0, 0, 3, 7, cRed, cBlack)
	})
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if p := at(e, x, y); p != cClear && p != cRed && p != cBlack {
				t.Fatal("unexpected color")
			} else if p != cClear && (p == cRed) != ((x+y)%2 == 0) {
				t.Fatalf("not a checkerboard at %d,%d", x, y)
			}
		}
	}
	// after a dither shape the next solid one is solid again
	draw(t, e, func(s *Stroke) { s.Shape(ShapeRect, true, 0, 0, 1, 1, cRed) })
	if at(e, 0, 1) != cRed || at(e, 1, 0) != cRed {
		t.Fatal("dither state leaked")
	}
	// a missing second color is simply not drawn
	e = newEd(t, 4, 4)
	draw(t, e, func(s *Stroke) { s.ShapeFill(ShapeRect, FillDither, 0, 0, 3, 3, cRed, 250) })
	if count(e, cRed) != 8 {
		t.Fatal("dither with an invalid second color")
	}
}

func TestBrushShapeStillRejectsHugeCoordinates(t *testing.T) {
	e := newEd(t, 8, 8)
	s, _ := e.BeginStroke(0, 0, nil)
	s.SetBrush(Brush{Size: 16, Sym: SymBoth})
	if s.Shape(ShapeRect, false, 0, 0, 1<<30, 1, cRed) == nil {
		t.Fatal("huge coordinates accepted")
	}
	s.Freehand(1<<30, 0, cRed) // ignored
	s.Cancel()
}
