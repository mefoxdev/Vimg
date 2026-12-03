package app

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The menu is drawn after the editor, so clicks never pass through to tools
// or the canvas. Choosing a shape changes the left-button tool.
func (s *App) drawShapeMenu(win image.Rectangle, wasOpen bool) {
	v, u := &s.vimg, s.ui
	w, h := 150, 30
	if s.touchMode {
		h = 48
	}
	x := min(max(v.shapeMenuPos.X, win.Min.X+4), win.Max.X-w-4)
	y := min(max(v.shapeMenuPos.Y, win.Min.Y+4), win.Max.Y-4*h-4)
	box := image.Rect(x, y, x+w, y+4*h)
	u.Fill(box, u.Theme.PanelHead)
	u.Emit(func(dst *ebiten.Image) { ui.StrokeRect(dst, box, u.Theme.Accent) })
	for i, t := range [...]vimgTool{toolLine, toolRect, toolEllipse, toolTriangle} {
		r := image.Rect(x+2, y+i*h+2, x+w-2, y+(i+1)*h)
		if u.Button(r, vimgToolNames[t], wasOpen) {
			v.assignTool(0, t)
			v.shapeMenuOpen = false
		}
	}
	if wasOpen && (u.Pressed || u.RightPressed || u.MiddlePressed) && !u.Hover(box) {
		v.shapeMenuOpen = false
	}
}
