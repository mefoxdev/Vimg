package app

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/layout"
)

// twoLayerImage opens a 2x1 image with layers [red, clear] and [clear, white].
func twoLayerImage(t *testing.T, s *App) *vimgState {
	t.Helper()
	v := openNew(t, s, 2, 1)
	if err := v.ed.AddLayer(0, 1, "Top"); err != nil {
		t.Fatal(err)
	}
	ls := v.ed.Doc.Frames[0].Layers
	ls[0].Pix = []byte{pxRed, pxClear}
	ls[1].Pix = []byte{pxClear, pxWhite}
	v.layer = 1
	return v
}

func TestMergeDownAndFlattenInTheApp(t *testing.T) {
	s := newTestApp(t)
	v := twoLayerImage(t, s)
	v.sel = editor.SelectAll(v.ed.Doc, 0, 1)
	n := v.ed.Hist.Len()
	s.mergeDown()
	if v.sel != nil || v.layer != 0 || len(v.layers()) != 1 || v.ed.Hist.Len() != n+1 {
		t.Fatalf("sel=%v layer=%d layers=%d hist=%d", v.sel, v.layer, len(v.layers()), v.ed.Hist.Len())
	}
	if !slices.Equal(v.layers()[0].Pix, []byte{pxRed, pxWhite}) {
		t.Fatal(v.layers()[0].Pix)
	}
	s.mergeDown() // nothing below
	if v.ed.Hist.Len() != n+1 || !strings.Contains(s.msg, "no layer below") {
		t.Fatalf("%q", s.msg)
	}
	v.ed.Undo()
	v.clamp()
	if len(v.layers()) != 2 {
		t.Fatal("undo")
	}
	v.layer = 1
	s.flattenFrame()
	if len(v.layers()) != 1 || v.layer != 0 || v.ed.Hist.Len() != n+1 {
		t.Fatal("flatten")
	}
	s.flattenFrame()
	if !strings.Contains(s.msg, "fewer than two") {
		t.Fatalf("%q", s.msg)
	}
}

func TestMergeDownRefusalChangesNothing(t *testing.T) {
	s := newTestApp(t)
	v := openNew(t, s, 4, 1)
	d := v.ed.Doc
	d.Palette = d.Palette[:1]
	for i := 1; i < 255; i++ {
		d.Palette = append(d.Palette, color.NRGBA{uint8(i), 1, 2, 255})
	}
	for k := 5; k <= 8; k++ {
		d.Palette[k] = color.NRGBA{uint8(200 + k), 99, 99, 255}
	}
	v.ed.AddLayer(0, 1, "T")
	d.Frames[0].Layers[0].Pix = []byte{1, 2, 3, 4}
	d.Frames[0].Layers[1].Pix = []byte{5, 6, 7, 8}
	d.Frames[0].Layers[1].Opacity = 100
	v.layer = 1
	pal, n := slices.Clone(d.Palette), v.ed.Hist.Len()
	s.mergeDown()
	if len(v.layers()) != 2 || !slices.Equal(d.Palette, pal) || v.ed.Hist.Len() != n || !strings.Contains(s.msg, "palette is full") {
		t.Fatalf("%q", s.msg)
	}
}

func TestDuplicateAndCopyLayerInTheApp(t *testing.T) {
	s := newTestApp(t)
	v := twoLayerImage(t, s)
	s.duplicateLayer()
	if len(v.layers()) != 3 || v.layer != 2 || v.layers()[2].Name != "Top copy" {
		t.Fatalf("%d %d", len(v.layers()), v.layer)
	}
	s.copyLayerToFrame(1) // no next frame
	if !strings.Contains(s.msg, "no frame 1") {
		t.Fatalf("%q", s.msg)
	}
	s.copyLayerToFrame(-1)
	if !strings.Contains(s.msg, "no frame -1") {
		t.Fatalf("%q", s.msg)
	}
	s.addFrame() // frame 1 is current now
	s.copyLayerToFrame(-1)
	if len(v.ed.Doc.Frames[0].Layers) != 4 || v.frame != 1 {
		t.Fatal("copy to the previous frame")
	}
	if v.ed.Hist.Len() == 0 {
		t.Fatal("history")
	}
	v.ed.Undo()
	if len(v.ed.Doc.Frames[0].Layers) != 3 {
		t.Fatal("one undo step")
	}
}

func TestTouchLayerOpsPage(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, false)
		v := twoLayerImage(t, s)
		v.ttab = layout.TTLayers
		idleFrames(s, 2)
		tap(s, center(find(t, s, "layer edit")))
		if v.tpage != tpLayer {
			t.Fatalf("%v: no layer form", sz)
		}
		tap(s, center(find(t, s, "layer ops")))
		if v.tpage != tpLayerOps {
			t.Fatalf("%v: no ops page", sz)
		}
		checkTargets(t, s, fmt.Sprint(sz))
		tap(s, center(find(t, s, "layer dup")))
		if len(v.layers()) != 3 || v.layer != 2 {
			t.Fatalf("%v: dup %d", sz, len(v.layers()))
		}
		tap(s, center(find(t, s, "layer merge")))
		if len(v.layers()) != 2 || v.layer != 1 {
			t.Fatalf("%v: merge %d %d", sz, len(v.layers()), v.layer)
		}
		tap(s, center(find(t, s, "layer flatten")))
		if len(v.layers()) != 1 {
			t.Fatalf("%v: flatten", sz)
		}
		if err := checkApp(s); err != nil {
			t.Fatal(err)
		}
		// copy needs another frame
		s.addFrame()
		v.selectFrame(0)
		idleFrames(s, 2)
		tap(s, center(find(t, s, "layer to next")))
		if len(v.ed.Doc.Frames[1].Layers) != 2 {
			t.Fatalf("%v: copy to the next frame", sz)
		}
		tap(s, center(find(t, s, "layer ops done")))
		if v.tpage != tpNone {
			t.Fatal("done")
		}
	}
}

func TestDesktopLayerButtonsDraw(t *testing.T) {
	s := newUIApp(t, image.Pt(1280, 800))
	s.pref = layout.ForceHorizontal
	twoLayerImage(t, s)
	idleFrames(s, 3)
	if err := checkApp(s); err != nil {
		t.Fatal(err)
	}
}

// ---- palette .gpl ----

func TestExportPaletteGPLNeverOverwritesForeignFile(t *testing.T) {
	s := newTestApp(t)
	mine := []byte("somebody's palette")
	if err := os.WriteFile(filepath.Join(s.dir, "sprite.gpl"), mine, 0o644); err != nil {
		t.Fatal(err)
	}
	v := openNew(t, s, 4, 4)
	if s.exportPaletteGPL() {
		t.Fatal("an image without a file has no place for the palette")
	}
	saveIn(t, s, "sprite.vimg")
	if !s.exportPaletteGPL() {
		t.Fatal(s.msg)
	}
	read := func(n string) []byte { b, _ := os.ReadFile(filepath.Join(s.dir, n)); return b }
	if !bytes.Equal(read("sprite.gpl"), mine) {
		t.Fatal("overwrote a foreign file")
	}
	g, err := editor.ParseGPL(read("sprite2.gpl"))
	if err != nil || len(g.Colors) != len(v.ed.Doc.Palette) || g.Name != "sprite" {
		t.Fatalf("%v %+v", err, g)
	}
	v.ed.AddColor(color.NRGBA{9, 8, 7, 255})
	if !s.exportPaletteGPL() || len(read("sprite3.gpl")) != 0 {
		t.Fatal("a repeated export must reuse its own file")
	}
	if g, _ := editor.ParseGPL(read("sprite2.gpl")); len(g.Colors) != len(v.ed.Doc.Palette) {
		t.Fatal("own file not refreshed")
	}
}

func TestImportPaletteGPL(t *testing.T) {
	s := newTestApp(t)
	v := openNew(t, s, 4, 4)
	n := len(v.ed.Doc.Palette)
	write := func(name, text string) string {
		f := filepath.Join(s.dir, name)
		if err := os.WriteFile(f, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := write("a.gpl", "GIMP Palette\nName: a\n#\n1 2 3 one\n1 2 3 again\n0 0 0 black\n250 251 252\n")
	if !s.importPaletteGPL(f) || len(v.ed.Doc.Palette) != n+2 {
		t.Fatalf("%q %d", s.msg, len(v.ed.Doc.Palette))
	}
	if !strings.Contains(s.msg, "2 colors added") || !strings.Contains(s.msg, "2 already") {
		t.Fatalf("%q", s.msg)
	}
	if v.ed.Hist.Len() != 1 || !v.dirty() {
		t.Fatal("one undo step expected")
	}
	v.ed.Undo()
	if len(v.ed.Doc.Palette) != n {
		t.Fatal("undo")
	}
	// bad files change nothing
	for name, text := range map[string]string{
		"bad.gpl":  "GIMP Palette\nnonsense\n",
		"head.gpl": "1 2 3\n",
		"big.gpl":  "GIMP Palette\n#" + strings.Repeat("x", editor.MaxGPLBytes) + "\n1 2 3\n",
	} {
		before := v.ed.Hist.Len()
		if s.importPaletteGPL(write(name, text)) || len(v.ed.Doc.Palette) != n || v.ed.Hist.Len() != before {
			t.Fatalf("%s: %q", name, s.msg)
		}
	}
	if s.importPaletteGPL(filepath.Join(s.dir, "missing.gpl")) {
		t.Fatal("missing")
	}
	// full palette: new colors are counted as skipped
	for len(v.ed.Doc.Palette) < vimg.MaxPalette-1 {
		v.ed.AddColor(color.NRGBA{uint8(len(v.ed.Doc.Palette)), 77, 77, 255})
	}
	f = write("c.gpl", "GIMP Palette\n10 11 12\n13 14 15\n16 17 18\n")
	if !s.importPaletteGPL(f) || len(v.ed.Doc.Palette) != vimg.MaxPalette || !strings.Contains(s.msg, "2 skipped") {
		t.Fatalf("%q", s.msg)
	}
	if err := v.ed.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestImportPaletteDialogListsOnlyGPL(t *testing.T) {
	s := newTestApp(t)
	openNew(t, s, 2, 2)
	for _, n := range []string{"p.gpl", "P2.GPL", "a.vimg", "b.png", "c.txt"} {
		os.WriteFile(filepath.Join(s.dir, n), []byte("x"), 0o644)
	}
	os.Mkdir(filepath.Join(s.dir, "sub"), 0o755)
	s.askImportPalette()
	if s.dlg == nil || s.dlg.kind != dlgImportPalette {
		t.Fatal("no dialog")
	}
	var names []string
	for _, e := range s.dlg.entries {
		names = append(names, e.name)
	}
	if !slices.Equal(names, []string{"sub", "p.gpl", "P2.GPL"}) {
		t.Fatalf("%v", names)
	}
}
