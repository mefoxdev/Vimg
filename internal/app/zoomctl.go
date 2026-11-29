package app

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/softkb"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The floating zoom control: - / value / + in the bottom-right corner of the
// canvas, half transparent, on desktop and on touch screens. It takes the
// pointer where it is (nothing is drawn under it, no gesture starts), + and
// - multiply the zoom by vimgZoomStep around the middle of the visible
// canvas, and a tap on the value cycles fit window -> 100% -> whole zoom.

const (
	zoomCtlPad     = 4  // gap that also belongs to the control for hit-testing
	zoomCtlMargin  = 8  // distance from the canvas edges
	zoomStatusH    = 20 // the status line at the bottom of the canvas
	zoomCtlTouchDP = 48 // smallest touch target, in dp
	zoomCtlMinCell = 28 // smallest button when the canvas is narrow
)

// zoomLabel shows a zoom as a percentage ("800%", "137%").
func zoomLabel(z float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(z*100)))
}

// zoomCtlCell is the side of a button: 48 dp on touch (the logical pixel is
// k/density dp), about the size of a toolbar button on the desktop.
func (s *App) zoomCtlCell() int {
	if !s.touchMode {
		return vimgBtnH
	}
	px := float64(zoomCtlTouchDP)
	if s.density > 0 && s.k > 0 {
		px = math.Ceil(zoomCtlTouchDP * s.density / float64(s.k))
	}
	return int(max(px, zoomCtlTouchDP))
}

// zoomCtl returns the geometry of the control for the current canvas; ok is
// false when there is no image or the canvas is too small for it.
func (s *App) zoomCtl() (layout.ZoomCtl, bool) {
	if !s.vimg.open() || s.lay.Canvas.Empty() {
		return layout.ZoomCtl{}, false
	}
	cell := s.zoomCtlCell()
	// the keyboard covers the bottom of the window; the UI is lifted by
	// s.ui.Lift, so the visible bottom in UI coordinates is:
	bottom := 0
	if inset := insetLogical(softkb.Default.Inset(), s.k); inset > 0 && s.ui != nil {
		bottom = s.h + s.ui.Lift - inset
	}
	// a canvas that is too narrow (a forced horizontal layout on a phone)
	// gets a smaller control rather than none
	for lowest := min(cell, zoomCtlMinCell); cell >= lowest; cell -= 4 {
		if z, ok := layout.ZoomControl(s.lay.Canvas, bottom, cell, cell*3/2+8, zoomCtlMargin, zoomStatusH); ok {
			return z, true
		}
	}
	return layout.ZoomCtl{}, false
}

// zoomStep multiplies the zoom by f around the middle of the visible canvas.
func (s *App) zoomStep(f float64) {
	v := &s.vimg
	if !v.open() {
		return
	}
	view := s.lay.Canvas
	v.zoomAt(v.zoom*f, image.Pt((view.Min.X+view.Max.X)/2, (view.Min.Y+view.Max.Y)/2), view)
}

// drawZoomCtl draws the control and applies its taps.
func (s *App) drawZoomCtl(z layout.ZoomCtl) {
	u, v := s.ui, &s.vimg
	on := s.dlg == nil && v.pending == nil
	cell := func(r image.Rectangle, label string, enabled bool) bool {
		hover := on && enabled && u.Hover(r)
		bg := color.RGBA{0x10, 0x12, 0x18, 0x99}
		if hover {
			bg = color.RGBA{0x2a, 0x30, 0x40, 0xcc}
		}
		tc := u.Theme.Text
		if !enabled {
			tc = u.Theme.TextDim
		}
		w := u.TextWidth(label)
		u.Emit(func(dst *ebiten.Image) {
			ui.FillRect(dst, r, bg)
			u.DrawText(dst, label, float64(r.Min.X)+(float64(r.Dx())-w)/2, float64(r.Min.Y+(r.Dy()-ui.FontSize)/2-1), tc)
		})
		return hover && u.Pressed
	}
	if cell(z.Minus, "-", v.zoom > vimgMinZoom) {
		s.zoomStep(1 / vimgZoomStep)
	}
	if cell(z.Value, zoomLabel(v.zoom), true) {
		v.cycleZoom(s.lay.Canvas)
	}
	if cell(z.Plus, "+", v.zoom < vimgMaxZoom) {
		s.zoomStep(vimgZoomStep)
	}
}
