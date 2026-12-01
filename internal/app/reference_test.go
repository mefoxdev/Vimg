package app

import (
	"image"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
)

func TestReferenceTracksFrameIdentity(t *testing.T) {
	s := newUIApp(t, image.Pt(1000, 700))
	openNew(t, s, 8, 8)
	v := &s.vimg
	s.addFrame()
	s.addFrame()
	ref := v.ed.Doc.Frames[1]
	v.reference = ref
	v.selectFrame(0)
	s.addFrame() // inserts before the reference
	if v.referenceIndex() != 2 || v.reference != ref {
		t.Fatal("insertion must preserve the referenced frame")
	}
	s.vimgUndo()
	if v.referenceIndex() != 1 {
		t.Fatal("undo of insertion lost the reference")
	}
	v.selectFrame(1)
	s.deleteFrame()
	if v.reference != nil || v.referenceIndex() != 0 {
		t.Fatal("deleting the reference must return to Previous mode")
	}
	s.vimgRedo()
	if v.referenceIndex() != 0 {
		t.Fatal("redo left an invalid reference")
	}
}

func TestDesktopFrameContextMenu(t *testing.T) {
	s := newUIApp(t, image.Pt(1100, 750))
	openNew(t, s, 8, 8)
	s.addFrame()
	idleFrames(s, 2)
	l := s.lay
	p := image.Pt(l.Frames.Min.X+18, l.Frames.Min.Y+vimgBtnH+18)
	s.ui.Clear()
	s.ui.MX, s.ui.MY, s.ui.RightPressed = p.X, p.Y, true
	s.frame()
	if !s.vimg.refMenuOpen || s.vimg.refMenuFrame != s.vimg.ed.Doc.Frames[0] {
		t.Fatal("right click did not open the thumbnail's menu")
	}
	// Menu is positioned above the thumbnail; click its first row.
	menu := s.vimg.refMenuPos
	s.ui.Clear()
	s.ui.MX, s.ui.MY, s.ui.Pressed = menu.X, menu.Y-2*30-8+15, true
	s.frame()
	if s.vimg.referenceIndex() != 0 || !s.vimg.onion || s.vimg.refMenuOpen {
		t.Fatal("reference action did not select and enable the reference")
	}
}

func TestDesktopVisualStepContextMenu(t *testing.T) {
	s := newUIApp(t, image.Pt(1100, 750))
	openNew(t, s, 8, 8)
	s.addFrame()
	s.vimg.ed.AddAnim(vimg.Anim{Name: "loop", DurationMs: 100, Frames: []int{0, 1}})
	s.vimg.selectAnim(0)
	idleFrames(s, 2)
	r := s.lay.Anims
	_, strip, _ := desktopAnimStepRects(r, r.Min.Y+22+vimgAnimRows*vimgAnimRowH+6+vimgFieldH+4+vimgFieldH+4, vimgBtnH)
	p := image.Pt(strip.Min.X+18, strip.Min.Y+18)
	s.ui.Clear()
	s.ui.MX, s.ui.MY, s.ui.RightPressed = p.X, p.Y, true
	s.frame()
	if !s.vimg.refMenuOpen || s.vimg.refMenuFrame != s.vimg.ed.Doc.Frames[0] {
		t.Fatal("right click did not open the visual step's reference menu")
	}
}

func TestTouchLongPressReferenceAndVisualSteps(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 640), layout.Auto, false)
	v := &s.vimg
	s.addFrame()
	v.ttab = layout.TTFrames
	idleFrames(s, 2)
	p := center(find(t, s, "frame 0"))
	for i := 0; i < 40; i++ {
		s.ui.Clear()
		s.handleTouches([]input.Touch{{ID: 1, Pos: p}})
		s.frame()
	}
	if !v.refMenuOpen || v.refMenuFrame != v.ed.Doc.Frames[0] {
		t.Fatal("long press did not open the reference menu")
	}
	for i := 0; i < 3; i++ {
		s.ui.Clear()
		s.handleTouches(nil)
		s.frame()
	}
	if v.frame != 1 {
		t.Fatal("long press also selected a frame")
	}
	pos := v.refMenuPos
	tap(s, image.Pt(pos.X, pos.Y-2*48-8+24))
	if v.referenceIndex() != 0 || !v.onion {
		t.Fatal("touch menu did not choose the reference")
	}
	v.ed.AddAnim(vimg.Anim{Name: "loop", DurationMs: 100, Frames: []int{0, 1, 0}})
	v.selectAnim(0)
	v.tpage = tpAnimSteps
	idleFrames(s, 2)
	if find(t, s, "step 2").Empty() {
		t.Fatal("repeat step is not visible")
	}
	step := center(find(t, s, "step 2"))
	for i := 0; i < 40; i++ {
		s.ui.Clear()
		s.handleTouches([]input.Touch{{ID: 2, Pos: step}})
		s.frame()
	}
	if !v.refMenuOpen || v.refMenuFrame != v.ed.Doc.Frames[0] {
		t.Fatal("long press did not open the visual step's reference menu")
	}
	for i := 0; i < 3; i++ {
		s.ui.Clear()
		s.handleTouches(nil)
		s.frame()
	}
	if v.animStepSel != 0 {
		t.Fatal("long press also selected a sequence step")
	}
	// Dismiss menu before checking the normal step actions below.
	v.refMenuOpen = false
	tap(s, center(find(t, s, "step repeat")))
	if len(v.ed.Doc.Anims[0].Frames) != 4 {
		t.Fatal("repeat action did not add a sequence step")
	}
	tap(s, center(find(t, s, "step right")))
	tap(s, center(find(t, s, "step remove")))
	if len(v.ed.Doc.Anims[0].Frames) != 3 {
		t.Fatal("step reorder/remove failed")
	}
}
