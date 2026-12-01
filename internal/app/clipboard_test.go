package app

import (
	"image"
	"strings"
	"testing"

	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/layout"
)

func TestCopyPasteDuplicateCut(t *testing.T) {
	s := newTestApp(t)
	v := openNew(t, s, 8, 8)
	pix := v.ed.Doc.Frames[0].Layers[0].Pix
	pix[0], pix[1] = pxRed, 2
	s.copySelection() // nothing selected
	if v.clip != nil || !strings.Contains(s.msg, "select") {
		t.Fatalf("copy without selection: %q", s.msg)
	}
	s.pasteClip()
	if v.sel != nil || v.ed.Hist.Len() != 0 {
		t.Fatal("paste of an empty clipboard must do nothing")
	}
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, 0, 0, 0, 0, 1, 0)
	s.copySelection()
	if v.clip == nil || v.clip.W != 2 || v.ed.Hist.Len() != 0 {
		t.Fatal("copy")
	}
	// paste: at the selection's corner; the pasted pixels are selected and the move tool is armed
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, 0, 0, 3, 3, 3, 3)
	s.pasteClip()
	if pix[3*8+3] != pxRed || pix[3*8+4] != 2 || v.sel.Count() != 2 || v.leftTool != toolMoveSel || v.ed.Hist.Len() != 1 {
		t.Fatalf("paste: %v tool=%v", pix, v.leftTool)
	}
	// duplicate
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, 0, 0, 0, 0, 1, 0)
	s.duplicateSelection()
	if pix[2] != pxRed || pix[3] != 2 || v.sel.Count() != 2 || v.ed.Hist.Len() == 1 {
		t.Fatalf("duplicate: %v", pix[:8])
	}
	// cut
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, 0, 0, 0, 0, 1, 0)
	n := v.ed.Hist.Len()
	s.cutSelection()
	if pix[0] != 0 || pix[1] != 0 || v.clip.W != 2 || v.ed.Hist.Len() != n+1 {
		t.Fatalf("cut: %v", pix[:4])
	}
	v.ed.Undo()
	if pix[0] != pxRed {
		t.Fatal("undo of cut")
	}
}

func TestCutRefusedWithoutTransparentColor(t *testing.T) {
	s := newTestApp(t)
	v := openNew(t, s, 4, 4)
	for i := range v.ed.Doc.Palette {
		v.ed.Doc.Palette[i].A = 255
	}
	v.ed.Doc.Frames[0].Layers[0].Pix[0] = pxRed
	v.sel = editor.SelectAll(v.ed.Doc, 0, 0)
	s.cutSelection()
	if v.clip != nil || v.ed.Hist.Len() != 0 || v.ed.Doc.Frames[0].Layers[0].Pix[0] != pxRed || !strings.Contains(s.msg, "transparent") {
		t.Fatalf("cut: %q", s.msg)
	}
	s.copySelection()
	if v.clip == nil {
		t.Fatal("copy needs no transparent color")
	}
}

func TestResizeAndScaleDialogs(t *testing.T) {
	s := newTestApp(t)
	s.askResize()
	if s.dlg != nil {
		t.Fatal("no dialog without an image")
	}
	v := openNew(t, s, 4, 4)
	v.ed.Doc.Frames[0].Layers[0].Pix[0] = pxRed
	v.sel = editor.SelectAll(v.ed.Doc, 0, 0)
	s.askResize()
	if s.dlg == nil || s.dlg.kind != dlgResize || s.dlg.w != "4" || s.dlg.anchor != int(editor.AnchorCenter) {
		t.Fatalf("%+v", s.dlg)
	}
	s.dlg.w, s.dlg.h, s.dlg.anchor = "x", "4", int(editor.AnchorBottomRight)
	if s.applySize() || s.dlg == nil || s.dlg.err == "" {
		t.Fatal("bad number must stay in the dialog")
	}
	s.dlg.w, s.dlg.h = "5000", "4"
	if s.applySize() || s.dlg == nil || s.dlg.err == "" || v.ed.Doc.W != 4 || v.ed.Hist.Len() != 0 {
		t.Fatal("over the limit must change nothing")
	}
	s.dlg.w, s.dlg.h = "6", "5"
	if !s.applySize() || s.dlg != nil {
		t.Fatal("resize")
	}
	d := v.ed.Doc
	if d.W != 6 || d.H != 5 || d.Frames[0].Layers[0].Pix[1*6+2] != pxRed || v.sel != nil || v.ed.Hist.Len() != 1 {
		t.Fatalf("%dx%d %v", d.W, d.H, d.Frames[0].Layers[0].Pix)
	}
	v.ed.Undo()
	if d.W != 4 || d.H != 4 {
		t.Fatal("undo")
	}

	s.askScale()
	if s.dlg == nil || s.dlg.kind != dlgScale {
		t.Fatal("scale dialog")
	}
	s.dlg.w, s.dlg.h = "8", "8"
	if !s.applySize() || d.W != 8 || d.Frames[0].Layers[0].Pix[1*8+1] != pxRed {
		t.Fatal("scale")
	}
	s.askScale()
	if s.applySize() || s.dlg.err == "" { // same size
		t.Fatal("scaling to the same size is refused")
	}
}

func TestSizeDialogsDrawEverywhere(t *testing.T) {
	for _, sz := range []image.Point{{360, 800}, {800, 360}, {1280, 800}, {320, 320}} {
		for _, touch := range []bool{false, true} {
			s := newUIApp(t, sz)
			s.pref, s.touchMode = layout.Auto, touch
			setMetrics(touch)
			openNew(t, s, 16, 16)
			for _, k := range []dialogKind{dlgResize, dlgScale} {
				s.dlg = nil
				s.askSize(k)
				idleFrames(s, 2)
				if s.dlg == nil {
					t.Fatalf("%v %v: the dialog closed by itself", sz, touch)
				}
				s.dlg.err = "some error text"
				idleFrames(s, 1)
			}
			setMetrics(false)
		}
	}
}
