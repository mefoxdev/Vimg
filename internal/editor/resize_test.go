package editor

import (
	"bytes"
	"errors"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

func TestResizeCanvasAnchors(t *testing.T) {
	// 2x2: 1 2 / 3 4 as indices; the palette of the tests has more than 4 colors
	mk := func() *Editor {
		e := newEd(t, 2, 2)
		copy(pixels(e, 0, 0), []byte{1, 2, 3, 4})
		return e
	}
	cases := []struct {
		a    Anchor
		want []byte // 4x4
	}{
		{AnchorTopLeft, []byte{1, 2, 0, 0, 3, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}},
		{AnchorBottomRight, []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 2, 0, 0, 3, 4}},
		{AnchorCenter, []byte{0, 0, 0, 0, 0, 1, 2, 0, 0, 3, 4, 0, 0, 0, 0, 0}},
		{AnchorTopRight, []byte{0, 0, 1, 2, 0, 0, 3, 4, 0, 0, 0, 0, 0, 0, 0, 0}},
	}
	for _, c := range cases {
		e := mk()
		ok, err := e.ResizeCanvas(4, 4, c.a)
		if err != nil || !ok || e.Doc.W != 4 || e.Doc.H != 4 {
			t.Fatalf("anchor %d: %v %v", c.a, ok, err)
		}
		if !bytes.Equal(pixels(e, 0, 0), c.want) {
			t.Fatalf("anchor %d: %v", c.a, pixels(e, 0, 0))
		}
		if err := e.Doc.Validate(); err != nil {
			t.Fatal(err)
		}
		if e.Hist.Len() != 1 {
			t.Fatal("one undo step")
		}
		e.Undo()
		if e.Doc.W != 2 || !bytes.Equal(pixels(e, 0, 0), []byte{1, 2, 3, 4}) {
			t.Fatalf("undo: %v", pixels(e, 0, 0))
		}
		e.Redo()
		if e.Doc.W != 4 || !bytes.Equal(pixels(e, 0, 0), c.want) {
			t.Fatal("redo")
		}
	}
}

func TestResizeCanvasCropsAllFramesAndLayers(t *testing.T) {
	e := newEd(t, 4, 4)
	if err := e.AddLayer(0, 1, "top"); err != nil {
		t.Fatal(err)
	}
	if err := e.DuplicateFrame(0); err != nil {
		t.Fatal(err)
	}
	for _, f := range e.Doc.Frames {
		for _, l := range f.Layers {
			l.Pix[3*4+3] = cRed // bottom right
		}
	}
	e.Hist.Clear()
	if ok, err := e.ResizeCanvas(2, 2, AnchorBottomRight); err != nil || !ok {
		t.Fatal(ok, err)
	}
	for _, f := range e.Doc.Frames {
		for _, l := range f.Layers {
			if len(l.Pix) != 4 || l.Pix[3] != cRed {
				t.Fatalf("%v", l.Pix)
			}
		}
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Undo()
	if e.Doc.W != 4 || len(pixels(e, 1, 1)) != 16 || pixels(e, 1, 1)[15] != cRed {
		t.Fatal("undo")
	}
}

func TestResizeCanvasPadsWithTransparentColor(t *testing.T) {
	e := newEd(t, 1, 1)
	// move the only transparent color away from index 0
	if err := e.SetColor(0, nrgba(9, 9, 9, 255)); err != nil {
		t.Fatal(err)
	}
	if err := e.SetColor(5, nrgba(0, 0, 0, 0)); err != nil {
		t.Fatal(err)
	}
	tr := e.Doc.TransparentIndex()
	if tr <= 0 {
		t.Fatal("test needs a transparent color at index > 0")
	}
	if _, err := e.ResizeCanvas(2, 1, AnchorLeft); err != nil {
		t.Fatal(err)
	}
	if pixels(e, 0, 0)[1] != byte(tr) {
		t.Fatalf("padding %v, want %d", pixels(e, 0, 0), tr)
	}
}

func TestResizeCanvasLimitsChangeNothing(t *testing.T) {
	e := newEd(t, 4, 4)
	for _, sz := range [][2]int{{0, 4}, {4, 0}, {-1, 4}, {4097, 1}, {1025, 1025}} {
		if _, err := e.ResizeCanvas(sz[0], sz[1], AnchorCenter); err == nil {
			t.Fatalf("%v accepted", sz)
		}
	}
	if _, err := e.ResizeCanvas(8, 8, Anchor(9)); err == nil {
		t.Fatal("bad anchor accepted")
	}
	// the total pixel data: 64 layers of 1024x1024 are over 8 MiB
	for i := 1; i < vimg.MaxLayers; i++ {
		if err := e.AddLayer(0, i, "l"); err != nil {
			t.Fatal(err)
		}
	}
	e.Hist.Clear()
	if _, err := e.ResizeCanvas(1024, 1024, AnchorCenter); !errors.Is(err, vimg.ErrTooBig) {
		t.Fatalf("data limit: %v", err)
	}
	if e.Doc.W != 4 || e.Hist.Len() != 0 {
		t.Fatal("a refused resize must not change anything")
	}
	if ok, err := e.ResizeCanvas(4, 4, AnchorCenter); ok || err != nil || e.Hist.Len() != 0 {
		t.Fatal("same size is a no-op")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScaleImageNearest(t *testing.T) {
	e := newEd(t, 2, 2)
	copy(pixels(e, 0, 0), []byte{1, 2, 3, 4})
	if ok, err := e.ScaleImage(4, 4); err != nil || !ok {
		t.Fatal(ok, err)
	}
	want := []byte{1, 1, 2, 2, 1, 1, 2, 2, 3, 3, 4, 4, 3, 3, 4, 4}
	if !bytes.Equal(pixels(e, 0, 0), want) {
		t.Fatalf("x2: %v", pixels(e, 0, 0))
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	// a non-integer size: 4x4 -> 3x2 keeps only existing indices
	if _, err := e.ScaleImage(3, 2); err != nil {
		t.Fatal(err)
	}
	if len(pixels(e, 0, 0)) != 6 || e.Doc.W != 3 || e.Doc.H != 2 {
		t.Fatal("size")
	}
	e.Undo()
	if e.Doc.W != 4 || !bytes.Equal(pixels(e, 0, 0), want) {
		t.Fatal("undo")
	}
	e.Undo()
	if e.Doc.W != 2 || !bytes.Equal(pixels(e, 0, 0), []byte{1, 2, 3, 4}) {
		t.Fatal("undo 2")
	}
}

func TestScaleImageDownAndLimits(t *testing.T) {
	e := newEd(t, 4, 2)
	copy(pixels(e, 0, 0), []byte{1, 2, 3, 4, 5, 6, 7, 8})
	if _, err := e.ScaleImage(2, 1); err != nil {
		t.Fatal(err)
	}
	if got := pixels(e, 0, 0); len(got) != 2 || got[0] != 6 || got[1] != 8 {
		t.Fatalf("%v", got)
	}
	e.Hist.Clear()
	if _, err := e.ScaleImage(4097, 1); err == nil {
		t.Fatal("too wide")
	}
	if _, err := e.ScaleImage(2000, 2000); err == nil {
		t.Fatal("too many pixels")
	}
	if ok, err := e.ScaleImage(2, 1); ok || err != nil {
		t.Fatal("same size is a no-op")
	}
	if e.Doc.W != 2 || e.Hist.Len() != 0 {
		t.Fatal("refused scale must not change anything")
	}
}
