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
			l := ComputeTouch(sz, pref, 16, false)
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

func TestToolColumnIsOneScrollingColumn(t *testing.T) {
	for _, sz := range touchSizes {
		l := ComputeTouch(sz, Auto, 16, false)
		if l.ToolCols != 1 || l.Tools.Dx() != l.ToolCell || l.ToolCell < 44 {
			t.Fatalf("%v: %d columns, cell %d, column %v", sz, l.ToolCols, l.ToolCell, l.Tools)
		}
		content := l.ToolContent(16)
		maxOff := ClampOff(1<<20, content, l.Tools.Dy())
		if maxOff != max(content-l.Tools.Dy(), 0) {
			t.Fatalf("%v: max scroll %d", sz, maxOff)
		}
		// at every offset the cells keep their size and order; at the maximum
		// the last one is inside the column, at 0 the first one
		for _, off := range []int{0, maxOff / 2, maxOff} {
			rs := l.ToolRects(16, off)
			for i, r := range rs {
				if r.Dx() < l.ToolCell-2 || r.Dy() < l.ToolCell-2 {
					t.Fatalf("%v: tool %d is %v", sz, i, r.Size())
				}
				if i > 0 && r.Min.Y < rs[i-1].Max.Y {
					t.Fatalf("%v: tools overlap", sz)
				}
			}
		}
		if !l.ToolRects(16, 0)[0].In(l.Tools) || !l.ToolRects(16, maxOff)[15].In(l.Tools) {
			t.Fatalf("%v: the ends of the column are not reachable", sz)
		}
		if l.Tools.Min.X != 0 || l.Tools.Max.Y != sz.Y {
			t.Fatalf("%v: the tool column must touch the left and bottom edges: %v", sz, l.Tools)
		}
	}
}

func TestEnsureVisibleAndClamp(t *testing.T) {
	if EnsureVisible(0, 500, 548, 300) != 248 || EnsureVisible(400, 100, 148, 300) != 100 || EnsureVisible(50, 100, 148, 300) != 50 {
		t.Fatal("EnsureVisible")
	}
	if ClampOff(-5, 1000, 300) != 0 || ClampOff(900, 1000, 300) != 700 || ClampOff(10, 100, 300) != 0 {
		t.Fatal("ClampOff")
	}
}

func TestMixerPanelIsBoundedAndKeepsTheCanvas(t *testing.T) {
	for _, sz := range touchSizes {
		for _, pref := range []Pref{Auto, ForceHorizontal, ForceVertical, ForceCombined} {
			n := ComputeTouch(sz, pref, 16, false)
			l := ComputeTouch(sz, pref, 16, true)
			if l.Dock != n.Dock || l.Panel.Dy() < n.Panel.Dy() && l.Dock == DockBottom {
				t.Fatalf("%v %v: the mixer panel must not shrink or change side", sz, pref)
			}
			if l.Dock == DockBottom {
				if l.Panel.Dy()*100 > sz.Y*MixerMaxFrac+100 {
					t.Fatalf("%v %v: the mixer panel takes %d of %d", sz, pref, l.Panel.Dy(), sz.Y)
				}
				if l.Panel.Dy() < MixerNeed(l.Panel.Dx()) {
					t.Fatalf("%v %v: the mixer panel %d is below the need %d", sz, pref, l.Panel.Dy(), MixerNeed(l.Panel.Dx()))
				}
			} else if l.Panel.Dy() < MixerNeed(l.Panel.Dx()) {
				t.Fatalf("%v %v: the side panel %v is too short", sz, pref, l.Panel.Size())
			}
			if l.Canvas.Dx() < 150 || l.Canvas.Dy() < 150 || l.Canvas.Overlaps(l.Panel) {
				t.Fatalf("%v %v: canvas %v beside the mixer panel %v", sz, pref, l.Canvas, l.Panel)
			}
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
