package layout

import (
	"image"
	"testing"
)

// The sizes the touch interface must work on.
var touchSizes = []image.Point{{360, 640}, {360, 800}, {400, 800}, {800, 360}, {800, 1280}, {1280, 800}}

func TestComputeTouchPartitionsTheWindow(t *testing.T) {
	for _, sz := range touchSizes {
		for _, pref := range []Pref{Auto, ForceHorizontal, ForceVertical, ForceCombined} {
			l := ComputeTouch(sz, pref, 18)
			if !l.OK {
				t.Fatalf("%v: not ok", sz)
			}
			parts := []image.Rectangle{l.Bar, l.Tools, l.Canvas, l.TabBar, l.Content}
			area := 0
			for i, a := range parts {
				if a.Empty() || !a.In(l.Window) {
					t.Fatalf("%v %v: part %d %v outside or empty", sz, pref, i, a)
				}
				area += a.Dx() * a.Dy()
				for _, b := range parts[:i] {
					if a.Overlaps(b) {
						t.Fatalf("%v %v: %v overlaps %v", sz, pref, a, b)
					}
				}
			}
			if area != sz.X*sz.Y {
				t.Fatalf("%v %v: parts cover %d of %d pixels", sz, pref, area, sz.X*sz.Y)
			}
			if l.TabBar.Dy() < TouchTarget {
				t.Fatalf("tab strip %d high", l.TabBar.Dy())
			}
			if l.Canvas.Dx() < sz.X/3 || (l.Canvas.Dy() < 180 && !(pref == ForceVertical && sz.X > sz.Y)) {
				t.Fatalf("%v %v: canvas too small %v", sz, pref, l.Canvas)
			}
			if sz.X < sz.Y && pref == Auto && l.Panel.Dy() > sz.Y/4+1 {
				t.Fatalf("%v: the bottom panel takes %d of %d", sz, l.Panel.Dy(), sz.Y)
			}
		}
	}
}

func TestToolColumnFitsWithoutScrolling(t *testing.T) {
	for _, sz := range touchSizes {
		l := ComputeTouch(sz, Auto, 18)
		rs := l.ToolRects(18)
		for i, r := range rs {
			if !r.In(l.Tools) {
				t.Fatalf("%v: tool %d at %v outside the column %v", sz, i, r, l.Tools)
			}
			if r.Dx() < TouchMinCell || r.Dy() < TouchMinCell {
				t.Fatalf("%v: tool %d is %v", sz, i, r.Size())
			}
			for _, o := range rs[:i] {
				if r.Overlaps(o) {
					t.Fatalf("%v: tools overlap", sz)
				}
			}
		}
		if l.Tools.Min.X != 0 || l.Tools.Max.Y != sz.Y {
			t.Fatalf("%v: the tool column must touch the left and bottom edges: %v", sz, l.Tools)
		}
	}
}

func TestFitPager(t *testing.T) {
	r := image.Rect(0, 0, 264, 112)
	for _, n := range []int{1, 8, 17, 40, 71, 130, 256, 257} {
		p := FitPager(r, n, 32, 48, 2, 40)
		if p.Pages < 1 || p.Per < 1 {
			t.Fatalf("n=%d: %+v", n, p)
		}
		if p.Cell.X < 32 || p.Cell.Y < 32 {
			t.Fatalf("n=%d: cell %v", n, p.Cell)
		}
		// every cell of a page lies in the grid, none overlap
		var prev []image.Rectangle
		for i := 0; i < p.Per; i++ {
			c := p.Rect(i, 2)
			if !c.In(p.Grid) || !p.Grid.In(r) {
				t.Fatalf("n=%d: cell %d %v outside %v", n, i, c, p.Grid)
			}
			for _, o := range prev {
				if c.Overlaps(o) {
					t.Fatalf("n=%d: cells overlap", n)
				}
			}
			prev = append(prev, c)
		}
		if p.Pages*p.Per < n {
			t.Fatalf("n=%d: %d pages of %d do not hold it", n, p.Pages, p.Per)
		}
		if p.Pages == 1 && !p.Prev.Empty() {
			t.Fatalf("n=%d: nav buttons without pages", n)
		}
		if p.Pages > 1 && (p.Prev.Empty() || p.Next.Empty() || p.Prev.Overlaps(p.Grid) || p.Next.Overlaps(p.Grid)) {
			t.Fatalf("n=%d: bad nav %+v", n, p)
		}
	}
	// with enough room everything fits at once, with big cells
	if p := FitPager(image.Rect(0, 0, 300, 320), 71, 32, 48, 2, 40); p.Pages != 1 {
		t.Fatalf("71 colors in 300x320 should fit on one page: %+v", p)
	}
	if p := FitPager(r, 11, 32, 48, 2, 40); p.PageOf(10) < 0 || p.PageOf(10) >= p.Pages {
		t.Fatal("PageOf out of range")
	}
}
