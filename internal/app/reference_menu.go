package app

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/ui"
)

func (v *vimgState) openReferenceMenu(f *vimg.Frame, at image.Point) {
	v.refMenuFrame, v.refMenuPos, v.refMenuOpen = f, at, true
}

// Drawn last, over the canvas and panels. The frame loop mutes the editor
// while this menu is open so its clicks cannot paint or select a frame.
func (s *App) drawReferenceMenu(win image.Rectangle, wasOpen bool) {
	v, u := &s.vimg, s.ui
	if !v.refMenuOpen {
		return
	}
	h := 30
	if s.touchMode {
		h = 48
	}
	const w = 224
	x := min(max(v.refMenuPos.X-w/2, win.Min.X+4), win.Max.X-w-4)
	y := v.refMenuPos.Y - 2*h - 8
	if y < win.Min.Y+4 {
		y = min(v.refMenuPos.Y+8, win.Max.Y-2*h-4)
	}
	box := image.Rect(x, y, x+w, y+2*h)
	u.Fill(box, u.Theme.PanelHead)
	u.Emit(func(dst *ebiten.Image) { ui.StrokeRect(dst, box, u.Theme.Accent) })
	// The click that opened the menu, or the synthetic tap emitted after a
	// long hold, cannot activate a menu item inadvertently.
	active := wasOpen && !v.refHoldConsumed
	if u.Button(image.Rect(x+2, y+2, x+w-2, y+h), "Use as reference frame", active) {
		v.reference = v.refMenuFrame
		v.onion = true
		v.refMenuOpen = false
	}
	if u.Button(image.Rect(x+2, y+h, x+w-2, y+2*h-2), "Use previous frame", active) {
		v.reference = nil
		v.onion = true
		v.refMenuOpen = false
	}
	if active && (u.Pressed || u.RightPressed) && !u.Hover(box) {
		v.refMenuOpen = false
	}
}
