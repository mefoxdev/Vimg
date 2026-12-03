package app

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/softkb"
	"github.com/mefoxdev/vimg/internal/ui"
)

// Palette indices of the default palette.
const (
	pxClear = 0
	pxBlack = 1
	pxWhite = 2
	pxRed   = 3
)

// newTestApp makes an app without a window; its folder is a temporary one.
func newTestApp(t *testing.T) *App {
	t.Helper()
	return New(Options{Dir: t.TempDir()})
}

func openNew(t *testing.T, s *App, w, h int) *vimgState {
	t.Helper()
	if err := s.newImage(w, h); err != nil {
		t.Fatal(err)
	}
	if !s.vimg.open() {
		t.Fatal("not open")
	}
	return &s.vimg
}

// saveIn saves the open image as name in the app's folder (the Save As dialog
// without the window).
func saveIn(t *testing.T, s *App, name string) bool {
	t.Helper()
	return s.saveTo(filepath.Join(s.dir, name))
}

// pad drives the canvas gestures without a window: a 400x400 view on which
// an image of zoom 8 is centered, so pixel (x,y) is at screen (136+8x, 136+8y)
// for a 16x16 image.
type pad struct {
	t    *testing.T
	s    *App
	view image.Rectangle
	pos  image.Point
	down [3]bool
}

func newPad(t *testing.T, w, h int) *pad {
	s := newTestApp(t)
	openNew(t, s, w, h)
	s.vimg.zoom = 8
	return &pad{t: t, s: s, view: image.Rect(0, 0, 400, 400)}
}

func (p *pad) v() *vimgState { return &p.s.vimg }

// at returns the screen center of pixel (x,y).
func (p *pad) at(x, y int) image.Point {
	return pixelCenter(p.v(), p.v().canvasRect(p.view), x, y)
}

// pixelCenter is the screen pixel in the middle of image pixel (x,y).
func pixelCenter(v *vimgState, r image.Rectangle, x, y int) image.Point {
	x0, x1 := v.span(r.Min.X, x), v.span(r.Min.X, x+1)
	y0, y1 := v.span(r.Min.Y, y), v.span(r.Min.Y, y+1)
	return image.Pt(x0+(x1-x0)/2, y0+(y1-y0)/2)
}

type pin struct {
	space, shift, ctrl bool
	sx, sy             float64
}

// frame runs one frame with the buttons (0 left, 1 right, 2 middle) that go
// down / are held / go up.
func (p *pad) frame(pos image.Point, press, release []int, mod ...pin) {
	var in vimgPointer
	in.Pos = pos
	in.InView = pos.In(p.view)
	in.Delta = pos.Sub(p.pos)
	p.pos = pos
	for _, b := range press {
		in.Pressed[b] = true
		p.down[b] = true
	}
	for _, b := range release {
		in.Released[b] = true
	}
	in.Down = p.down
	for _, b := range release {
		p.down[b] = false
	}
	if len(mod) > 0 {
		in.Space, in.Shift, in.Ctrl, in.ScrollX, in.ScrollY = mod[0].space, mod[0].shift, mod[0].ctrl, mod[0].sx, mod[0].sy
	}
	p.s.canvasStep(p.view, in, p.s.vimg.pending != nil)
}

// drag presses button b at pixel a, moves through the listed pixels and
// releases at the last one.
func (p *pad) drag(b int, a [2]int, via ...[2]int) {
	p.frame(p.at(a[0], a[1]), []int{b}, nil)
	for i, q := range via {
		if i == len(via)-1 {
			p.frame(p.at(q[0], q[1]), nil, []int{b})
		} else {
			p.frame(p.at(q[0], q[1]), nil, nil)
		}
	}
	if len(via) == 0 {
		p.frame(p.at(a[0], a[1]), nil, []int{b})
	}
	p.frame(p.at(a[0], a[1]), nil, nil) // buttons up: the gesture ends
}

func (p *pad) px(x, y int) int { return p.v().ed.Doc.At(p.v().frame, p.v().layer, x, y) }

func (p *pad) count(idx int) int {
	n := 0
	for _, c := range p.v().layers()[p.v().layer].Pix {
		if int(c) == idx {
			n++
		}
	}
	return n
}

func TestOpenRefusesBadFiles(t *testing.T) {
	s := newTestApp(t)
	outside := t.TempDir()
	d, _ := vimg.New(2, 2)
	data, _ := vimg.Marshal(d)
	os.WriteFile(filepath.Join(outside, "secret.vimg"), data, 0o644)
	os.WriteFile(filepath.Join(s.dir, "broken.vimg"), []byte("{"), 0o644)
	os.WriteFile(filepath.Join(s.dir, "plain.txt"), data, 0o644)
	bad := []string{"broken.vimg", "missing.vimg", "plain.txt", "", "."}
	if err := os.Symlink(filepath.Join(outside, "secret.vimg"), filepath.Join(s.dir, "l.vimg")); err == nil {
		bad = append(bad, "l.vimg")
	}
	for _, f := range bad {
		if s.openVimg(filepath.Join(s.dir, f)) {
			t.Errorf("opened %q", f)
		}
		if s.vimg.open() {
			t.Fatalf("%q left a document open", f)
		}
	}
	// saving over a link to a file never writes through it
	openNew(t, s, 2, 2)
	if s.saveTo(filepath.Join(s.dir, "l.vimg")) {
		t.Fatal("saved through a symlink")
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "secret.vimg")); !bytes.Equal(b, data) {
		t.Fatal("wrote outside")
	}
}

func TestNewSaveOpenExport(t *testing.T) {
	p := newPad(t, 16, 16)
	s, v := p.s, p.v()
	if v.path != "" || v.dirty() || v.name() != "untitled" {
		t.Fatalf("path %q dirty %v", v.path, v.dirty())
	}
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{3, 1})
	if !v.dirty() || p.px(2, 1) != pxRed {
		t.Fatal("pencil must connect the points")
	}
	if s.saveVimg() {
		t.Fatal("an untitled image has no file to save to")
	}
	if s.dlg == nil || s.dlg.kind != dlgSaveAs {
		t.Fatal("Save must open the Save As dialog")
	}
	s.dlg.name = "../evil"
	s.commitSaveAs()
	if s.dlg == nil || s.dlg.err == "" {
		t.Fatal("a name with a folder part must be refused")
	}
	s.dlg.name = "sprite"
	s.commitSaveAs()
	file := filepath.Join(s.dir, "sprite.vimg")
	if s.dlg != nil || v.path != file || v.dirty() {
		t.Fatalf("saved: path %q dirty %v", v.path, v.dirty())
	}
	d, err := readVimg(file)
	if err != nil || d.At(0, 0, 3, 1) != pxRed {
		t.Fatalf("saved file: %v", err)
	}
	entries, _ := os.ReadDir(s.dir)
	if len(entries) != 1 {
		t.Fatalf("stray files: %v", entries)
	}
	// Save As onto an existing file asks first
	other, _ := vimg.New(2, 2)
	od, _ := vimg.Marshal(other)
	os.WriteFile(filepath.Join(s.dir, "taken.vimg"), od, 0o644)
	s.askSaveAs(nil)
	s.dlg.name = "taken"
	s.commitSaveAs()
	if s.dlg == nil || s.dlg.confirm == "" {
		t.Fatal("must ask before overwriting")
	}
	if b, _ := os.ReadFile(filepath.Join(s.dir, "taken.vimg")); !bytes.Equal(b, od) {
		t.Fatal("overwritten without confirmation")
	}
	s.commitSaveAs() // confirmed
	if s.dlg != nil || v.path != filepath.Join(s.dir, "taken.vimg") {
		t.Fatalf("confirmed save: %q", v.path)
	}
	if err := s.newImage(4, 4); err != nil || s.vimg.path != "" {
		t.Fatalf("%v", err)
	}
	if !s.openVimg(file) {
		t.Fatal("reopen")
	}
	v = &s.vimg
	// export: frame 0, then the sheet
	if !s.exportVimgPNG() {
		t.Fatal("export")
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "sprite.png"))
	if err != nil {
		t.Fatal(err)
	}
	if img, err := png.Decode(bytes.NewReader(data)); err != nil || img.Bounds().Dx() != 16 {
		t.Fatalf("png: %v", err)
	}
	v.ed.AddFrame(1)
	s.vimgPrefs.Export.Format = "sheet"
	if !s.exportVimgPNG() {
		t.Fatal("export sheet")
	}
	data, _ = os.ReadFile(filepath.Join(s.dir, "sprite.png"))
	if img, _ := png.Decode(bytes.NewReader(data)); img.Bounds().Dx() != 32 {
		t.Fatal("sheet width")
	}
}

func TestNewImageLimits(t *testing.T) {
	s := newTestApp(t)
	for _, sz := range [][2]int{{0, 8}, {8, 0}, {-1, 4}, {vimg.MaxSide + 1, 1}, {vimg.MaxSide, vimg.MaxSide}} {
		if err := s.newImage(sz[0], sz[1]); err == nil || s.vimg.open() {
			t.Errorf("%v accepted", sz)
		}
	}
}

func TestImportPNG(t *testing.T) {
	s := newTestApp(t)
	src := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	src.SetNRGBA(2, 3, color.NRGBA{10, 20, 30, 255})
	var buf bytes.Buffer
	png.Encode(&buf, src)
	hero := filepath.Join(s.dir, "hero.png")
	os.WriteFile(hero, buf.Bytes(), 0o644)
	if !s.openFile(hero) {
		t.Fatal("import")
	}
	v := &s.vimg
	if !v.open() || v.path != "" || v.name() != "hero.vimg" {
		t.Fatalf("not imported: %q %q", v.path, v.name())
	}
	d := v.ed.Doc
	if d.W != 5 || d.H != 4 || len(d.Frames) != 1 || len(d.Frames[0].Layers) != 1 || d.ColorAt(0, 0, 2, 3) != (color.NRGBA{10, 20, 30, 255}) || d.ColorAt(0, 0, 0, 0).A != 0 {
		t.Fatal("imported content")
	}
	if got, _ := os.ReadFile(hero); !bytes.Equal(got, buf.Bytes()) {
		t.Fatal("the PNG was changed")
	}
	// Save As starts with the PNG's name and folder
	s.askSaveAs(nil)
	if s.dlg.name != "hero.vimg" || s.dlg.dir != s.dir {
		t.Fatalf("suggestion %q in %q", s.dlg.name, s.dlg.dir)
	}
	s.commitSaveAs()
	if v.path != filepath.Join(s.dir, "hero.vimg") {
		t.Fatalf("saved as %q", v.path)
	}
	os.WriteFile(filepath.Join(s.dir, "bad.png"), []byte("nope"), 0o644)
	if s.openFile(filepath.Join(s.dir, "bad.png")) || s.vimg.path != filepath.Join(s.dir, "hero.vimg") {
		t.Fatal("a failed import changed the open image")
	}
}

func TestDroppedFileOpensWithoutAPath(t *testing.T) {
	s := newTestApp(t)
	d, _ := vimg.New(3, 2)
	data, _ := vimg.Marshal(d)
	s.openData("dropped.vimg", data)
	if !s.vimg.open() || s.vimg.path != "" || s.vimg.name() != "dropped.vimg" || s.vimg.ed.Doc.W != 3 {
		t.Fatalf("%+v", s.vimg.name())
	}
	s.askSaveAs(nil)
	if s.dlg.name != "dropped.vimg" {
		t.Fatalf("suggestion %q", s.dlg.name)
	}
	s.closeDialog()
	s.openData("junk.txt", []byte("x"))
	s.openData("broken.vimg", []byte("{"))
	if s.vimg.name() != "dropped.vimg" {
		t.Fatal("a bad drop changed the image")
	}
}

func TestFileDialogListing(t *testing.T) {
	s := newTestApp(t)
	for _, n := range []string{"b.vimg", "A.vimg", "pic.png", "notes.txt", ".hidden.vimg"} {
		os.WriteFile(filepath.Join(s.dir, n), []byte("x"), 0o644)
	}
	os.Mkdir(filepath.Join(s.dir, "sub"), 0o755)
	s.askOpen()
	var names []string
	for _, e := range s.dlg.entries {
		names = append(names, e.name)
	}
	want := []string{"sub", "A.vimg", "b.vimg", "pic.png"}
	if len(names) != len(want) {
		t.Fatalf("%v", names)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("%v, want %v", names, want)
		}
	}
	s.closeDialog()
	openNew(t, s, 2, 2)
	s.askSaveAs(nil)
	for _, e := range s.dlg.entries {
		if e.name == "pic.png" {
			t.Fatal("the save dialog lists only .vimg files")
		}
	}
	s.dlg.setDir(filepath.Join(s.dir, "missing"))
	if s.dlg.err == "" || len(s.dlg.entries) != 0 {
		t.Fatal("a missing folder must say so")
	}
}

func TestZoomAtKeepsThePixelUnderTheFinger(t *testing.T) {
	p := newPad(t, 32, 32)
	v := p.v()
	view := p.view
	for _, z := range []float64{8, 12, 3, 20, 1.37, 0.5, 2.5, 64} {
		pt := image.Pt(250, 180)
		bx, by := v.origin(view)
		fx, fy := (float64(pt.X)-bx)/v.zoom, (float64(pt.Y)-by)/v.zoom
		v.zoomAt(z, pt, view)
		if v.zoom != z && z <= vimgMaxZoom {
			t.Fatalf("zoom %v", v.zoom)
		}
		ax, ay := v.origin(view)
		// where the same image point is now, in screen pixels (exact)
		gx, gy := ax+fx*v.zoom, ay+fy*v.zoom
		if math.Abs(gx-float64(pt.X)) > 1e-6 || math.Abs(gy-float64(pt.Y)) > 1e-6 {
			t.Fatalf("zoom to %d moved the point under the finger to (%.1f,%.1f)", int(z*100), gx, gy)
		}
	}
	v.zoomAt(1000, image.Pt(10, 10), view)
	if v.zoom != vimgMaxZoom {
		t.Fatal("zoom is limited")
	}
	v.zoomAt(0.001, image.Pt(10, 10), view)
	if v.zoom != vimgMinZoom {
		t.Fatal("zoom is limited below")
	}
}

func TestUIScale(t *testing.T) {
	for in, want := range map[float64]int{0: 1, 0.5: 1, 1: 1, 1.4: 1, 1.5: 2, 2: 2, 2.625: 3, 3.5: 4} {
		if got := UIScale(in); got != want {
			t.Errorf("UIScale(%v) = %d, want %d", in, got, want)
		}
	}
}

func TestSettingsKeepTheLayout(t *testing.T) {
	file := filepath.Join(t.TempDir(), "p", "vimg.json")
	s := New(Options{PrefsFile: file})
	s.cycleLayout()
	if s.pref != layout.ForceHorizontal {
		t.Fatalf("pref %v", s.pref)
	}
	if again := New(Options{PrefsFile: file}); again.pref != layout.ForceHorizontal {
		t.Fatalf("not remembered: %v", again.pref)
	}
	// the command line wins over the saved choice
	if forced := New(Options{PrefsFile: file, Layout: layout.ForceVertical}); forced.pref != layout.ForceVertical {
		t.Fatal("option ignored")
	}
}

// ---- tools and gestures ----

func TestPencilEraserButtonsAreIndependent(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	if v.leftTool != toolPencil || v.rightTool != toolEraser {
		t.Fatal("defaults")
	}
	v.color = pxRed
	p.drag(0, [2]int{2, 2}, [2]int{6, 2})
	if p.count(pxRed) != 5 || p.v().ed.Hist.Len() != 1 {
		t.Fatalf("one stroke, %d pixels", p.count(pxRed))
	}
	p.drag(1, [2]int{3, 2}, [2]int{4, 2}) // right button erases
	if p.count(pxRed) != 3 || p.px(3, 2) != pxClear || p.px(2, 2) != pxRed {
		t.Fatal("eraser on the right button")
	}
	// assign: left click on a tool changes only the left button
	v.assignTool(0, toolLine)
	v.assignTool(1, toolPencil)
	if v.leftTool != toolLine || v.rightTool != toolPencil {
		t.Fatal("assignment")
	}
	v.color = pxBlack
	p.drag(1, [2]int{0, 0}, [2]int{0, 0})
	if p.px(0, 0) != pxBlack {
		t.Fatal("right button pencil")
	}
	p.drag(0, [2]int{0, 5}, [2]int{5, 5})
	if p.px(3, 5) != pxBlack {
		t.Fatal("left button line")
	}
}

func TestEraserAddsTransparentColor(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.ed.Doc.Palette = []color.NRGBA{{1, 2, 3, 255}, {9, 9, 9, 255}}
	v.color = 1
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if len(v.ed.Doc.Palette) != 2 {
		t.Fatal("palette")
	}
	p.drag(1, [2]int{1, 1}, [2]int{1, 1})
	if len(v.ed.Doc.Palette) != 3 || v.ed.Doc.Palette[2].A != 0 || p.px(1, 1) != 2 {
		t.Fatalf("eraser must write a new transparent color: %v", v.ed.Doc.Palette)
	}
	v.ed.Undo()
	if len(v.ed.Doc.Palette) != 2 {
		t.Fatal("undo removes it")
	}
}

func TestShapesPreviewAndFilledToggle(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	v.assignTool(0, toolRect)
	p.frame(p.at(2, 2), []int{0}, nil)
	p.frame(p.at(8, 6), nil, nil)
	if p.px(8, 6) != pxRed || p.px(5, 4) != pxClear {
		t.Fatal("outline preview")
	}
	p.frame(p.at(4, 4), nil, nil) // dragged back: the preview shrinks
	if p.px(8, 6) != pxClear || p.px(4, 4) != pxRed {
		t.Fatal("preview follows")
	}
	p.frame(p.at(4, 4), nil, []int{0})
	p.frame(p.at(4, 4), nil, nil)
	if v.ed.Hist.Len() != 1 || p.count(pxRed) != 8 {
		t.Fatalf("one step, 3x3 outline = 8 pixels, got %d", p.count(pxRed))
	}
	v.filled = true
	v.assignTool(0, toolEllipse)
	p.drag(0, [2]int{8, 8}, [2]int{12, 12})
	if p.px(10, 10) != pxRed || p.px(8, 8) != pxClear {
		t.Fatal("filled ellipse")
	}
	// the endpoint is clamped to the image when released outside it
	v.assignTool(0, toolLine)
	p.frame(p.at(1, 14), []int{0}, nil)
	p.frame(image.Pt(390, 390), nil, []int{0})
	p.frame(image.Pt(390, 390), nil, nil)
	if p.px(15, 15) != pxRed {
		t.Fatal("endpoint outside the image must stay on the edge")
	}
}

func TestFillAndEyedropper(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.color = pxRed
	v.assignTool(0, toolFill)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if p.count(pxRed) != 64 || v.ed.Hist.Len() != 1 {
		t.Fatal("fill")
	}
	p.drag(0, [2]int{3, 3}, [2]int{3, 3}) // same color: nothing
	if v.ed.Hist.Len() != 1 {
		t.Fatal("no-op fill recorded")
	}
	v.color = pxBlack
	v.assignTool(0, toolPick)
	steps := v.ed.Hist.Len()
	p.drag(0, [2]int{0, 0}, [2]int{0, 0})
	if v.color != pxRed || v.ed.Hist.Len() != steps {
		t.Fatalf("eyedropper picks the index %d without a history step", v.color)
	}
}

func TestSelectionToolsAndMasking(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.assignTool(0, toolSelRect)
	p.drag(0, [2]int{4, 4}, [2]int{8, 6})
	if v.sel == nil || v.sel.Count() != 15 || v.ed.Hist.Len() != 0 {
		t.Fatal("rect selection is view state")
	}
	v.color = pxRed
	v.assignTool(0, toolPencil)
	p.drag(0, [2]int{0, 5}, [2]int{15, 5})
	if p.count(pxRed) != 5 || p.px(3, 5) != pxClear || p.px(4, 5) != pxRed {
		t.Fatalf("pencil is limited to the selection: %d", p.count(pxRed))
	}
	v.assignTool(0, toolFill)
	p.drag(0, [2]int{0, 0}, [2]int{0, 0}) // outside the selection
	if v.ed.Hist.Len() != 1 {
		t.Fatal("fill started outside")
	}
	// undo drops the selection
	s := p.s
	s.vimgUndo()
	if v.sel != nil {
		t.Fatal("undo must drop the selection")
	}
	p.frame(p.at(0, 0), nil, nil) // the interrupted gesture ends with the next idle frame
	// ellipse, wand, color
	v.assignTool(0, toolSelEllipse)
	p.drag(0, [2]int{0, 0}, [2]int{4, 4})
	if v.sel.Count() != 21 {
		t.Fatalf("ellipse %d", v.sel.Count())
	}
	v.assignTool(0, toolWand)
	p.drag(0, [2]int{10, 10}, [2]int{10, 10})
	if v.sel.Count() != 256 {
		t.Fatalf("wand on an empty layer selects everything: %d", v.sel.Count())
	}
	v.assignTool(0, toolPencil)
	v.color = pxBlack
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	v.assignTool(0, toolSelColor)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if v.sel.Count() != 1 {
		t.Fatalf("by index: %d", v.sel.Count())
	}
	// deselect and frame change drop it
	v.deselect()
	if v.sel != nil {
		t.Fatal("deselect")
	}
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	v.ed.AddFrame(1)
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, 0, 0, 0, 0, 3, 3)
	v.selectFrame(1)
	if v.sel != nil {
		t.Fatal("changing the frame drops the selection")
	}
}

func TestMoveSelectionByDragAndCrop(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{2, 2}, [2]int{3, 2})
	v.assignTool(0, toolSelRect)
	p.drag(0, [2]int{2, 2}, [2]int{3, 2})
	v.assignTool(0, toolMoveSel)
	steps := v.ed.Hist.Len()
	p.drag(0, [2]int{2, 2}, [2]int{5, 4}) // by (+3,+2)
	if v.ed.Hist.Len() != steps+1 || p.px(5, 4) != pxRed || p.px(6, 4) != pxRed || p.px(2, 2) != pxClear {
		t.Fatal("moved")
	}
	if v.sel == nil || !v.sel.Mask[4*16+5] || v.sel.Mask[2*16+2] {
		t.Fatal("the selection follows the pixels")
	}
	s := p.s
	// crop to the (rectangular) selection
	if !s.cropToSelection() || v.ed.Doc.W != 2 || v.ed.Doc.H != 1 || v.sel != nil {
		t.Fatalf("crop: %dx%d", v.ed.Doc.W, v.ed.Doc.H)
	}
	if p.px(0, 0) != pxRed || p.px(1, 0) != pxRed {
		t.Fatal("cropped content")
	}
	s.vimgUndo()
	if v.ed.Doc.W != 16 {
		t.Fatal("undo crop")
	}
	// a non-rectangular selection is refused without a change
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectEllipse, 0, 0, 0, 0, 5, 5)
	if s.cropToSelection() || v.ed.Doc.W != 16 {
		t.Fatal("ellipse crop")
	}
}

func TestNavigation(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	// middle button pans and never paints
	p.frame(image.Pt(200, 200), []int{2}, nil)
	p.frame(image.Pt(230, 210), nil, nil)
	p.frame(image.Pt(230, 210), nil, []int{2})
	p.frame(image.Pt(230, 210), nil, nil)
	if v.panX != 30 || v.panY != 10 || v.ed.Hist.Len() != 0 {
		t.Fatalf("middle pan %v,%v", v.panX, v.panY)
	}
	v.centerView()
	if v.panX != 0 || v.panY != 0 {
		t.Fatal("center")
	}
	p.frame(image.Pt(0, 0), nil, nil)
	// Space + left button pans
	p.frame(image.Pt(200, 200), []int{0}, nil, pin{space: true})
	p.frame(image.Pt(190, 200), nil, nil, pin{space: true})
	p.frame(image.Pt(190, 200), nil, []int{0})
	p.frame(image.Pt(190, 200), nil, nil)
	if v.panX != -10 || v.ed.Hist.Len() != 0 {
		t.Fatalf("space pan %v", v.panX)
	}
	// wheel: inverted by default, plain with the setting off
	v.centerView()
	p.frame(image.Pt(0, 0), nil, nil)
	p.frame(p.at(1, 1), nil, nil, pin{sx: 0, sy: 40})
	if v.panY != -40 {
		t.Fatalf("inverted scroll: %v", v.panY)
	}
	p.s.vimgPrefs.NoInvertScroll = true
	p.frame(p.at(1, 1), nil, nil, pin{sx: 20, sy: 0})
	if v.panX != 20 {
		t.Fatalf("plain scroll: %v", v.panX)
	}
	// scroll outside the view is ignored by the caller; Ctrl+wheel zooms
	z := v.zoom
	p.frame(p.at(1, 1), nil, nil, pin{ctrl: true, sy: 40})
	if !approx(v.zoom, z*vimgWheelZoom) {
		t.Fatalf("ctrl+wheel zoom %v", v.zoom)
	}
	v.setZoom(1000)
	if v.zoom != vimgMaxZoom {
		t.Fatal("max zoom")
	}
	v.setZoom(-3)
	if v.zoom != vimgMinZoom {
		t.Fatal("min zoom")
	}
}

func TestScrollInterruptsStrokeUntilFreshPress(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.frame(p.at(2, 2), []int{0}, nil)
	p.frame(p.at(3, 2), nil, nil)
	p.frame(p.at(3, 2), nil, nil, pin{sy: 5}) // scroll in the middle of a stroke
	n := p.count(pxRed)
	p.frame(p.at(6, 2), nil, nil) // still held: must not paint
	if p.count(pxRed) != n {
		t.Fatal("painting continued after the interruption")
	}
	p.frame(p.at(6, 2), nil, []int{0})
	p.frame(p.at(6, 2), nil, nil)
	if v.ed.Hist.Len() != 1 { // the part drawn before the scroll was cancelled, not committed
		t.Logf("history %d", v.ed.Hist.Len())
	}
	p.frame(p.at(8, 8), []int{0}, nil) // a fresh press paints again
	p.frame(p.at(8, 8), nil, []int{0})
	p.frame(p.at(8, 8), nil, nil)
	if p.px(8, 8) != pxRed {
		t.Fatal("fresh press")
	}
}

func TestPendingQuestionBlocksCanvas(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if err := p.s.newImage(4, 4); err != nil || v.pending == nil {
		t.Fatal("must ask")
	}
	before := p.count(pxRed)
	p.drag(0, [2]int{5, 5}, [2]int{6, 6})
	if p.count(pxRed) != before {
		t.Fatal("the canvas must not paint while the question is open")
	}
	p.s.vimgAnswer('c')
}

func TestHiddenLayerStillDrawsLikeEarlierEditor(t *testing.T) {
	// the earlier editor allowed drawing on a hidden layer (the result is just not visible)
	p := newPad(t, 8, 8)
	v := p.v()
	v.ed.SetLayerVisible(0, 0, false)
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if p.px(1, 1) != pxRed {
		t.Fatal("hidden layer")
	}
}

func TestColorPicker(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	n := len(v.ed.Doc.Palette)
	// an existing color is selected, not duplicated
	v.picker = editor.NewCandidate(v.ed.Doc.Palette[pxRed])
	v.syncHex()
	if err := v.commitPicker(); err != nil || v.color != pxRed || len(v.ed.Doc.Palette) != n {
		t.Fatalf("existing: %v %d %d", err, v.color, len(v.ed.Doc.Palette))
	}
	// a new color is added once, as an undo step, and selected
	v.picker.SetSV(0.3, 0.4)
	v.picker.Alpha = 200
	v.syncHex()
	if err := v.commitPicker(); err != nil || len(v.ed.Doc.Palette) != n+1 || v.color != n || v.ed.Hist.Len() != 1 {
		t.Fatalf("new: %v", err)
	}
	want := v.picker.RGBA()
	if v.ed.Doc.Palette[n] != want {
		t.Fatalf("%v != %v", v.ed.Doc.Palette[n], want)
	}
	if err := v.commitPicker(); err != nil || len(v.ed.Doc.Palette) != n+1 {
		t.Fatal("the same color must not be added twice")
	}
	v.ed.Undo()
	v.clamp()
	if len(v.ed.Doc.Palette) != n {
		t.Fatal("undo")
	}
	// hex typing
	v.setHex("#12345678")
	if v.picker.RGBA() != (color.NRGBA{0x12, 0x34, 0x56, 0x78}) {
		t.Fatal("hex")
	}
	v.setHex("#12345")
	if err := v.commitPicker(); err == nil {
		t.Fatal("an invalid hex must never commit")
	}
	// a full palette refuses
	for len(v.ed.Doc.Palette) < vimg.MaxPalette {
		v.ed.AddColor(color.NRGBA{1, 2, uint8(len(v.ed.Doc.Palette)), 255})
	}
	v.selectColor(4)
	v.setHex("#abcdef")
	steps := v.ed.Hist.Len()
	if err := v.commitPicker(); err == nil || v.color != 4 || v.ed.Hist.Len() != steps || len(v.ed.Doc.Palette) != vimg.MaxPalette {
		t.Fatalf("full palette: %v color %d", err, v.color)
	}
	if v.pickerHex != vimg.FormatColor(v.selectedRGBA()) {
		t.Fatal("the picker must show the brush color again")
	}
}

func TestSetColorRecolorsPixels(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	v.ed.SetColor(pxRed, color.NRGBA{1, 2, 3, 255})
	if v.ed.Doc.Flatten(0).NRGBAAt(1, 1) != (color.NRGBA{1, 2, 3, 255}) {
		t.Fatal("pixels follow the palette")
	}
}

func TestIconsExistAndDiffer(t *testing.T) {
	for st := iconStyle(0); st < numIconStyles; st++ {
		seen := map[string]vimgIcon{}
		for i := vimgIcon(0); i < numVimgIcons; i++ {
			img := iconBitmap(st, i)
			if img == nil {
				t.Fatalf("style %d icon %d: no file", st, i)
			}
			b := img.Bounds()
			n, key := 0, make([]byte, 0, b.Dx()*b.Dy())
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
						n++
						key = append(key, 1)
					} else {
						key = append(key, 0)
					}
				}
			}
			if n < 8 {
				t.Errorf("style %d icon %d has %d pixels", st, i, n)
			}
			if o, dup := seen[string(key)]; dup {
				t.Errorf("style %d: icons %d and %d are identical", st, i, o)
			}
			seen[string(key)] = i
		}
	}
	if int(numVimgIcons) != 21 {
		t.Fatalf("%d icons: 13 tools + 8 extras", numVimgIcons)
	}
}

func TestSelectionOutlineAndRuns(t *testing.T) {
	d, _ := vimg.New(4, 4)
	sel := editor.SelectRegion(d, editor.SelectRect, 0, 0, 1, 1, 2, 2)
	rect := image.Rect(0, 0, 40, 40)
	edges := (&vimgState{zoom: 10}).selectionEdges(sel, [2]int{}, rect, rect, 1000)
	if len(edges) != 8 { // a 2x2 block has 8 unit edges
		t.Fatalf("%d edges", len(edges))
	}
	moved := (&vimgState{zoom: 10}).selectionEdges(sel, [2]int{1, 0}, rect, rect, 1000)
	if len(moved) != 8 || moved[0] == edges[0] {
		t.Fatal("offset")
	}
	if len((&vimgState{zoom: 10}).selectionEdges(sel, [2]int{}, rect, image.Rect(100, 100, 200, 200), 100)) != 0 {
		t.Fatal("outside the view")
	}
	if len((&vimgState{zoom: 10}).selectionEdges(sel, [2]int{}, rect, rect, 3)) > 4 {
		t.Fatal("cap")
	}
	runs := regionRuns(editor.SelectRect, [2]int{1, 1}, [2]int{3, 2})
	if len(runs) != 2 || runs[0] != [3]int{1, 1, 3} {
		t.Fatalf("%v", runs)
	}
}

func TestPrefsPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d", "vimg.json")
	if p := loadVimgPrefs(path); p.NoInvertScroll {
		t.Fatal("default must be inverted")
	}
	if err := saveVimgPrefsTo(path, vimgPrefs{NoInvertScroll: true}); err != nil {
		t.Fatal(err)
	}
	if !loadVimgPrefs(path).NoInvertScroll {
		t.Fatal("saved value")
	}
	os.WriteFile(path, []byte("{broken"), 0o644)
	if loadVimgPrefs(path).NoInvertScroll {
		t.Fatal("a broken file means the default")
	}
	if loadVimgPrefs("").NoInvertScroll {
		t.Fatal("no path")
	}
}

func TestPlaybackFollowsAnimations(t *testing.T) {
	p := newPad(t, 2, 2)
	v := p.v()
	e := v.ed
	e.AddFrame(1)
	e.AddFrame(2)
	e.AddAnim(vimg.Anim{Name: "a", DurationMs: 100, Frames: []int{2, 0, 0, 1}})
	v.selectAnim(0)
	v.frame = 1
	if v.previewFrame() != 1 {
		t.Fatal("idle preview shows the edited frame")
	}
	p.s.vimgTogglePlay()
	if !v.playing || v.playAnim != 0 {
		t.Fatal("play the selected animation")
	}
	for ms, want := range map[int]int{0: 2, 99: 2, 100: 0, 250: 0, 300: 1, 399: 1, 400: 2} {
		v.playMs = ms
		if got := v.previewFrame(); got != want {
			t.Errorf("at %d ms: %d want %d", ms, got, want)
		}
	}
	v.playStep(50)
	p.s.vimgTogglePlay()
	if v.playing {
		t.Fatal("pause")
	}
	v.stopPlay()
	if v.previewFrame() != v.frame {
		t.Fatal("stop returns to the edited frame")
	}
	// without a selected animation all frames play at 100 ms
	v.animSel, v.playAnim = -1, -1
	v.playing, v.playMs = true, 250
	if v.previewFrame() != 2 {
		t.Fatal("all frames")
	}
	_ = time.Now
}

func TestParseSeq(t *testing.T) {
	if got, err := parseSeq("0, 1 ,2;2"); err != nil || len(got) != 4 || got[3] != 2 {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{"", " , ", "a", "1x", "1.5", "-"} {
		if _, err := parseSeq(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if formatSeq([]int{3, 1}) != "3, 1" {
		t.Fatal("format")
	}
}

func TestAnimSelectionFollowsEdits(t *testing.T) {
	s := newTestApp(t)
	v := openNew(t, s, 2, 2)
	e := v.ed
	for i := 0; i < 5; i++ {
		e.AddFrame(len(e.Doc.Frames))
	}
	e.AddAnim(vimg.Anim{Name: "a", DurationMs: 50, Frames: []int{0, 1}})
	e.AddAnim(vimg.Anim{Name: "b", DurationMs: 75, Frames: []int{2, 3, 4}})
	e.AddAnim(vimg.Anim{Name: "c", DurationMs: 50, Frames: []int{5}})
	v.selectAnim(1)
	v.playAnim, v.playAnimName = 1, "b"
	if v.animMs != 75 || v.animSeq != "2, 3, 4" {
		t.Fatal("form not filled")
	}
	e.DeleteFrame(3) // inside the selected animation: the form follows
	v.clamp()
	if v.animSel != 1 || v.animSeq != "2, 3" {
		t.Fatalf("sel %d form %q", v.animSel, v.animSeq)
	}
	e.Undo()
	v.clamp()
	if v.animSeq != "2, 3, 4" {
		t.Fatalf("undo: %q", v.animSeq)
	}
	e.Redo()
	v.clamp()
	if v.animSeq != "2, 3" {
		t.Fatal("redo")
	}
	e.RemoveAnim(0) // an earlier animation goes: the index shifts, the selection stays
	v.clamp()
	if v.animSel != 0 || v.animSelName != "b" || v.playAnim != 0 {
		t.Fatalf("sel %d (%s) play %d", v.animSel, v.animSelName, v.playAnim)
	}
	e.RemoveAnim(0)
	v.clamp()
	if v.animSel != -1 || v.playAnim != -1 {
		t.Fatal("stale selection kept")
	}
	e.Undo()
	v.clamp()
	if v.animSel != -1 {
		t.Fatal("undo must not select by itself")
	}
}

func TestAssignToolRejectsRemovedTools(t *testing.T) {
	p := newPad(t, 8, 8)
	v := p.v()
	v.assignTool(0, numVimgTools)
	v.assignTool(1, numVimgTools+1)
	if v.leftTool != toolPencil || v.rightTool != toolEraser {
		t.Fatalf("old Pan/Zoom ids: %v %v", v.leftTool, v.rightTool)
	}
}

func TestToolKeys(t *testing.T) {
	for k, want := range map[ebiten.Key]vimgTool{ebiten.KeyP: toolPencil, ebiten.KeyE: toolEraser, ebiten.KeyF: toolFill,
		ebiten.KeyL: toolLine, ebiten.KeyR: toolRect, ebiten.KeyI: toolPick, ebiten.KeyM: toolMoveSel, ebiten.KeyO: toolEllipse,
		ebiten.KeyS: toolSelRect, ebiten.KeyW: toolWand} {
		if got, ok := vimgToolKey(k); !ok || got != want {
			t.Errorf("key %v: %v %v", k, got, ok)
		}
	}
	for _, k := range []ebiten.Key{ebiten.KeyQ, ebiten.KeyH, ebiten.KeyZ} {
		if _, ok := vimgToolKey(k); ok {
			t.Fatalf("%v is not a tool", k)
		}
	}
	if _, ok := vimgToolKey(ebiten.KeyQ); ok {
		t.Fatal("Q is not a tool")
	}
}

func TestExportNeverOverwritesForeignPNG(t *testing.T) {
	s := newTestApp(t)
	mine := []byte("the user's own sprite.png")
	if err := os.WriteFile(filepath.Join(s.dir, "sprite.png"), mine, 0o644); err != nil {
		t.Fatal(err)
	}
	openNew(t, s, 4, 4)
	if s.exportVimgPNG() {
		t.Fatal("an image without a file has no place to put the PNG")
	}
	if !saveIn(t, s, "sprite.vimg") {
		t.Fatal("save")
	}
	if !s.exportVimgPNG() {
		t.Fatal("export")
	}
	read := func(n string) []byte { b, _ := os.ReadFile(filepath.Join(s.dir, n)); return b }
	if !bytes.Equal(read("sprite.png"), mine) {
		t.Fatal("overwrote a PNG the user did not export")
	}
	if len(read("sprite2.png")) == 0 {
		t.Fatal("export should have gone to sprite2.png")
	}
	s.vimg.ed.SetColor(0, color.NRGBA{1, 1, 1, 255}) // the image changes
	before := read("sprite2.png")
	if !s.exportVimgPNG() {
		t.Fatal("second export")
	}
	if bytes.Equal(before, read("sprite2.png")) {
		t.Fatal("own export file was not refreshed")
	}
	if !bytes.Equal(read("sprite.png"), mine) || len(read("sprite3.png")) != 0 {
		t.Fatal("a second export must reuse its own file only")
	}
	// an imported PNG: its .vimg is saved next to it and the export never touches the PNG
	var buf bytes.Buffer
	png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	hero := filepath.Join(s.dir, "hero.png")
	os.WriteFile(hero, buf.Bytes(), 0o644)
	s.vimg.ed.Hist.MarkSaved()
	if err := s.importPNG(hero); err != nil {
		t.Fatal(err)
	}
	if s.vimg.suggest != filepath.Join(s.dir, "hero.vimg") {
		t.Fatalf("suggested name %q", s.vimg.suggest)
	}
	if !saveIn(t, s, "hero.vimg") || !s.exportVimgPNG() {
		t.Fatal("save and export")
	}
	if got, _ := os.ReadFile(hero); !bytes.Equal(got, buf.Bytes()) {
		t.Fatal("export overwrote the imported PNG")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "hero2.png")); err != nil {
		t.Fatal("export of hero.vimg should be hero2.png")
	}
}

func dirtyPad(t *testing.T) *pad {
	p := newPad(t, 8, 8)
	p.v().color = pxRed
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if !p.v().dirty() {
		t.Fatal("not dirty")
	}
	return p
}

func TestDirtySwitchAsksForEveryPath(t *testing.T) {
	var pbuf bytes.Buffer
	png.Encode(&pbuf, image.NewNRGBA(image.Rect(0, 0, 2, 2)))
	other, _ := vimg.New(2, 2)
	odata, _ := vimg.Marshal(other)
	setup := func() *pad {
		p := dirtyPad(t)
		if !saveIn(t, p.s, "cur.vimg") {
			t.Fatal("setup save")
		}
		// the drawing after the save is the unsaved change
		p.v().color = pxRed
		p.drag(0, [2]int{3, 3}, [2]int{3, 3})
		os.WriteFile(filepath.Join(p.s.dir, "other.vimg"), odata, 0o644)
		os.WriteFile(filepath.Join(p.s.dir, "pic.png"), pbuf.Bytes(), 0o644)
		return p
	}
	acts := map[string]func(s *App){
		"open":    func(s *App) { s.openVimg(filepath.Join(s.dir, "other.vimg")) },
		"new":     func(s *App) { s.newImage(3, 3) },
		"convert": func(s *App) { s.openFile(filepath.Join(s.dir, "pic.png")) },
		"drop":    func(s *App) { s.openData("d.vimg", odata) },
	}
	for name, act := range acts {
		p := setup()
		s, v := p.s, p.v()
		cur, oldDoc := v.path, v.ed.Doc
		act(s)
		if s.vimg.path != cur || s.vimg.pending == nil {
			t.Fatalf("%s: must ask and keep the image", name)
		}
		s.vimgAnswer('c')
		if s.vimg.path != cur || s.vimg.pending != nil || !s.vimg.dirty() {
			t.Fatalf("%s: cancel", name)
		}
		act(s)
		s.vimgAnswer('d')
		if s.vimg.pending != nil || s.vimg.dirty() || (s.vimg.path == cur && name != "convert" && name != "new" && name != "drop") {
			t.Fatalf("%s: discard did not switch (%q)", name, s.vimg.path)
		}
		if s.vimg.ed.Doc == oldDoc {
			t.Fatalf("%s: the old image is still open", name)
		}
		back, _ := readVimg(cur)
		if back.At(0, 0, 3, 3) != pxClear {
			t.Fatalf("%s: discard saved the edit", name)
		}
	}
	p := setup()
	s := p.s
	cur := p.v().path
	s.openVimg(filepath.Join(s.dir, "other.vimg"))
	s.vimgAnswer('s')
	back, _ := readVimg(cur)
	if s.vimg.path != filepath.Join(s.dir, "other.vimg") || back.At(0, 0, 3, 3) != pxRed {
		t.Fatal("save and switch")
	}
	if !s.openVimg(cur) {
		t.Fatal("a clean image switches at once")
	}
}

func TestUntitledImageAsksForAName(t *testing.T) {
	p := dirtyPad(t) // never saved: no file name
	s := p.s
	if p.v().path != "" {
		t.Fatal("a new image has no file")
	}
	s.newImage(3, 3) // asks
	if s.vimg.pending == nil {
		t.Fatal("must ask")
	}
	s.vimgAnswer('s') // save: needs a name first
	if s.dlg == nil || s.dlg.kind != dlgSaveAs || s.dlg.after == nil {
		t.Fatal("the Save As dialog must open and carry the switch")
	}
	s.dlg.name = "first"
	s.commitSaveAs()
	if s.dlg != nil {
		t.Fatalf("dialog still open: %q", s.dlg.err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "first.vimg")); err != nil {
		t.Fatal("not saved with the .vimg extension added")
	}
	if s.vimg.ed.Doc.W != 3 || s.vimg.pending != nil || s.vimg.path != "" {
		t.Fatal("the switch must follow the save")
	}
}

func TestSaveCommitsActiveStroke(t *testing.T) {
	p := newPad(t, 16, 16)
	s, v := p.s, p.v()
	v.color = pxRed
	v.assignTool(0, toolLine)
	v.path = filepath.Join(s.dir, "line.vimg")
	p.frame(p.at(0, 0), []int{0}, nil)
	p.frame(p.at(7, 0), nil, nil) // the mouse is still down
	if v.drag == nil || v.drag.stroke == nil {
		t.Fatal("no stroke")
	}
	if !s.saveVimg() {
		t.Fatal("save")
	}
	back, _ := readVimg(v.path)
	if back.At(0, 0, 7, 0) != pxRed {
		t.Fatal("the line being drawn was not saved")
	}
	if v.dirty() {
		t.Fatal("dirty right after save")
	}
	p.frame(p.at(9, 0), nil, nil) // the gesture ends cleanly, no crash
	p.frame(p.at(9, 0), nil, []int{0})
	p.frame(p.at(9, 0), nil, nil)
}

func TestSizeLimitOnOpen(t *testing.T) {
	s := newTestApp(t)
	big := filepath.Join(s.dir, "big.vimg")
	os.WriteFile(big, bytes.Repeat([]byte(" "), vimg.MaxFileBytes+1), 0o644)
	if s.openVimg(big) {
		t.Fatal("oversized file opened")
	}
	if s.vimg.open() {
		t.Fatal("left a document open")
	}
	// a PNG that is too big is refused before it is decoded
	huge := image.NewGray(image.Rect(0, 0, vimg.MaxSide+1, 1))
	var buf bytes.Buffer
	png.Encode(&buf, huge)
	pngFile := filepath.Join(s.dir, "huge.png")
	os.WriteFile(pngFile, buf.Bytes(), 0o644)
	if s.openFile(pngFile) || s.vimg.open() {
		t.Fatal("oversized PNG imported")
	}
}

func TestStructureEditsDropTheSelection(t *testing.T) {
	p := newPad(t, 8, 8)
	s, v := p.s, p.v()
	sel := func() { v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, v.frame, v.layer, 0, 0, 3, 3) }
	for name, act := range map[string]func(){
		"add layer":    s.addLayer,
		"delete layer": s.deleteLayer,
		"add frame":    s.addFrame,
		"dup frame":    s.dupFrame,
		"delete frame": s.deleteFrame,
	} {
		sel()
		if v.sel == nil {
			t.Fatal("setup")
		}
		if name == "delete layer" { // needs two layers
			v.ed.AddLayer(v.frame, 1, "x")
			sel()
		}
		act()
		if v.sel != nil {
			t.Errorf("%s left a selection pointing at renumbered pixels", name)
		}
		p.frame(p.at(0, 0), nil, nil) // the interrupted gesture ends
	}
	// pixels after the edits are still drawable
	v.color = pxRed
	p.drag(0, [2]int{2, 2}, [2]int{2, 2})
	if p.px(2, 2) != pxRed {
		t.Fatal("pencil blocked by a stale selection")
	}
	// undo and redo drop it too
	sel()
	s.vimgUndo()
	if v.sel != nil {
		t.Fatal("undo")
	}
	sel()
	s.vimgRedo()
	if v.sel != nil {
		t.Fatal("redo")
	}
}

func TestMovingSelectionOffCanvasDeselects(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.drag(0, [2]int{14, 14}, [2]int{14, 14})
	v.assignTool(0, toolSelRect)
	p.drag(0, [2]int{14, 14}, [2]int{15, 15})
	v.assignTool(0, toolMoveSel)
	// the drag end is clamped to the image, so move in two steps beyond the edge
	p.drag(0, [2]int{14, 14}, [2]int{15, 15})
	p.drag(0, [2]int{14, 14}, [2]int{15, 15})
	if v.sel != nil {
		t.Fatalf("an empty selection must be dropped, got %d pixels", v.sel.Count())
	}
	v.assignTool(0, toolPencil)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if p.px(3, 3) != pxRed {
		t.Fatal("pencil blocked by an empty mask")
	}
}

func TestCloseCommitsTheStrokeFirst(t *testing.T) {
	p := newPad(t, 16, 16)
	s, v := p.s, p.v()
	v.color = pxRed
	p.frame(p.at(1, 1), []int{0}, nil)
	p.frame(p.at(5, 1), nil, nil) // the button is still down
	if v.dirty() {
		t.Fatal("setup: a stroke in progress is not recorded yet")
	}
	s.requestClose() // dirty: must ask, not close
	if s.quit || v.pending == nil {
		t.Fatal("closed over unsaved drawing")
	}
	s.vimgAnswer('c')
	if s.quit {
		t.Fatal("cancel closed the app")
	}
	s.requestClose()
	s.vimgAnswer('d')
	if !s.quit {
		t.Fatal("discard must close")
	}
	// a clean image closes at once
	p2 := newPad(t, 4, 4)
	p2.s.requestClose()
	if !p2.s.quit {
		t.Fatal("a clean image must close at once")
	}
	// no image at all
	s3 := newTestApp(t)
	s3.requestClose()
	if !s3.quit {
		t.Fatal("nothing open")
	}
}

func TestPendingQuestionBlocksThePanel(t *testing.T) {
	p := dirtyPad(t)
	s, v := p.s, p.v()
	s.ui = ui.New()
	s.w, s.h = 1200, 700
	s.newImage(3, 3) // asks
	if v.pending == nil {
		t.Fatal("setup")
	}
	l := layout.Compute(image.Pt(s.w, s.h), layout.Horizontal, layout.Mouse)
	frames := len(v.ed.Doc.Frames)
	layers := len(v.layers())
	color := v.color
	// click "+ Frame" (first button of the timeline), a tool and a swatch
	for _, pt := range []image.Point{
		image.Pt(l.Frames.Min.X+6+10, l.Frames.Min.Y+5+10),
		image.Pt(l.Tools.Min.X+10, l.Tools.Min.Y+10),
		image.Pt(l.Side.Min.X+20, l.Side.Min.Y+300),
	} {
		s.ui.MX, s.ui.MY, s.ui.Pressed = pt.X, pt.Y, true
		s.frame()
		s.ui.Pressed = false
	}
	if len(v.ed.Doc.Frames) != frames || len(v.layers()) != layers || v.color != color || v.leftTool != toolPencil {
		t.Fatal("the app reacted while the question was open")
	}
	if s.ui.Pressed {
		t.Fatal("input state must be restored")
	}
	s.vimgAnswer('c')
}

func TestRemovingTheOnlyTransparentColorSaysWhy(t *testing.T) {
	p := newPad(t, 8, 8)
	s, v := p.s, p.v()
	v.selectColor(0)
	n := len(v.ed.Doc.Palette)
	s.vimgFail(v.ed.RemoveColor(0))
	if len(v.ed.Doc.Palette) != n {
		t.Fatal("removed")
	}
	last := s.history[len(s.history)-1]
	if !bytes.Contains([]byte(last), []byte("transparent")) {
		t.Fatalf("status: %q", last)
	}
}

// ---- layouts and touch, without a window ----

// newUIApp is an app with a UI context, as the game loop would have it.
func newUIApp(t *testing.T, size image.Point) *App {
	t.Helper()
	s := newTestApp(t)
	s.ui = ui.New()
	s.w, s.h = size.X, size.Y
	return s
}

func TestConfirmButtonsPlacePrimaryActionOnRight(t *testing.T) {
	for _, r := range []image.Rectangle{image.Rect(10, 20, 310, 72), image.Rect(0, 0, 220, 24)} {
		cancel, confirm := confirmButtons(r)
		if !cancel.In(r) || !confirm.In(r) || cancel.Overlaps(confirm) || cancel.Max.X >= confirm.Min.X || confirm.Max.X != r.Max.X {
			t.Fatalf("cancel %v, confirm %v in %v", cancel, confirm, r)
		}
	}
}

func TestEveryLayoutDrawsEveryTab(t *testing.T) {
	sizes := []image.Point{{360, 800}, {800, 360}, {800, 1280}, {1280, 800}, {1920, 1080}, {720, 600}, {320, 320}}
	for _, sz := range sizes {
		for _, pref := range []layout.Pref{layout.Auto, layout.ForceHorizontal, layout.ForceVertical, layout.ForceCombined} {
			for _, touch := range []bool{false, true} {
				s := newUIApp(t, sz)
				s.pref, s.touchMode = pref, touch
				setMetrics(touch)
				s.frame() // nothing open
				if err := s.newImage(16, 16); err != nil {
					t.Fatal(err)
				}
				for _, tab := range []layout.Tab{layout.TabTools, layout.TabSide, layout.TabFrames, layout.TabAnims} {
					s.vimg.tab = tab
					s.frame()
				}
				s.dlg = &dialog{kind: dlgMenu}
				s.frame()
				s.askNew()
				s.dlg = nil
				s.askNew()
				s.frame()
				s.closeDialog()
				s.askOpen()
				s.frame()
				s.closeDialog()
				s.askSaveAs(nil)
				s.frame()
				if s.lay.OK && s.lay.Canvas.Empty() {
					t.Fatalf("%v %v: empty canvas", sz, pref)
				}
			}
		}
	}
	setMetrics(false)
}

func TestLayoutFollowsWindowSize(t *testing.T) {
	s := newUIApp(t, image.Pt(1280, 800))
	openNew(t, s, 8, 8)
	s.frame()
	if s.lay.Kind != layout.Horizontal {
		t.Fatalf("landscape tablet: %v", s.lay.Kind)
	}
	s.w, s.h = 800, 1280 // rotated
	s.frame()
	if s.lay.Kind != layout.Combined || s.lay.Dock != layout.DockBottom {
		t.Fatalf("portrait tablet: %v %v", s.lay.Kind, s.lay.Dock)
	}
	s.w, s.h = 360, 800
	s.frame()
	if s.lay.Kind != layout.Vertical {
		t.Fatalf("phone: %v", s.lay.Kind)
	}
	// a tab that the new layout does not have falls back to its first one
	s.vimg.tab = layout.TabTools
	s.w, s.h = 800, 1280
	s.frame()
	if s.vimg.tab != layout.TabSide {
		t.Fatalf("tab %v", s.vimg.tab)
	}
}

func TestTouchDrawsAndTwoFingersPanAndZoom(t *testing.T) {
	s := newUIApp(t, image.Pt(360, 800))
	openNew(t, s, 16, 16)
	v := &s.vimg
	v.zoom = 8
	v.color = pxRed
	step := func(ts ...input.Touch) {
		s.ui.Clear()
		s.handleTouches(ts)
		s.frame()
	}
	step()
	if s.touchMode {
		t.Fatal("touch mode must start off")
	}
	at := func(x, y int) image.Point {
		c := s.lay.Canvas
		r := v.canvasRect(c)
		return pixelCenter(v, r, x, y)
	}
	tp := func(id int, p image.Point) input.Touch { return input.Touch{ID: id, Pos: p} }
	px := func(x, y int) int { return v.ed.Doc.At(v.frame, v.layer, x, y) }

	// the first touch switches to the finger-sized controls (no frame yet)
	s.handleTouches([]input.Touch{tp(9, image.Pt(0, 0))})
	s.handleTouches(nil)
	step()
	v.zoom = 8 // the layout changed under the first fit
	step()
	// one finger draws a line, like a pressed and dragged mouse
	step(tp(1, at(1, 1)))
	if !s.touchMode {
		t.Fatal("a touch must switch to the finger-sized controls")
	}
	step(tp(1, at(1, 1)))
	step(tp(1, at(5, 1)))
	step()
	step()
	if px(1, 1) != pxRed || px(3, 1) != pxRed || px(5, 1) != pxRed || !v.dirty() {
		t.Fatalf("the line was not drawn: %d %d %d", px(1, 1), px(3, 1), px(5, 1))
	}
	saved := v.ed.Hist.CanUndo()
	if !saved || v.gesture != gestIdle {
		t.Fatalf("stroke not committed: %v gesture %v", saved, v.gesture)
	}

	// a second finger cancels the stroke it interrupts and pans / zooms
	before := v.ed.Hist.CanRedo()
	a, b := at(2, 6), at(10, 6)
	step(tp(1, a))
	step(tp(1, at(3, 6)))
	if px(2, 6) != pxRed {
		t.Fatal("the stroke should show while the first finger is down")
	}
	a3 := at(3, 6)
	step(tp(1, a3), tp(2, b))
	if px(2, 6) == pxRed || v.ed.Hist.CanRedo() != before {
		t.Fatal("the second finger must cancel the stroke")
	}
	panX := v.panX
	zoom := v.zoom
	step(tp(1, a3.Add(image.Pt(10, 0))), tp(2, b.Add(image.Pt(10, 0))))
	if v.panX != panX+10 {
		t.Fatalf("pan %v -> %v", panX, v.panX)
	}
	// spread the fingers to twice the distance
	mid := a3.Add(b).Div(2).Add(image.Pt(10, 0))
	d := b.Sub(a3).X
	step(tp(1, mid.Sub(image.Pt(d, 0))), tp(2, mid.Add(image.Pt(d, 0))))
	if v.zoom != zoom*2 {
		t.Fatalf("pinch zoom %v -> %v", zoom, v.zoom)
	}
	// lifting one finger never starts drawing with the other
	step(tp(2, mid))
	step(tp(2, mid.Add(image.Pt(3, 0))))
	if v.drag != nil || v.gesture == gestPaint {
		t.Fatal("the remaining finger drew")
	}
	step()
	step()
	if v.ed.Hist.CanRedo() != before {
		t.Fatal("history changed by the gesture")
	}

	// a tap on a tab of the panel switches it (the tap lands when the finger lifts)
	if v.ttab != layout.TTColor {
		t.Fatalf("first tab %v", v.ttab)
	}
	target := center(find(t, s, "tab Frames"))
	step(tp(7, target))
	step()
	if v.ttab != layout.TTFrames {
		t.Fatalf("tab %v, want %v", v.ttab, layout.TTFrames)
	}
	setMetrics(false)
}

func TestInsetLogical(t *testing.T) {
	for _, c := range []struct{ px, k, want int }{{0, 2, 0}, {-3, 2, 0}, {301, 1, 301}, {301, 2, 151}, {300, 3, 100}, {10, 0, 10}} {
		if got := insetLogical(c.px, c.k); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

func TestLiftForKeyboard(t *testing.T) {
	s := New(Options{})
	s.ui = &ui.Context{}
	s.w, s.h, s.k = 400, 800, 2
	softkb.Default.SetInset(600) // 300 logical
	defer softkb.Default.SetInset(0)
	s.liftForKeyboard(image.Rect(10, 600, 100, 620))
	if s.ui.Lift != 128 {
		t.Fatalf("lift %d", s.ui.Lift)
	}
	s.liftForKeyboard(image.Rect(10, 100, 100, 120))
	if s.ui.Lift != 0 {
		t.Fatalf("lift %d", s.ui.Lift)
	}
	s.liftForKeyboard(image.Rectangle{})
	if s.ui.Lift != 0 {
		t.Fatal("no field, no lift")
	}
}

// A click on "Open..." or "New..." of the empty screen opens a dialog in the
// middle of a frame; that frame must not call a restore function that was
// never made (it crashed at launch).
func TestDialogOpenedDuringFrame(t *testing.T) {
	s := newTestApp(t)
	s.ui = ui.New()
	s.w, s.h = 1200, 700
	opened := 0
	for y := 0; y < s.h; y += 12 {
		for x := 0; x < s.w; x += 12 {
			s.dlg = nil
			s.ui.MX, s.ui.MY, s.ui.Pressed = x, y, true
			s.frame()
			s.ui.Pressed = false
			if s.dlg != nil {
				opened++
			}
		}
	}
	if opened == 0 {
		t.Fatal("no click opened a dialog: the test does not exercise the case")
	}
}

// clickAt sends a one-frame left click at p, then frames without input.
func clickAt(s *App, p image.Point) {
	s.ui.Clear()
	s.ui.MX, s.ui.MY, s.ui.Pressed, s.ui.Down = p.X, p.Y, true, true
	s.frame()
}

func idleFrames(s *App, n int) {
	for i := 0; i < n; i++ {
		s.ui.Clear()
		s.frame()
	}
}

// menuButton is the centre of the bar's Menu button (the leftmost of the four
// buttons of the compact bar: Menu, Save, Undo, Redo).
func menuButton(s *App) image.Point {
	if s.touchMode && s.vimg.open() {
		for _, t := range s.targets {
			if t.name == "menu" {
				return image.Pt(t.r.Min.X+t.r.Dx()/2, t.r.Min.Y+t.r.Dy()/2)
			}
		}
	}
	bar := s.lay.Bar
	return image.Pt(bar.Max.X-6-(48+4)-(48+4)-(52+4)-56/2, bar.Min.Y+bar.Dy()/2)
}

func TestMenuStaysOpenAfterTheClickThatOpenedIt(t *testing.T) {
	s := newUIApp(t, image.Pt(360, 800))
	openNew(t, s, 16, 16)
	idleFrames(s, 2)
	p := menuButton(s)
	clickAt(s, p)
	if s.dlg == nil || s.dlg.kind != dlgMenu {
		t.Fatal("the click did not open the menu")
	}
	idleFrames(s, 5)
	if s.dlg == nil {
		t.Fatal("the menu closed by itself")
	}
	// a click outside the menu closes it
	clickAt(s, image.Pt(2, s.h-2))
	idleFrames(s, 2)
	if s.dlg != nil {
		t.Fatal("a click outside must close the menu")
	}
}

func TestPartialTwoFingerLiftKeepsTheCamera(t *testing.T) {
	s := newUIApp(t, image.Pt(360, 800))
	openNew(t, s, 16, 16)
	v := &s.vimg
	v.zoom = 8
	step := func(ts ...input.Touch) {
		s.ui.Clear()
		s.handleTouches(ts)
		s.frame()
	}
	step()
	c := s.lay.Canvas
	mid := c.Min.Add(c.Size().Div(2))
	a, b := mid.Sub(image.Pt(40, 0)), mid.Add(image.Pt(40, 0))
	step(input.Touch{ID: 1, Pos: a})
	step(input.Touch{ID: 1, Pos: a}, input.Touch{ID: 2, Pos: b})
	step(input.Touch{ID: 1, Pos: a.Add(image.Pt(0, 6))}, input.Touch{ID: 2, Pos: b.Add(image.Pt(0, 6))})
	px, py, zoom := v.panX, v.panY, v.zoom
	hist := v.ed.Hist.CanUndo()
	// finger 1 lifts first; finger 2 wanders toward the corner of the canvas
	for _, p := range []image.Point{b, b.Add(image.Pt(30, 30)), c.Max.Sub(image.Pt(3, 3)), c.Min.Add(image.Pt(3, 3))} {
		step(input.Touch{ID: 2, Pos: p})
		if v.panX != px || v.panY != py || v.zoom != zoom {
			t.Fatalf("camera moved: pan %v,%v zoom %v", v.panX, v.panY, v.zoom)
		}
		if v.drag != nil || v.gesture == gestPaint {
			t.Fatal("the remaining finger drew")
		}
	}
	step()
	step()
	if v.panX != px || v.panY != py || v.zoom != zoom || v.ed.Hist.CanUndo() != hist {
		t.Fatal("lifting the last finger changed the camera or left a stroke")
	}
	setMetrics(false)
}

func TestTouchModeHasOnlyTheLeftTool(t *testing.T) {
	for _, touch := range []bool{false, true} {
		s := newUIApp(t, image.Pt(360, 800))
		s.touchMode = touch
		setMetrics(touch)
		openNew(t, s, 16, 16)
		v := &s.vimg
		v.zoom = 8
		v.color = pxRed
		idleFrames(s, 2)
		// right tool is the eraser by default; right button over the canvas
		c := s.lay.Canvas
		r := v.canvasRect(c)
		p := pixelCenter(v, r, 3, 3)
		// first draw red with the left button
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.Pressed, s.ui.Down = p.X, p.Y, true, true
		s.frame()
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.Released = p.X, p.Y, true
		s.frame()
		if v.ed.Doc.At(v.frame, v.layer, 3, 3) != pxRed {
			t.Fatalf("touch=%v: left did not draw", touch)
		}
		// the right button: erases on the desktop, nothing in touch mode
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.RightPressed, s.ui.RightDown = p.X, p.Y, true, true
		s.frame()
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.RightReleased = p.X, p.Y, true
		s.frame()
		erased := v.ed.Doc.At(v.frame, v.layer, 3, 3) != pxRed
		if erased == touch {
			t.Fatalf("touch=%v: right button erased=%v", touch, erased)
		}
		// right-click on a tool icon does not assign the right tool in touch mode
		rt := v.rightTool
		changed := false
		for y := s.lay.Panel.Min.Y; y < s.lay.Panel.Max.Y; y += 6 {
			for x := s.lay.Panel.Min.X; x < s.lay.Panel.Max.X; x += 6 {
				s.ui.Clear()
				s.ui.MX, s.ui.MY, s.ui.RightPressed = x, y, true
				s.frame()
				changed = changed || v.rightTool != rt
			}
		}
		if touch == changed {
			t.Fatalf("touch=%v: right tool changed=%v", touch, changed)
		}
		setMetrics(false)
	}
}

// newTouchApp is a touch-mode app of the given size (a phone) with the prefs
// kept in the app's folder.
func newTouchApp(t *testing.T, size image.Point, prefs string) *App {
	t.Helper()
	dir := t.TempDir()
	s := New(Options{Dir: dir, Touch: true, PrefsFile: prefs})
	s.ui = ui.New()
	s.w, s.h = size.X, size.Y
	t.Cleanup(func() { setMetrics(false) })
	idleFrames(s, 2)
	return s
}

// clickUntil clicks a grid of points of the window until ok reports true.
func clickUntil(t *testing.T, s *App, y0 int, what string, ok func() bool) {
	t.Helper()
	for y := y0; y < s.h; y += 6 {
		for x := 4; x < s.w; x += 8 {
			clickAt(s, image.Pt(x, y))
			idleFrames(s, 1)
			if ok() {
				return
			}
		}
	}
	t.Fatalf("no click reached: %s", what)
}

func TestTouchStartPageAndDialogsAreFullScreenPages(t *testing.T) {
	s := newTouchApp(t, image.Pt(360, 800), "")
	if !s.touchMode || vimgBtnH != 36 {
		t.Fatal("touch metrics expected")
	}
	// Open leads to a browser page whose Back button returns to the start page
	clickAt(s, image.Pt(90, 90)) // the Open button of the start page
	if s.dlg == nil || s.dlg.kind != dlgOpen {
		t.Fatal("Open did not open the browser page")
	}
	idleFrames(s, 3)
	if s.dlg == nil {
		t.Fatal("the page closed by itself")
	}
	body, _ := s.pageHead(image.Rect(0, 0, s.w, s.h), "x", "Back")
	if body.Dx() != s.w {
		t.Fatalf("a page must span the screen: %v", body)
	}
	clickAt(s, image.Pt(30, 26)) // Back
	idleFrames(s, 1)
	if s.dlg != nil {
		t.Fatal("Back must close the page")
	}
	// New: a click outside fields does not close it; Create makes the image
	s.dlg = nil
	clickAt(s, image.Pt(270, 90)) // New
	if s.dlg == nil || s.dlg.kind != dlgNew {
		t.Fatal("New did not open")
	}
	idleFrames(s, 3)
	if s.dlg == nil {
		t.Fatal("New page closed by itself")
	}
	clickAt(s, image.Pt(270, 230)) // Create is the right-hand action
	if !s.vimg.open() {
		t.Fatal("Create did not make an image")
	}
	if s.dlg != nil || s.vimg.ed.Doc.W != s.vimg.ed.Doc.H {
		t.Fatalf("create: dlg=%v", s.dlg)
	}
	// Menu: opens on the Menu button, stays, taps outside controls do not close
	// it (only Back does)
	idleFrames(s, 2)
	clickAt(s, menuButton(s))
	if s.dlg == nil || s.dlg.kind != dlgMenu {
		t.Fatal("Menu did not open")
	}
	idleFrames(s, 4)
	if s.dlg == nil {
		t.Fatal("Menu closed by itself")
	}
	clickAt(s, image.Pt(s.w-3, s.h-3))
	idleFrames(s, 1)
	if s.dlg == nil {
		t.Fatal("a tap beside the items must not close the menu page")
	}
	clickAt(s, image.Pt(30, 26))
	idleFrames(s, 1)
	if s.dlg != nil {
		t.Fatal("Back must close the menu")
	}
	// Save As is a page too
	s.askSaveAs(nil)
	idleFrames(s, 2)
	clickAt(s, image.Pt(30, 26))
	idleFrames(s, 1)
	if s.dlg != nil {
		t.Fatal("Back must close Save As")
	}
}

func TestTouchPagesFitEverySize(t *testing.T) {
	for _, sz := range []image.Point{{360, 800}, {800, 360}, {320, 320}, {1280, 800}} {
		s := newTouchApp(t, sz, "")
		openNew(t, s, 8, 8)
		for _, k := range []dialogKind{dlgMenu, dlgNew, dlgOpen, dlgSaveAs} {
			s.dlg = &dialog{kind: k}
			s.dlg.setDir(s.dir)
			idleFrames(s, 2)
		}
		s.vimg.pending = &vimgPending{what: "closing", run: func() {}}
		s.dlg = nil
		idleFrames(s, 2)
		s.vimg.pending = nil
		idleFrames(s, 1)
	}
}

func TestTouchQuestionIsAPage(t *testing.T) {
	s := newTouchApp(t, image.Pt(360, 800), "")
	v := openNew(t, s, 8, 8)
	ran := false
	st, err := v.ed.BeginStroke(0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	st.Fill(0, 0, pxRed)
	st.Commit()
	idleFrames(s, 1)
	if !v.dirty() {
		t.Fatal("not dirty")
	}
	if s.vimgGuard("closing", func() { ran = true }) {
		t.Fatal("must ask")
	}
	idleFrames(s, 3)
	if v.pending == nil {
		t.Fatal("the question went away by itself")
	}
	// Cancel is left, Discard is in the middle, Save is right.
	clickAt(s, image.Pt(60, 150))
	idleFrames(s, 1)
	if v.pending != nil || ran {
		t.Fatal("Cancel must drop the question without running")
	}
	s.vimgGuard("closing", func() { ran = true })
	idleFrames(s, 1)
	clickAt(s, image.Pt(180, 150)) // Discard
	idleFrames(s, 1)
	if v.pending != nil || !ran {
		t.Fatal("Discard must run the action")
	}
}

func TestTouchStartPageListsRecentFiles(t *testing.T) {
	prefs := filepath.Join(t.TempDir(), "p.json")
	s := newTouchApp(t, image.Pt(360, 800), prefs)
	openNew(t, s, 8, 8)
	if !saveIn(t, s, "robot.vimg") {
		t.Fatal("save")
	}
	file := filepath.Join(s.dir, "robot.vimg")
	if got := loadVimgPrefs(prefs).Recent; len(got) != 1 || got[0] != file {
		t.Fatalf("recent %v", got)
	}
	// a fresh start shows it and a tap opens it
	s2 := New(Options{Dir: s.dir, Touch: true, PrefsFile: prefs})
	s2.ui = ui.New()
	s2.w, s2.h = 360, 800
	idleFrames(s2, 2)
	if len(s2.recent) != 1 {
		t.Fatalf("recent shown: %v", s2.recent)
	}
	clickUntil(t, s2, 130, "recent file", func() bool { return s2.vimg.open() })
	if s2.vimg.path != file {
		t.Fatalf("opened %q", s2.vimg.path)
	}
	// deleted files are not offered; the list is capped
	os.Remove(file)
	for i := 0; i < 12; i++ {
		s2.noteRecent(filepath.Join(s.dir, "x"+string(rune('a'+i))+".vimg"))
	}
	if n := len(s2.vimgPrefs.Recent); n != maxRecent {
		t.Fatalf("recent kept %d", n)
	}
	if n := len(s2.recentFiles()); n != 0 {
		t.Fatalf("missing files listed: %d", n)
	}
}

// fakeHost is a host-side exporter for the tests.
type fakeHost struct {
	replies []string // one per call; the last one repeats
	names   []string
	data    [][]byte
}

func (f *fakeHost) ExportPNG(name string, data []byte) string {
	f.names = append(f.names, name)
	f.data = append(f.data, data)
	i := len(f.names) - 1
	if i >= len(f.replies) {
		i = len(f.replies) - 1
	}
	return f.replies[i]
}

func TestHostExport(t *testing.T) {
	s := newTestApp(t)
	h := &fakeHost{replies: []string{"Pictures/Vimg/sprite.png"}}
	s.SetExporter(h)
	openNew(t, s, 4, 4)
	if !saveIn(t, s, "sprite.vimg") || !s.exportVimgPNG() {
		t.Fatal("export")
	}
	if len(h.names) != 1 || h.names[0] != "sprite.png" {
		t.Fatalf("host calls %v", h.names)
	}
	if img, err := png.Decode(bytes.NewReader(h.data[0])); err != nil || img.Bounds().Dx() != 4 {
		t.Fatalf("png: %v", err)
	}
	if !strings.Contains(s.msg, "to Pictures/Vimg/sprite.png") {
		t.Fatalf("status %q", s.msg)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "sprite.png")); err == nil {
		t.Fatal("nothing must be written next to the document")
	}
	// sheet through the host too; an unsaved image needs no file
	s.vimg.ed.AddFrame(1)
	s.vimgPrefs.Export.Format = "sheet"
	if !s.exportVimgPNG() || !strings.Contains(s.msg, "sheet of 2 frames") {
		t.Fatalf("sheet: %q", s.msg)
	}
	if img, _ := png.Decode(bytes.NewReader(h.data[1])); img.Bounds().Dx() != 8 {
		t.Fatal("sheet width")
	}
	s.vimg.force = true
	openNew(t, s, 2, 2)
	if !s.exportVimgPNG() || h.names[2] != "untitled.png" {
		t.Fatalf("untitled: %v", h.names)
	}
}

func TestHostExportError(t *testing.T) {
	s := newTestApp(t)
	s.SetExporter(&fakeHost{replies: []string{"error: disk full"}})
	openNew(t, s, 4, 4)
	if s.exportVimgPNG() || !strings.Contains(s.msg, "Export failed: disk full") {
		t.Fatalf("status %q", s.msg)
	}
}

func TestHostExportPermission(t *testing.T) {
	s := newTestApp(t)
	h := &fakeHost{replies: []string{"permission:", "Pictures/Vimg/sprite.png"}}
	s.SetExporter(h)
	openNew(t, s, 4, 4)
	if s.exportVimgPNG() || !s.exportWait || !strings.Contains(s.msg, "permission") {
		t.Fatalf("first export: %q", s.msg)
	}
	// granted: the export repeats by itself
	s.ExportPermission(true)
	s.pollExportPermission()
	if len(h.names) != 2 || s.exportWait || !strings.Contains(s.msg, "Exported") {
		t.Fatalf("after grant: calls %d, %q", len(h.names), s.msg)
	}
	// denied: a clear message, no retry
	h2 := &fakeHost{replies: []string{"permission:"}}
	s.SetExporter(h2)
	s.exportVimgPNG()
	s.ExportPermission(false)
	s.pollExportPermission()
	if len(h2.names) != 1 || s.exportWait || !strings.Contains(s.msg, "No storage permission") {
		t.Fatalf("after refusal: calls %d, %q", len(h2.names), s.msg)
	}
	// an answer nobody waits for does nothing
	s.ExportPermission(true)
	s.pollExportPermission()
	if len(h2.names) != 1 {
		t.Fatal("retry without a waiting export")
	}
}
