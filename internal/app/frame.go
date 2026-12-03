package app

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

// frame builds the UI of one frame: it chooses the layout from the window
// size, lays the areas out and draws them.
func (s *App) frame() {
	u, v := s.ui, &s.vimg
	m := layout.Mouse
	if s.touchMode {
		m = layout.Touch
	}
	size := image.Pt(s.w, s.h)
	l := layout.Compute(size, layout.Choose(size, s.pref), m)
	s.lay = l
	if !l.OK {
		u.Text(image.Rect(8, 8, max(s.w, 9), 8+ui.LineHeight), "The window is too small for Vimg.", u.Theme.TextDim)
		return
	}
	s.globalKeys()
	var restore func()
	wasOpen := s.dlg != nil
	menuWasOpen := v.refMenuOpen
	shapeWasOpen := v.shapeMenuOpen
	if s.dlg != nil {
		restore = u.Mute() // the dialog takes all input
	} else if menuWasOpen || shapeWasOpen {
		restore = u.Mute()
	}
	if !v.open() {
		s.drawEmpty(l.Window)
	} else {
		s.drawEditor(l)
	}
	s.drawToast(l.Window)
	if restore != nil { // the dialog was already open when the frame began
		restore()
	}
	if s.dlg == nil && v.open() && v.refMenuOpen {
		if !menuWasOpen {
			// The press that opened the menu belongs to its thumbnail.
			u.Pressed, u.RightPressed = false, false
		}
		s.drawReferenceMenu(l.Window, menuWasOpen)
	}
	if s.dlg == nil && v.open() && v.shapeMenuOpen {
		if !shapeWasOpen {
			u.Pressed, u.RightPressed, u.MiddlePressed = false, false, false
		}
		s.drawShapeMenu(l.Window, shapeWasOpen)
	}
	if s.dlg != nil {
		if !wasOpen {
			// the click that opened the dialog is spent: the dialog must not
			// see it as a click outside itself and close at once
			u.Pressed, u.RightPressed = false, false
		}
		s.drawDialog(l.Window)
	}
}

// drawEditor draws the open image with the chosen layout.
func (s *App) drawEditor(l layout.Layout) {
	u, v := s.ui, &s.vimg
	v.frameCounter++
	v.clamp()
	v.focus = true
	if v.pending != nil && !u.Focused() && s.dlg == nil && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.vimgAnswer('c')
	}
	if v.playing {
		now := time.Now()
		dt := int(now.Sub(v.lastPlay) / time.Millisecond)
		v.lastPlay = v.lastPlay.Add(time.Duration(dt) * time.Millisecond)
		v.playStep(min(dt, 250))
	}
	v.tip = ""
	if v.pending != nil && s.touchMode && s.dlg == nil {
		// touch: the question is a page of its own, the editor is not shown
		v.cancelDrag()
		v.gesture = gestBlocked
		s.drawAskPage(l.Window)
		return
	}
	if s.touchMode {
		s.drawTouchEditor(image.Pt(s.w, s.h))
		return
	}
	if v.pending != nil {
		s.vimgAsk(l.Bar)
		// While the question is open nothing else reacts: the tools, the
		// panels and the canvas are drawn but see no input.
		defer u.Mute()()
	} else {
		s.drawBar(l.Bar)
	}
	switch l.Kind {
	case layout.Horizontal:
		s.vimgTools(l.Tools)
		s.vimgSide(l.Side)
		s.vimgTimeline(l)
	default:
		if !l.Tools.Empty() {
			s.vimgTools(l.Tools)
		}
		s.drawPanel(l)
	}
	s.vimgCanvas(l.Canvas)
	if !u.Focused() && v.pending == nil && s.dlg == nil {
		s.vimgKeys()
	}
}

// drawPanel draws the tabbed panel of the vertical and combined layouts.
func (s *App) drawPanel(l layout.Layout) {
	u, v := s.ui, &s.vimg
	v.tab = layout.ValidTab(l.Kind, v.tab)
	u.Fill(l.Panel, u.Theme.Panel)
	u.Fill(l.TabBar, u.Theme.PanelHead)
	for i, r := range layout.TabRects(l.TabBar, len(l.Tabs)) {
		if u.Toggle(r.Inset(1), l.Tabs[i].String(), l.Tabs[i] == v.tab) {
			v.cancelDrag()
			v.tab = l.Tabs[i]
		}
	}
	u.Fill(image.Rect(l.Panel.Min.X, l.Panel.Min.Y, l.Panel.Min.X+1, l.Panel.Max.Y), u.Theme.Border)
	u.Fill(image.Rect(l.Panel.Min.X, l.Panel.Min.Y, l.Panel.Max.X, l.Panel.Min.Y+1), u.Theme.Border)
	switch v.tab {
	case layout.TabTools:
		s.vimgTools(l.Content)
	case layout.TabSide:
		s.vimgSide(l.Content)
	case layout.TabFrames:
		s.vimgFrames(l.Content)
	case layout.TabAnims:
		s.vimgAnims(l.Content)
	}
}

// ---- top bar ----

// compactBar is the width below which the bar only has the main buttons and a
// Menu button.
const compactBar = 640

func (s *App) drawBar(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, u.Theme.PanelHead)
	d := v.ed.Doc
	x := r.Max.X - 6
	pad := max((r.Dy()-vimgBtnH)/2, 2)
	btn := func(label string, w int, enabled bool) bool {
		x -= w
		b := image.Rect(x, r.Min.Y+pad, x+w, r.Max.Y-pad)
		x -= 4
		return u.Button(b, label, enabled)
	}
	if btn("Redo", 48, v.ed.Hist.CanRedo()) {
		s.vimgRedo()
	}
	if btn("Undo", 48, v.ed.Hist.CanUndo()) {
		s.vimgUndo()
	}
	if btn("Save", 52, v.dirty() || (v.path == "" && v.uri == "")) {
		s.saveVimg()
	}
	if r.Dx() < compactBar {
		if btn("Menu", 56, true) {
			s.dlg = &dialog{kind: dlgMenu}
		}
	} else {
		x -= 4
		if btn("Export...", 76, true) {
			s.askExport()
		}
		if btn("Save As", 66, true) {
			s.askSaveAs(nil)
		}
		if btn("New", 46, true) {
			s.askNew()
		}
		if btn("Open", 52, true) {
			s.askOpen()
		}
	}
	name := v.name()
	if v.dirty() {
		name += " *"
	}
	if r.Dx() >= 420 {
		name += fmt.Sprintf("   %d×%d   %d colors", d.W, d.H, len(d.Palette))
	}
	u.Text(image.Rect(r.Min.X+10, r.Min.Y, max(x-8, r.Min.X+10), r.Max.Y), u.FitText(name, float64(max(x-24-r.Min.X, 20))), u.Theme.Text)
}

// ---- no image open ----

func (s *App) drawEmpty(win image.Rectangle) {
	u, v := s.ui, &s.vimg
	if s.touchMode {
		// touch: a full-screen start page instead of a window
		if v.newW == "" {
			v.newW, v.newH = "32", "32"
		}
		s.drawStartPage(win)
		return
	}
	b := box(win, 420, 270)
	body := u.Panel(b, "Vimg")
	y := body.Min.Y + 10
	line := func(h int) image.Rectangle {
		r := image.Rect(body.Min.X+12, y, body.Max.X-12, y+h)
		y += h + 6
		return r
	}
	u.Text(line(ui.LineHeight), "Pixel-art editor for ViDe2D (.vimg).", u.Theme.Text)
	u.Text(line(ui.LineHeight), u.FitText("Open a file, drop one here, or start a new image.", float64(body.Dx()-24)), u.Theme.TextDim)
	y += 6
	r := line(vimgBtnH + 6)
	half := (r.Dx() - 8) / 2
	if u.Button(image.Rect(r.Min.X, r.Min.Y, r.Min.X+half, r.Max.Y), "Open...", s.dlg == nil) {
		s.askOpen()
	}
	if u.Button(image.Rect(r.Min.X+half+8, r.Min.Y, r.Max.X, r.Max.Y), "New...", s.dlg == nil) {
		s.askNew()
	}
	y += 4
	if v.newW == "" {
		v.newW, v.newH = "32", "32"
	}
	if !s.touchMode {
		u.Text(line(ui.LineHeight), u.FitText("Keys: Ctrl+O, N, S, E: open, new, save, export; F9: layout", float64(body.Dx()-24)), u.Theme.TextDim)
	}
	if s.touchMode {
		u.Text(line(ui.LineHeight), u.FitText("Touch: one finger draws, two pan and zoom.", float64(body.Dx()-24)), u.Theme.TextDim)
	}
}

// ---- messages ----

// drawToast shows the latest message for a few seconds, above the status line
// of the canvas.
func (s *App) drawToast(win image.Rectangle) {
	if s.msg == "" || time.Now().After(s.msgUntil) {
		return
	}
	u := s.ui
	h := ui.LineHeight + 8
	r := image.Rect(win.Min.X+8, win.Max.Y-h-26, win.Max.X-8, win.Max.Y-26)
	if tr, ok := s.touchToastRect(h); ok {
		if tr.Empty() {
			return
		}
		r = tr
	}
	if r.Dx() < 40 {
		return
	}
	txt := u.FitText(s.msg, float64(r.Dx()-16))
	u.Emit(func(dst *ebiten.Image) {
		ui.FillRect(dst, r, color.RGBA{0x1b, 0x1d, 0x23, 0xe6})
		ui.StrokeRect(dst, r, u.Theme.Border)
		u.DrawText(dst, txt, float64(r.Min.X+8), float64(r.Min.Y+(r.Dy()-ui.FontSize)/2-1), u.Theme.Text)
	})
}
