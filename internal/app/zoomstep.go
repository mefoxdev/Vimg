package app

import (
	"fmt"
	"image"
	"math"
)

// zoomLabel shows a zoom as a percentage ("800%", "137%").
func zoomLabel(z float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(z*100)))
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
