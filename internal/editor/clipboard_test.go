package editor

import (
	"bytes"
	"errors"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

func TestCopyKeepsIndicesAndMask(t *testing.T) {
	e := newEd(t, 4, 3)
	copy(pixels(e, 0, 0), []byte{0, 1, 0, 0, 0, 2, 3, 0, 0, 0, 0, 0})
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 1, 0, 2, 1)
	c, err := Copy(e.Doc, sel)
	if err != nil || c == nil || c.W != 2 || c.H != 2 {
		t.Fatalf("%v %+v", err, c)
	}
	if !bytes.Equal(c.Pix, []byte{1, 0, 2, 3}) {
		t.Fatalf("%v", c.Pix)
	}
	if e.Hist.Len() != 0 {
		t.Fatal("copy is not an edit")
	}
	// a non-rectangular selection: unselected pixels are not part of it
	el := SelectRegion(e.Doc, SelectEllipse, 0, 0, 0, 0, 3, 2)
	c2, _ := Copy(e.Doc, el)
	if c2.Mask[0] {
		t.Fatal("the corner is outside the ellipse")
	}
	if c, err := Copy(e.Doc, &Selection{Frame: 0, Layer: 0, W: 4, H: 3, Mask: make([]bool, 12)}); err != nil || c != nil {
		t.Fatal("empty selection copies nothing")
	}
	if _, err := Copy(e.Doc, nil); err == nil {
		t.Fatal("nil selection")
	}
}

func TestCutLeavesTransparentAndUndoes(t *testing.T) {
	e := newEd(t, 3, 1)
	copy(pixels(e, 0, 0), []byte{1, 2, 3})
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 1, 0)
	c, err := e.Cut(sel)
	if err != nil || c == nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pixels(e, 0, 0), []byte{0, 0, 3}) || !bytes.Equal(c.Pix, []byte{1, 2}) || e.Hist.Len() != 1 {
		t.Fatalf("%v %v", pixels(e, 0, 0), c.Pix)
	}
	e.Undo()
	if !bytes.Equal(pixels(e, 0, 0), []byte{1, 2, 3}) {
		t.Fatal("undo")
	}
}

func TestCutRefusedWithoutTransparentColor(t *testing.T) {
	e := newEd(t, 2, 1)
	if err := e.SetColor(0, nrgba(1, 1, 1, 255)); err != nil { // index 0 was the only transparent one?
		t.Fatal(err)
	}
	for i, c := range e.Doc.Palette {
		if c.A == 0 {
			e.Doc.Palette[i].A = 255
		}
	}
	copy(pixels(e, 0, 0), []byte{1, 2})
	e.Hist.Clear()
	sel := SelectAll(e.Doc, 0, 0)
	if c, err := e.Cut(sel); !errors.Is(err, vimg.ErrNoClear) || c != nil {
		t.Fatalf("%v", err)
	}
	if !bytes.Equal(pixels(e, 0, 0), []byte{1, 2}) || e.Hist.Len() != 0 {
		t.Fatal("a refused cut must not change anything")
	}
	// copying and pasting need no transparent color
	c, err := Copy(e.Doc, sel)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.Paste(0, 0, c, 0, 0); err != nil {
		t.Fatal(err)
	}
}

func TestPasteSelectsAndClips(t *testing.T) {
	e := newEd(t, 4, 4)
	c := &Clip{W: 2, H: 2, Pix: []byte{1, 2, 3, 4}, Mask: []bool{true, true, true, false}}
	sel, err := e.Paste(0, 0, c, 3, 3) // only the top-left pixel fits
	if err != nil {
		t.Fatal(err)
	}
	if pixels(e, 0, 0)[15] != 1 || sel.Count() != 1 || !sel.Mask[15] || e.Hist.Len() != 1 {
		t.Fatalf("%v", pixels(e, 0, 0))
	}
	sel, err = e.Paste(0, 0, c, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := pixels(e, 0, 0)
	if got[4] != 1 || got[5] != 2 || got[8] != 3 || got[9] != 0 || sel.Count() != 3 {
		t.Fatalf("%v", got)
	}
	// the pasted pixels can be moved by the existing tool
	if _, err := e.MoveSelection(sel, 1, 0); err != nil {
		t.Fatal(err)
	}
	e.Undo()
	e.Undo()
	e.Undo()
	if !bytes.Equal(pixels(e, 0, 0), make([]byte, 16)) {
		t.Fatal("undo")
	}
	if _, err := e.Paste(0, 0, c, 4, 0); err == nil {
		t.Fatal("completely outside")
	}
	if _, err := e.Paste(0, 0, &Clip{W: 1, H: 1, Pix: []byte{200}, Mask: []bool{true}}, 0, 0); err == nil {
		t.Fatal("index outside the palette")
	}
	if _, err := e.Paste(0, 0, nil, 0, 0); err == nil {
		t.Fatal("nil clip")
	}
	if e.Hist.Len() != 0 {
		t.Fatal("refused pastes are no steps")
	}
}

func TestPasteOtherLayerAndFrame(t *testing.T) {
	e := newEd(t, 2, 2)
	e.AddFrame(1)
	c := &Clip{W: 1, H: 1, Pix: []byte{cRed}, Mask: []bool{true}}
	sel, err := e.Paste(1, 0, c, 1, 1)
	if err != nil || sel.Frame != 1 || pixels(e, 1, 0)[3] != cRed || pixels(e, 0, 0)[3] != 0 {
		t.Fatal(err)
	}
}

func TestDuplicatePlacesCopyBeside(t *testing.T) {
	e := newEd(t, 6, 2)
	copy(pixels(e, 0, 0), []byte{1, 2, 0, 0, 0, 0})
	sel := SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 1, 0)
	out, err := e.Duplicate(sel)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pixels(e, 0, 0)[:6], []byte{1, 2, 1, 2, 0, 0}) || e.Hist.Len() != 1 {
		t.Fatalf("%v", pixels(e, 0, 0))
	}
	if x0, _, x1, _, _ := out.Bounds(); x0 != 2 || x1 != 3 {
		t.Fatal("the copy is selected")
	}
	// no room on the right: below
	e = newEd(t, 3, 3)
	copy(pixels(e, 0, 0), []byte{1, 2, 3})
	out, err = e.Duplicate(SelectRegion(e.Doc, SelectRect, 0, 0, 0, 0, 2, 0))
	if err != nil || !bytes.Equal(pixels(e, 0, 0)[3:6], []byte{1, 2, 3}) {
		t.Fatalf("%v %v", err, pixels(e, 0, 0))
	}
	// the whole canvas: the copy is offset by one pixel and clipped
	e = newEd(t, 2, 2)
	copy(pixels(e, 0, 0), []byte{1, 2, 3, 4})
	if _, err = e.Duplicate(SelectAll(e.Doc, 0, 0)); err != nil || !bytes.Equal(pixels(e, 0, 0), []byte{1, 2, 3, 1}) {
		t.Fatalf("%v %v", err, pixels(e, 0, 0))
	}
}
