package editor

import (
	"bytes"
	"testing"
)

func TestAlignContentAndSelection(t *testing.T) {
	// 5x3 canvas, one black pixel at (0,0)
	e := newEd(t, 5, 3)
	pixels(e, 0, 0)[0] = cBlack
	if _, err := e.Align(0, 0, nil, AlignCenter, AlignCenter); err != nil {
		t.Fatal(err)
	}
	if pixels(e, 0, 0)[1*5+2] != cBlack || e.Hist.Len() != 1 {
		t.Fatalf("center: %v", pixels(e, 0, 0))
	}
	e.Align(0, 0, nil, AlignMax, AlignMax)
	if pixels(e, 0, 0)[2*5+4] != cBlack {
		t.Fatalf("bottom right: %v", pixels(e, 0, 0))
	}
	e.Align(0, 0, nil, AlignMin, AlignKeep)
	if pixels(e, 0, 0)[2*5+0] != cBlack {
		t.Fatalf("left: %v", pixels(e, 0, 0))
	}
	e.Undo()
	e.Undo()
	e.Undo()
	if pixels(e, 0, 0)[0] != cBlack {
		t.Fatal("undo")
	}

	// with a selection: the selected 2x1 block goes to the middle, the rest stays
	e = newEd(t, 6, 1)
	copy(pixels(e, 0, 0), []byte{cBlack, cWhite, 0, 0, 0, cRed})
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 1, 0)
	moved, err := e.Align(0, 0, sel, AlignCenter, AlignKeep)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pixels(e, 0, 0), []byte{0, 0, cBlack, cWhite, 0, cRed}) {
		t.Fatalf("%v", pixels(e, 0, 0))
	}
	if x0, _, x1, _, _ := moved.Bounds(); x0 != 2 || x1 != 3 {
		t.Fatal("selection follows")
	}
}

func TestAlignEmptyLayerAndNudge(t *testing.T) {
	e := newEd(t, 3, 3)
	if _, err := e.Align(0, 0, nil, AlignCenter, AlignCenter); err != nil || e.Hist.Len() != 0 {
		t.Fatal("empty layer: no change")
	}
	pixels(e, 0, 0)[4] = cRed
	e.Nudge(0, 0, nil, 1, -1)
	if pixels(e, 0, 0)[2] != cRed {
		t.Fatalf("%v", pixels(e, 0, 0))
	}
}

func TestAutocropAndInvert(t *testing.T) {
	e := newEd(t, 6, 6)
	e.AddLayer(0, 1, "B")
	pixels(e, 0, 0)[1*6+1] = cBlack
	pixels(e, 0, 1)[3*6+4] = cRed
	ok, err := e.Autocrop()
	if err != nil || !ok || e.Doc.W != 4 || e.Doc.H != 3 {
		t.Fatalf("%v %v %dx%d", ok, err, e.Doc.W, e.Doc.H)
	}
	if ok, _ := e.Autocrop(); ok {
		t.Fatal("already tight")
	}
	e.Undo()
	if e.Doc.W != 6 {
		t.Fatal("undo")
	}
	blank := newEd(t, 3, 3)
	if ok, _ := blank.Autocrop(); ok {
		t.Fatal("nothing visible")
	}

	s := SelectAll(e.Doc, 0, 0)
	if s.Invert() != nil {
		t.Fatal("inverting everything leaves nothing")
	}
	s = SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 0, 0)
	if inv := s.Invert(); inv.Count() != e.Doc.PixelCount()-1 || inv.Contains(0) {
		t.Fatal("invert")
	}
}
