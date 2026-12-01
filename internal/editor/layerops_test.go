package editor

import (
	"errors"
	"image/color"
	"slices"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

// twoLayers makes a 2x1 document: bottom layer [red, clear], top layer
// [clear, white], on the default palette.
func twoLayers(t *testing.T) *Editor {
	t.Helper()
	e := newEd(t, 2, 1)
	if err := e.AddLayer(0, 1, "Top"); err != nil {
		t.Fatal(err)
	}
	e.Doc.Frames[0].Layers[0].Pix = []byte{cRed, cClear}
	e.Doc.Frames[0].Layers[1].Pix = []byte{cClear, cWhite}
	return e
}

func sameFlatten(t *testing.T, d *vimg.Doc, want []byte) {
	t.Helper()
	if got := d.Flatten(0).Pix; !slices.Equal(got, want) {
		t.Fatalf("picture changed:\n got %v\nwant %v", got, want)
	}
}

func TestMergeDownExactNoNewColors(t *testing.T) {
	e := twoLayers(t)
	before := e.Doc.Flatten(0).Pix
	nPal := len(e.Doc.Palette)
	i, err := e.MergeDown(0, 1)
	if err != nil || i != 0 {
		t.Fatalf("%d %v", i, err)
	}
	ls := e.Doc.Frames[0].Layers
	if len(ls) != 1 || ls[0].Name != "Layer 1" || !ls[0].Visible || ls[0].Opacity != 255 {
		t.Fatalf("%+v", ls)
	}
	if !slices.Equal(ls[0].Pix, []byte{cRed, cWhite}) || len(e.Doc.Palette) != nPal {
		t.Fatalf("pix %v palette %d", ls[0].Pix, len(e.Doc.Palette))
	}
	sameFlatten(t, e.Doc, before)
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if !e.Undo() || len(e.Doc.Frames[0].Layers) != 2 {
		t.Fatal("one undo step expected")
	}
	if !slices.Equal(e.Doc.Frames[0].Layers[1].Pix, []byte{cClear, cWhite}) {
		t.Fatal("undo did not restore")
	}
	if !e.Redo() || len(e.Doc.Frames[0].Layers) != 1 {
		t.Fatal("redo")
	}
}

func TestMergeDownAddsBlendColors(t *testing.T) {
	e := twoLayers(t)
	e.Doc.Frames[0].Layers[1].Opacity = 128
	e.Doc.Frames[0].Layers[1].Pix = []byte{cWhite, cWhite}
	before := e.Doc.Flatten(0).Pix
	n := len(e.Doc.Palette)
	if _, err := e.MergeDown(0, 1); err != nil {
		t.Fatal(err)
	}
	// pixel 0: white 50% over red; pixel 1: white 50% over nothing
	if len(e.Doc.Palette) != n+2 {
		t.Fatalf("palette %d, want %d", len(e.Doc.Palette), n+2)
	}
	sameFlatten(t, e.Doc, before)
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Undo()
	if len(e.Doc.Palette) != n {
		t.Fatalf("undo left the palette at %d", len(e.Doc.Palette))
	}
	sameFlatten(t, e.Doc, before)
}

func TestMergeDownHiddenAndTransparent(t *testing.T) {
	e := twoLayers(t)
	e.Doc.Frames[0].Layers[1].Visible = false
	if _, err := e.MergeDown(0, 1); err != nil {
		t.Fatal(err)
	}
	if got := e.Doc.Frames[0].Layers[0].Pix; !slices.Equal(got, []byte{cRed, cClear}) {
		t.Fatalf("%v", got)
	}
	// no transparent color at all: a [0,0,0,0] entry is added
	e = newEd(t, 2, 1)
	e.Doc.Palette = []color.NRGBA{{255, 0, 0, 255}, {0, 0, 255, 255}}
	e.AddLayer(0, 1, "T")
	e.Doc.Frames[0].Layers[0].Visible = false
	e.Doc.Frames[0].Layers[1].Visible = false
	if _, err := e.MergeDown(0, 1); err != nil {
		t.Fatal(err)
	}
	if len(e.Doc.Palette) != 3 || e.Doc.Palette[2] != (color.NRGBA{}) {
		t.Fatalf("%v", e.Doc.Palette)
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestMergeRefusesWhenPaletteFull(t *testing.T) {
	e := newEd(t, 4, 1)
	d := e.Doc
	d.Palette = d.Palette[:0]
	d.Palette = append(d.Palette, color.NRGBA{})
	for i := 1; i < 255; i++ {
		d.Palette = append(d.Palette, color.NRGBA{uint8(i), 1, 2, 255})
	}
	// 255 colors; the blends of 4 pixels need 4 new ones
	e.AddLayer(0, 1, "T")
	d.Frames[0].Layers[0].Pix = []byte{1, 2, 3, 4}
	d.Frames[0].Layers[1].Pix = []byte{5, 6, 7, 8}
	d.Frames[0].Layers[1].Opacity = 100
	for k := 5; k <= 8; k++ {
		d.Palette[k] = color.NRGBA{uint8(200 + k), 99, 99, 255}
	}
	pal := slices.Clone(d.Palette)
	_, err := e.MergeDown(0, 1)
	if !errors.Is(err, vimg.ErrPaletteFull) {
		t.Fatalf("got %v", err)
	}
	if len(d.Frames[0].Layers) != 2 || !slices.Equal(d.Palette, pal) {
		t.Fatal("the refused merge changed the document")
	}
}

func TestMergeDownRejects(t *testing.T) {
	e := twoLayers(t)
	if _, err := e.MergeDown(0, 0); !errors.Is(err, ErrNothingToMerge) {
		t.Fatal(err)
	}
	if _, err := e.MergeDown(0, 5); err == nil {
		t.Fatal("range")
	}
	if _, err := e.MergeDown(3, 1); err == nil {
		t.Fatal("frame range")
	}
}

func TestFlattenFrame(t *testing.T) {
	e := twoLayers(t)
	e.AddLayer(0, 2, "Hidden")
	e.AddLayer(0, 3, "Third")
	ls := e.Doc.Frames[0].Layers
	ls[2].Visible = false
	ls[2].Pix = []byte{cBlack, cBlack}
	ls[3].Pix = []byte{cClear, cRed}
	ls[3].Opacity = 255
	before := e.Doc.Flatten(0).Pix
	i, err := e.FlattenFrame(0)
	if err != nil || i != 0 {
		t.Fatalf("%d %v", i, err)
	}
	ls = e.Doc.Frames[0].Layers
	if len(ls) != 2 || ls[1].Visible || ls[1].Name != "Hidden" {
		t.Fatalf("hidden layer must stay: %+v", ls)
	}
	sameFlatten(t, e.Doc, before)
	if !e.Undo() || len(e.Doc.Frames[0].Layers) != 4 {
		t.Fatal("undo")
	}
	// fewer than two visible layers
	e2 := newEd(t, 2, 2)
	if _, err := e2.FlattenFrame(0); !errors.Is(err, ErrNothingToMerge) {
		t.Fatal(err)
	}
}

func TestDuplicateLayer(t *testing.T) {
	e := twoLayers(t)
	e.Doc.Frames[0].Layers[0].Opacity = 77
	i, err := e.DuplicateLayer(0, 0)
	if err != nil || i != 1 {
		t.Fatalf("%d %v", i, err)
	}
	ls := e.Doc.Frames[0].Layers
	if len(ls) != 3 || ls[1].Name != "Layer 1 copy" || ls[1].Opacity != 77 || !slices.Equal(ls[1].Pix, ls[0].Pix) {
		t.Fatalf("%+v", ls)
	}
	ls[1].Pix[0] = cBlack
	if ls[0].Pix[0] == cBlack {
		t.Fatal("the copy shares pixels")
	}
	e.Undo()
	if len(e.Doc.Frames[0].Layers) != 2 {
		t.Fatal("undo")
	}
}

func TestDuplicateLayerLimitsAndLongName(t *testing.T) {
	e := newEd(t, 1, 1)
	long := string(make([]rune, 0))
	for i := 0; i < vimg.MaxNameLen; i++ {
		long += "x"
	}
	if err := e.RenameLayer(0, 0, long); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DuplicateLayer(0, 0); err != nil {
		t.Fatal(err)
	}
	if n := e.Doc.Frames[0].Layers[1].Name; !vimg.ValidName(n) {
		t.Fatalf("bad name %q", n)
	}
	for len(e.Doc.Frames[0].Layers) < vimg.MaxLayers {
		if _, err := e.DuplicateLayer(0, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.DuplicateLayer(0, 0); !errors.Is(err, vimg.ErrLimit) {
		t.Fatalf("got %v", err)
	}
	if len(e.Doc.Frames[0].Layers) != vimg.MaxLayers {
		t.Fatal("changed")
	}
}

func TestDuplicateLayerDataLimit(t *testing.T) {
	e := newEd(t, 1024, 1024) // 1 MiB per layer
	for e.Doc.DataBytes()+e.Doc.PixelCount() <= vimg.MaxDataBytes {
		if err := e.AddFrame(len(e.Doc.Frames)); err != nil {
			t.Fatal(err)
		}
	}
	n := len(e.Doc.Frames[0].Layers)
	if _, err := e.DuplicateLayer(0, 0); !errors.Is(err, vimg.ErrTooBig) {
		t.Fatalf("got %v", err)
	}
	if len(e.Doc.Frames[0].Layers) != n {
		t.Fatal("changed")
	}
	if _, err := e.CopyLayerToFrame(0, 0, 1); !errors.Is(err, vimg.ErrTooBig) {
		t.Fatalf("got %v", err)
	}
}

func TestCopyLayerToFrame(t *testing.T) {
	e := twoLayers(t)
	if err := e.AddFrame(1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CopyLayerToFrame(0, 1, 0); err == nil {
		t.Fatal("same frame must be refused")
	}
	if _, err := e.CopyLayerToFrame(0, 1, 9); err == nil {
		t.Fatal("range")
	}
	i, err := e.CopyLayerToFrame(0, 1, 1)
	if err != nil || i != len(e.Doc.Frames[1].Layers)-1 {
		t.Fatalf("%d %v", i, err)
	}
	c := e.Doc.Frames[1].Layers[i]
	if c.Name != "Top copy" || !slices.Equal(c.Pix, []byte{cClear, cWhite}) {
		t.Fatalf("%+v", c)
	}
	if len(e.Doc.Frames[0].Layers) != 2 {
		t.Fatal("source changed")
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	e.Undo()
	if len(e.Doc.Frames[1].Layers) != i {
		t.Fatal("undo")
	}
	// full destination
	for len(e.Doc.Frames[1].Layers) < vimg.MaxLayers {
		e.AddLayer(1, 0, "x")
	}
	if _, err := e.CopyLayerToFrame(0, 1, 1); !errors.Is(err, vimg.ErrLimit) {
		t.Fatalf("got %v", err)
	}
}
