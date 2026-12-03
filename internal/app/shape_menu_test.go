package app

import (
	"image"
	"testing"

	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

func TestShapeMenuSelectsAndDraws(t *testing.T) {
	s := newTestApp(t)
	s.ui = ui.New()
	s.w, s.h = 960, 720
	v := openNew(t, s, 32, 32)
	v.color = pxRed
	idleFrames(s, 2)
	if s.lay.Kind != layout.Horizontal {
		t.Fatalf("unexpected layout %v", s.lay.Kind)
	}
	// Find the shared shape button in the actual desktop tool column.
	var shape image.Point
	for y := s.lay.Tools.Min.Y + 4; y < s.lay.Tools.Max.Y && shape == (image.Point{}); y += 12 {
		for x := s.lay.Tools.Min.X + 4; x < s.lay.Tools.Max.X; x += 12 {
			s.ui.Clear()
			s.ui.MX, s.ui.MY = x, y
			s.frame()
			if len(v.tip) >= 7 && v.tip[:7] == "Shapes:" {
				shape = image.Pt(x, y)
				break
			}
		}
	}
	if shape == (image.Point{}) {
		t.Fatal("shared shape button is not visible")
	}
	for i, tool := range [...]vimgTool{toolLine, toolRect, toolEllipse, toolTriangle} {
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.MiddlePressed = shape.X, shape.Y, true
		s.frame()
		if !v.shapeMenuOpen {
			t.Fatal("middle click did not open shape menu")
		}
		s.ui.Clear()
		s.frame()
		// Choose a row from the menu, then draw with the left button.
		at := image.Pt(shape.X+65, shape.Y+i*30+16)
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.Pressed = at.X, at.Y, true
		s.frame()
		if v.shapeMenuOpen || v.leftTool != tool {
			t.Fatalf("menu row %d selected %v, open=%v", i, v.leftTool, v.shapeMenuOpen)
		}
		a := pixelCenter(v, v.canvasRect(s.lay.Canvas), 4, 4)
		b := pixelCenter(v, v.canvasRect(s.lay.Canvas), 12, 12)
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.Pressed, s.ui.Down = a.X, a.Y, true, true
		s.frame()
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.Down = b.X, b.Y, true
		s.frame()
		s.ui.Clear()
		s.ui.MX, s.ui.MY, s.ui.Released = b.X, b.Y, true
		s.frame()
		if v.ed.Hist.Len() != i+1 {
			t.Fatalf("%v did not draw: %d strokes", tool, v.ed.Hist.Len())
		}
	}
}
