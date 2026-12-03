package app

import (
	"image"
	"testing"
)

func TestDesktopColumnsClampWheelBeforeDrawing(t *testing.T) {
	s := newUIApp(t, image.Pt(1280, 800))
	openNew(t, s, 16, 16)
	s.frame() // measure both columns and cache their scroll limits
	v := &s.vimg
	for _, column := range []struct {
		name string
		rect image.Rectangle
		draw func(image.Rectangle)
		off  *int
		max  *int
	}{
		{"tools", s.lay.Tools, s.vimgTools, &v.toolScroll, &v.toolScrollMax},
		{"side", s.lay.Side, s.vimgSide, &v.sideScroll, &v.sideScrollMax},
	} {
		s.ui.Clear()
		s.ui.MX, s.ui.MY = column.rect.Min.X+10, column.rect.Min.Y+10
		s.ui.Wheel = -1000
		column.draw(column.rect)
		if *column.off != *column.max {
			t.Errorf("%s overshot the end: offset %d, max %d", column.name, *column.off, *column.max)
		}
		s.ui.Clear()
		s.ui.MX, s.ui.MY = column.rect.Min.X+10, column.rect.Min.Y+10
		s.ui.Wheel = 1000
		column.draw(column.rect)
		if *column.off != 0 {
			t.Errorf("%s overshot the start: offset %d", column.name, *column.off)
		}
	}
}

func TestDesktopInspectorIncludesBothButtonTools(t *testing.T) {
	s := newUIApp(t, image.Pt(1280, 800))
	openNew(t, s, 16, 16)
	measure := func() int {
		col := newVimgCol(image.Rect(0, 0, 236, 500), 0)
		s.vimgInspector(col)
		return col.y - col.top
	}
	s.vimg.assignTool(0, toolPick)
	s.vimg.assignTool(1, toolPick)
	empty := measure()
	s.vimg.assignTool(1, toolPencil)
	if measure() <= empty {
		t.Fatal("right tool settings are missing")
	}
	s.vimg.assignTool(1, toolPick)
	s.vimg.assignTool(0, toolPencil)
	if measure() <= empty {
		t.Fatal("left tool settings are missing")
	}
}
