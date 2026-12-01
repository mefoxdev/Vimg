package app

import (
	"image"
	"path/filepath"
	"testing"

	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
)

func TestBrushDefaultsAndClamp(t *testing.T) {
	s := newTestApp(t)
	if b := s.brush(); b.Size != 1 || b.Round || b.Perfect || b.Sym != editor.SymNone {
		t.Fatalf("default brush %+v", b)
	}
	s.brushSize(-5)
	if s.brush().Size != 1 {
		t.Fatal("size below 1")
	}
	s.brushSize(100)
	if s.brush().Size != editor.MaxBrush {
		t.Fatalf("size %d above the maximum", s.brush().Size)
	}
	s.brushSize(-1)
	if s.brush().Size != editor.MaxBrush-1 {
		t.Fatal("[ lowers the size by one")
	}
	for i, want := range []editor.Symmetry{editor.SymV, editor.SymH, editor.SymBoth, editor.SymNone} {
		s.cycleSymmetry()
		if s.brush().Sym != want {
			t.Fatalf("symmetry step %d: %v", i, s.brush().Sym)
		}
	}
}

func TestBrushSettingsArePersisted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "vimg.json")
	s := New(Options{PrefsFile: file})
	s.setBrush(editor.Brush{Size: 5, Round: true, Perfect: true, Sym: editor.SymBoth})
	s.toggleDither()
	r := New(Options{PrefsFile: file})
	if b := r.brush(); b.Size != 5 || !b.Round || !b.Perfect || b.Sym != editor.SymBoth || !r.vimgPrefs.Dither {
		t.Fatalf("after restart: %+v dither %v", b, r.vimgPrefs.Dither)
	}
	// loaded values are validated
	s.vimgPrefs.Brush = editor.Brush{Size: 99, Sym: 7}
	s.saveVimgPrefs()
	if b := New(Options{PrefsFile: file}).brush(); b.Size != editor.MaxBrush || b.Sym != editor.SymBoth {
		t.Fatalf("invalid values not normalized: %+v", b)
	}
}

func TestBrushPencilSizeSelectionAndUndo(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.s.setBrush(editor.Brush{Size: 3})
	p.drag(0, [2]int{5, 5}, [2]int{8, 5})
	if p.count(pxRed) != 18 || v.ed.Hist.Len() != 1 { // 6 wide x 3 high
		t.Fatalf("%d red pixels, %d steps", p.count(pxRed), v.ed.Hist.Len())
	}
	p.s.setBrush(editor.Brush{Size: 5, Round: true})
	p.drag(0, [2]int{12, 12}, [2]int{12, 12})
	if p.count(pxRed) != 18+21 {
		t.Fatalf("round 5 brush: %d red pixels", p.count(pxRed))
	}
	v.ed.Undo()
	v.ed.Undo()
	if p.count(pxRed) != 0 {
		t.Fatal("undo")
	}
	// the selection mask still limits the writes
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, v.frame, v.layer, 0, 0, 5, 5)
	p.s.setBrush(editor.Brush{Size: 8})
	p.drag(0, [2]int{4, 4}, [2]int{4, 4})
	if p.count(pxRed) != 25 || p.px(6, 6) != pxClear {
		t.Fatalf("brush through the mask: %d pixels", p.count(pxRed))
	}
}

func TestBrushEraserSizeAndSymmetry(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	v.assignTool(0, toolFill)
	p.drag(0, [2]int{0, 0}, [2]int{0, 0})
	p.s.setBrush(editor.Brush{Size: 2, Sym: editor.SymV})
	v.assignTool(0, toolEraser)
	p.drag(0, [2]int{3, 3}, [2]int{3, 3})
	if p.count(pxClear) != 8 || p.px(3, 3) != pxClear || p.px(12, 3) != pxClear || p.px(4, 4) != pxClear {
		t.Fatalf("mirrored 2x2 eraser: %d cleared", p.count(pxClear))
	}
}

func TestBrushPixelPerfectOnlyForPencil(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.s.setBrush(editor.Brush{Size: 1, Perfect: true})
	p.drag(0, [2]int{2, 2}, [2]int{3, 2}, [2]int{3, 3})
	if p.px(3, 2) != pxClear || p.px(2, 2) != pxRed || p.px(3, 3) != pxRed || v.ed.Hist.Len() != 1 {
		t.Fatalf("corner of the L must go: %d pixels", p.count(pxRed))
	}
	p.s.setBrush(editor.Brush{Size: 1})
	p.drag(0, [2]int{8, 2}, [2]int{9, 2}, [2]int{9, 3})
	if p.count(pxRed) != 5 {
		t.Fatalf("without the option the L stays: %d", p.count(pxRed))
	}
	// the eraser never uses it
	p.s.setBrush(editor.Brush{Size: 1, Perfect: true})
	if p.s.brushFor(toolEraser).Perfect || !p.s.brushFor(toolPencil).Perfect {
		t.Fatal("pixel-perfect belongs to the pencil")
	}
	// brush size 2 turns it off inside the editor
	p.s.setBrush(editor.Brush{Size: 2, Perfect: true})
	p.drag(0, [2]int{12, 12}, [2]int{13, 12}, [2]int{13, 13})
	if p.px(13, 12) != pxRed {
		t.Fatal("pixel-perfect applies only at size 1")
	}
}

func TestBrushLeavingTheCanvasDoesNotConnect(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.s.setBrush(editor.Brush{Size: 1, Perfect: true})
	p.frame(p.at(1, 8), []int{0}, nil)
	p.frame(image.Pt(5, 5), nil, nil) // outside the canvas
	p.frame(p.at(14, 8), nil, nil)
	p.frame(p.at(14, 8), nil, []int{0})
	p.frame(p.at(14, 8), nil, nil)
	if p.count(pxRed) != 2 {
		t.Fatalf("a re-entry must not draw a connecting line: %d pixels", p.count(pxRed))
	}
}

func TestSymmetryShapesAndOneUndoStep(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.s.setBrush(editor.Brush{Sym: editor.SymBoth})
	for _, d := range []struct {
		tool vimgTool
		a, b [2]int
	}{{toolPencil, [2]int{0, 0}, [2]int{3, 1}}, {toolLine, [2]int{5, 0}, [2]int{7, 3}},
		{toolRect, [2]int{1, 4}, [2]int{4, 7}}, {toolEllipse, [2]int{5, 5}, [2]int{7, 7}}} {
		v.assignTool(0, d.tool)
		p.drag(0, d.a, d.b)
	}
	v.filled = true
	v.assignTool(0, toolRect)
	p.drag(0, [2]int{2, 5}, [2]int{3, 6})
	if v.ed.Hist.Len() != 5 {
		t.Fatalf("%d undo steps, want one per drag", v.ed.Hist.Len())
	}
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if p.px(x, y) != p.px(15-x, y) || p.px(x, y) != p.px(x, 15-y) {
				t.Fatalf("not symmetric at %d,%d", x, y)
			}
		}
	}
	// a shape preview follows the drag, mirrored, and is one stroke
	p = newPad(t, 16, 16)
	v = p.v()
	v.color = pxRed
	p.s.setBrush(editor.Brush{Sym: editor.SymH})
	v.filled = false
	v.assignTool(0, toolLine)
	before := p.count(pxRed)
	p.frame(p.at(0, 0), []int{0}, nil)
	p.frame(p.at(5, 0), nil, nil)
	if p.px(5, 15) != pxRed || p.px(0, 15) != pxRed {
		t.Fatal("mirrored preview")
	}
	p.frame(p.at(5, 0), nil, []int{0})
	p.frame(p.at(5, 0), nil, nil)
	if p.count(pxRed) != before+12 || v.ed.Hist.Len() != 1 {
		t.Fatalf("mirrored line: %d pixels (was %d), %d steps", p.count(pxRed), before, v.ed.Hist.Len())
	}
	// Esc / cancel mid-drag leaves nothing behind
	steps, pixels := v.ed.Hist.Len(), p.count(pxRed)
	p.frame(p.at(0, 4), []int{0}, nil)
	p.frame(p.at(8, 4), nil, nil)
	v.cancelDrag()
	p.frame(p.at(8, 4), nil, []int{0})
	if v.ed.Hist.Len() != steps || p.count(pxRed) != pixels {
		t.Fatal("cancel must undo the mirrored pixels too")
	}
}

func TestSymmetryDoesNotMirrorFill(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	p.s.setBrush(editor.Brush{Sym: editor.SymBoth})
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, v.frame, v.layer, 0, 0, 3, 3)
	v.assignTool(0, toolFill)
	p.drag(0, [2]int{1, 1}, [2]int{1, 1})
	if p.count(pxRed) != 16 {
		t.Fatalf("the bucket fills the area under the cursor only: %d", p.count(pxRed))
	}
}

func TestDitherFillUsesPreviousColor(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.selectColor(pxBlack)
	v.selectColor(pxRed) // black is now the second color
	v.filled = true
	p.s.toggleDither()
	v.assignTool(0, toolRect)
	p.drag(0, [2]int{2, 2}, [2]int{5, 5})
	if p.count(pxRed) != 8 || p.count(pxBlack) != 8 || p.px(2, 2) != pxRed || p.px(3, 2) != pxBlack {
		t.Fatalf("checkerboard: %d red %d black", p.count(pxRed), p.count(pxBlack))
	}
	if v.ed.Hist.Len() != 1 {
		t.Fatal("one step")
	}
	// the outline ignores dither; switching it off gives a solid fill
	v.filled = false
	p.drag(0, [2]int{8, 8}, [2]int{10, 10})
	if p.count(pxBlack) != 8 {
		t.Fatal("outline must not be dithered")
	}
	v.filled = true
	p.s.toggleDither()
	p.drag(0, [2]int{11, 1}, [2]int{13, 3})
	if p.px(12, 2) != pxRed || p.px(12, 1) != pxRed || p.px(11, 1) != pxRed {
		t.Fatal("solid fill")
	}
	// without a previous color the second color is the transparent one
	p2 := newPad(t, 8, 8)
	p2.v().color = pxRed
	p2.v().filled = true
	p2.s.toggleDither()
	p2.v().assignTool(0, toolRect)
	p2.drag(0, [2]int{0, 0}, [2]int{3, 3})
	if p2.count(pxRed) != 8 {
		t.Fatalf("dither with the transparent color: %d", p2.count(pxRed))
	}
}

// The touch interface reaches every new control: the toggles in the tool
// column and the size buttons in the More tab; cells stay 48 dp.
func TestTouchBrushControls(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 640), layout.Auto, false)
	v := &s.vimg
	if s.tl.ToolCell != 48 {
		t.Fatalf("tool cells are %d", s.tl.ToolCell)
	}
	max := float64(s.tl.ToolContent(int(numVimgTools)+numToolExtras) - s.tl.Tools.Dy())
	v.toolScr.Set(max, max)
	idleFrames(s, 2)
	for name, check := range map[string]func() bool{
		"tool round brush":   func() bool { return s.brush().Round },
		"tool pixel perfect": func() bool { return s.brush().Perfect },
		"tool symmetry":      func() bool { return s.brush().Sym == editor.SymV },
		"tool dither":        func() bool { return s.vimgPrefs.Dither },
	} {
		r := find(t, s, name)
		if r.Dy() < 44 {
			t.Errorf("%s: cell is %d high", name, r.Dy())
		}
		tap(s, center(r))
		if !check() {
			t.Errorf("%s did not change its setting", name)
		}
	}
	// More tab: size buttons
	v.ttab = layout.TTMore
	idleFrames(s, 2)
	tapMore := func(name string) {
		t.Helper()
		for off := 0; off < 4000; off += 40 {
			v.moreScr.Set(float64(off), 4000)
			idleFrames(s, 1)
			for _, a := range s.targets {
				if a.name == "more "+name && a.r.Dx() >= 70 {
					tap(s, center(a.r))
					return
				}
			}
		}
		t.Fatalf("no reachable More button %q", name)
	}
	tapMore("brush bigger")
	tapMore("brush bigger")
	if s.brush().Size != 3 {
		t.Fatalf("size %d after two taps on Brush +", s.brush().Size)
	}
	tapMore("brush smaller")
	if s.brush().Size != 2 {
		t.Fatalf("size %d", s.brush().Size)
	}
	tapMore("brush size") // back to 1
	if s.brush().Size != 1 {
		t.Fatalf("size %d after reset", s.brush().Size)
	}
	tapMore("symmetry")
	if s.brush().Sym != editor.SymH {
		t.Fatal("symmetry in More")
	}
	// a finger draws with the brush
	s.setBrush(editor.Brush{Size: 3, Sym: editor.SymV})
	v.ttab = layout.TTColor
	idleFrames(s, 2)
	v.leftTool, v.color = toolPencil, pxRed
	c := v.canvasRect(s.tl.Canvas)
	pos := pixelCenter(v, c, 3, 8)
	s.ui.Clear()
	s.handleTouches([]input.Touch{{ID: 1, Pos: pos}})
	s.frame()
	s.ui.Clear()
	s.handleTouches(nil)
	s.frame()
	n := 0
	for _, px := range v.layers()[v.layer].Pix {
		if int(px) == pxRed {
			n++
		}
	}
	if n != 18 {
		t.Fatalf("a touch with a 3x3 brush and symmetry drew %d pixels, want 18", n)
	}
}
