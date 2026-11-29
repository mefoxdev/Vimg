package layout

import (
	"image"
	"testing"
)

func TestChooseBySize(t *testing.T) {
	cases := []struct {
		w, h int
		want Kind
		why  string
	}{
		{360, 800, Vertical, "phone portrait"},
		{800, 360, Vertical, "phone landscape"},
		{412, 915, Vertical, "tall phone"},
		{519, 2000, Vertical, "short side below the phone limit"},
		{800, 1280, Combined, "tablet portrait"},
		{1280, 800, Horizontal, "tablet landscape"},
		{960, 540, Horizontal, "smallest desktop"},
		{959, 540, Combined, "a pixel too narrow"},
		{960, 539, Combined, "a pixel too low"},
		{1000, 900, Combined, "nearly square window"},
		{1280, 760, Horizontal, "desktop window"},
		{1920, 1080, Horizontal, "full HD"},
		{720, 600, Combined, "small desktop window"},
	}
	for _, c := range cases {
		if got := Choose(image.Pt(c.w, c.h), Auto); got != c.want {
			t.Errorf("%dx%d (%s): %v, want %v", c.w, c.h, c.why, got, c.want)
		}
	}
}

func TestRotationSwapsTheLayout(t *testing.T) {
	// A tablet changes layout when it is rotated, a phone keeps the vertical
	// layout (only the panel moves).
	land, port := image.Pt(1280, 800), image.Pt(800, 1280)
	if Choose(land, Auto) != Horizontal || Choose(port, Auto) != Combined {
		t.Fatal("tablet rotation")
	}
	pl, pp := image.Pt(800, 360), image.Pt(360, 800)
	if Choose(pl, Auto) != Vertical || Choose(pp, Auto) != Vertical {
		t.Fatal("phone rotation")
	}
	if Compute(pl, Vertical, Touch).Dock != DockRight || Compute(pp, Vertical, Touch).Dock != DockBottom {
		t.Fatal("the phone panel must follow the orientation")
	}
	if Compute(land, Combined, Mouse).Dock != DockRight || Compute(port, Combined, Mouse).Dock != DockBottom {
		t.Fatal("the combined panel must follow the orientation")
	}
}

func TestForcedPreference(t *testing.T) {
	for _, sz := range []image.Point{{360, 800}, {1280, 800}, {800, 1280}} {
		if Choose(sz, ForceHorizontal) != Horizontal || Choose(sz, ForceVertical) != Vertical || Choose(sz, ForceCombined) != Combined {
			t.Fatalf("forced layout ignored at %v", sz)
		}
	}
}

func TestChooseIsPure(t *testing.T) {
	// the same size always gives the same answer, in any order of calls
	a := Choose(image.Pt(1000, 700), Auto)
	Choose(image.Pt(300, 900), Auto)
	if Choose(image.Pt(1000, 700), Auto) != a {
		t.Fatal("Choose has hidden state")
	}
}

func TestParsePref(t *testing.T) {
	for in, want := range map[string]Pref{"": Auto, "auto": Auto, "Horizontal": ForceHorizontal, " vertical ": ForceVertical, "COMBINED": ForceCombined} {
		if got, ok := ParsePref(in); !ok || got != want {
			t.Errorf("ParsePref(%q) = %v, %v", in, got, ok)
		}
	}
	if _, ok := ParsePref("diagonal"); ok {
		t.Fatal("unknown name accepted")
	}
	p := Auto
	seen := map[Pref]bool{}
	for i := 0; i < 4; i++ {
		seen[p] = true
		if q, _ := ParsePref(p.String()); q != p {
			t.Fatalf("%v does not round-trip", p)
		}
		p = p.Next()
	}
	if len(seen) != 4 || p != Auto {
		t.Fatal("Next must cycle through all four")
	}
}

// inside reports whether r is inside the window.
func inside(r, win image.Rectangle) bool { return r.Empty() || r.In(win) }

func TestComputeCoversTheWindowWithoutOverlap(t *testing.T) {
	sizes := []image.Point{{360, 800}, {800, 360}, {412, 915}, {800, 1280}, {1280, 800}, {1024, 768}, {960, 540}, {1920, 1080}, {720, 600}, {300, 300}, {3840, 2160}}
	for _, m := range []Metrics{Mouse, Touch} {
		for _, sz := range sizes {
			for _, k := range []Kind{Horizontal, Vertical, Combined} {
				l := Compute(sz, k, m)
				if !l.OK {
					t.Errorf("%v at %v: not ok", k, sz)
					continue
				}
				var parts []image.Rectangle
				switch k {
				case Horizontal:
					parts = []image.Rectangle{l.Bar, l.Tools, l.Canvas, l.Side, l.Frames, l.Anims}
				case Vertical:
					parts = []image.Rectangle{l.Bar, l.Canvas, l.Panel}
				case Combined:
					parts = []image.Rectangle{l.Bar, l.Tools, l.Canvas, l.Panel}
				}
				area := 0
				for i, p := range parts {
					if p.Empty() {
						t.Errorf("%v at %v: part %d is empty", k, sz, i)
					}
					if !inside(p, l.Window) {
						t.Errorf("%v at %v: part %d %v leaves the window", k, sz, i, p)
					}
					area += p.Dx() * p.Dy()
					for j := 0; j < i; j++ {
						if p.Overlaps(parts[j]) {
							t.Errorf("%v at %v: parts %d and %d overlap (%v, %v)", k, sz, i, j, p, parts[j])
						}
					}
				}
				if area != sz.X*sz.Y {
					t.Errorf("%v at %v: the parts cover %d of %d pixels", k, sz, area, sz.X*sz.Y)
				}
				if l.Canvas.Dx() < sz.X/4 || l.Canvas.Dy() < sz.Y/4 {
					t.Errorf("%v at %v: the canvas is only %v", k, sz, l.Canvas)
				}
				if k != Horizontal {
					if !l.TabBar.In(l.Panel) || !l.Content.In(l.Panel) || l.TabBar.Overlaps(l.Content) {
						t.Errorf("%v at %v: tab bar and content", k, sz)
					}
					if l.Content.Dx() < 200 && sz.X >= 360 {
						t.Errorf("%v at %v: content only %d wide", k, sz, l.Content.Dx())
					}
				}
			}
		}
	}
}

func TestTooSmall(t *testing.T) {
	if Compute(image.Pt(299, 800), Vertical, Mouse).OK || Compute(image.Pt(800, 299), Horizontal, Mouse).OK {
		t.Fatal("a window below the minimum must not get a layout")
	}
}

func TestTabs(t *testing.T) {
	if len(TabsFor(Horizontal)) != 0 || len(TabsFor(Vertical)) != 4 || len(TabsFor(Combined)) != 3 {
		t.Fatal("tab sets")
	}
	// Combined has the tool column, so no Tools tab
	for _, tb := range TabsFor(Combined) {
		if tb == TabTools {
			t.Fatal("combined layout has its own tool column")
		}
	}
	if ValidTab(Combined, TabTools) != TabSide || ValidTab(Vertical, TabAnims) != TabAnims {
		t.Fatal("ValidTab")
	}
	rs := TabRects(image.Rect(10, 0, 110, 30), 3)
	if len(rs) != 3 || rs[0].Min.X != 10 || rs[2].Max.X != 110 || rs[0].Max.X != rs[1].Min.X || rs[1].Max.X != rs[2].Min.X {
		t.Fatalf("tab rects %v", rs)
	}
	if TabRects(image.Rect(0, 0, 10, 10), 0) != nil {
		t.Fatal("no tabs")
	}
}

func TestZoomControl(t *testing.T) {
	canvas := image.Rect(100, 50, 500, 650)
	z, ok := ZoomControl(canvas, 0, 48, 90, 8, 20)
	if !ok {
		t.Fatal("must fit")
	}
	b := z.Bounds()
	if !b.In(canvas) || b.Max.X != canvas.Max.X-8 || b.Max.Y != canvas.Max.Y-20-8 || b.Dy() != 48 || b.Dx() != 2*48+90 {
		t.Fatalf("bounds %v", b)
	}
	if z.Minus.Max.X != z.Value.Min.X || z.Value.Max.X != z.Plus.Min.X || z.Minus.Overlaps(z.Value) {
		t.Fatalf("cells %v %v %v", z.Minus, z.Value, z.Plus)
	}
	// the keyboard covers the bottom: stay above it
	zk, ok := ZoomControl(canvas, 400, 48, 90, 8, 20)
	if !ok || zk.Bounds().Max.Y != 400-8 {
		t.Fatalf("keyboard: %v", zk.Bounds())
	}
	// a keyboard below the canvas changes nothing
	if zb, _ := ZoomControl(canvas, 900, 48, 90, 8, 20); zb != z {
		t.Fatal("keyboard below the canvas")
	}
	// too small a canvas: no control, no panic
	if _, ok := ZoomControl(image.Rect(0, 0, 100, 100), 0, 48, 90, 8, 20); ok {
		t.Fatal("must not fit")
	}
	if _, ok := ZoomControl(canvas, 100, 48, 90, 8, 20); ok {
		t.Fatal("a keyboard that leaves no room")
	}
}
