package app

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/softkb"
)

var touchSizes = []image.Point{{360, 640}, {360, 800}, {400, 800}, {800, 360}, {800, 1280}, {1280, 800}}

// newTouchEditor opens a 16x16 image in a touch app of the given size and a
// busy document: many colors, layers, frames and animations.
func newTouchEditor(t *testing.T, sz image.Point, pref layout.Pref, busy bool) *App {
	t.Helper()
	s := newUIApp(t, sz)
	s.touchMode, s.pref = true, pref
	setMetrics(true)
	t.Cleanup(func() { setMetrics(false) })
	openNew(t, s, 16, 16)
	v := &s.vimg
	if busy {
		for i := len(v.ed.Doc.Palette); i < vimg.MaxPalette; i++ {
			v.ed.AddColor(color.NRGBA{uint8(i), uint8(i * 7), uint8(i * 3), 255})
		}
		for i := 0; i < 12; i++ {
			v.ed.AddLayer(0, 0, fmt.Sprintf("Layer with a long name %d", i))
		}
		for i := 0; i < 40; i++ {
			v.ed.AddFrame(len(v.ed.Doc.Frames))
		}
		for i := 0; i < 15; i++ {
			v.ed.AddAnim(vimg.Anim{Name: fmt.Sprintf("animation number %d", i), DurationMs: 100, Frames: []int{0, 1}})
		}
		v.clamp()
	}
	idleFrames(s, 2)
	return s
}

// checkTargets verifies the geometry rules of every interactive element of the
// last touch frame.
func checkTargets(t *testing.T, s *App, what string) {
	t.Helper()
	win := image.Rectangle{Max: image.Pt(s.w, s.h)}
	if len(s.targets) == 0 {
		t.Fatalf("%s: no targets", what)
	}
	for i, a := range s.targets {
		if a.r.Empty() || !a.r.In(win) {
			t.Errorf("%s: %q %v is outside the window %v", what, a.name, a.r, win)
		}
		min := 44
		switch {
		case strings.HasPrefix(a.name, "color "):
			min = 8 // a swatch cut by the edge of the scrolling row; the row itself is checked below
		case strings.HasPrefix(a.name, "tab "):
			min = 8 // a tab clipped by the horizontally scrolling strip
		case strings.HasPrefix(a.name, "tool "):
			min = 8 // a cell cut by the edge of the scrolling column
		case strings.HasPrefix(a.name, "actions "), strings.HasPrefix(a.name, "inspector "):
			min = 8 // a button cut by the edge of the scrolling More strip
		case a.name == "alpha":
			min = 0 // a full-width slider; only its height counts
		case a.name == "color wheel":
			min = 150
		}
		if strings.HasPrefix(a.name, "color ") && a.r.Dy() < clrMin {
			t.Errorf("%s: %q is %v high, below %d", what, a.name, a.r.Dy(), clrMin)
		}
		if strings.HasPrefix(a.name, "tool ") && a.r.Dx() < layout.TouchTarget-2 {
			t.Errorf("%s: %q is %v wide", what, a.name, a.r.Dx())
		}
		if (strings.HasPrefix(a.name, "actions ") || strings.HasPrefix(a.name, "inspector ")) && a.r.Dy() < 44 {
			t.Errorf("%s: %q is %v high", what, a.name, a.r.Dy())
		}
		if a.r.Dx() < min || a.r.Dy() < min {
			t.Errorf("%s: %q is %v, below %d", what, a.name, a.r.Size(), min)
		}
		if strings.HasPrefix(a.name, "tab ") && a.r.Dy() < 46 {
			t.Errorf("%s: tab %q is only %d high", what, a.name, a.r.Dy())
		}
		for _, b := range s.targets[:i] {
			if a.r.Overlaps(b.r) {
				t.Errorf("%s: %q %v overlaps %q %v", what, a.name, a.r, b.name, b.r)
			}
		}
	}
}

func TestTouchEveryPageFitsEverySize(t *testing.T) {
	for _, sz := range touchSizes {
		for _, pref := range []layout.Pref{layout.Auto, layout.ForceHorizontal, layout.ForceVertical, layout.ForceCombined} {
			for _, busy := range []bool{false, true} {
				s := newTouchEditor(t, sz, pref, busy)
				v := &s.vimg
				name := func(x string) string { return fmt.Sprintf("%v %v busy=%v %s", sz, pref, busy, x) }
				for tab := layout.TTab(0); tab < layout.NumTTabs; tab++ {
					v.tpage, v.ttab = tpNone, tab
					idleFrames(s, 2)
					checkTargets(t, s, name(tab.String()))
					if tab != layout.TTInspector && s.tl.Panel.Dy() > s.h/2+8 && s.tl.Dock == layout.DockBottom {
						t.Errorf("%s: the panel takes %d of %d", name(tab.String()), s.tl.Panel.Dy(), s.h)
					}
				}
				for _, pg := range []tPage{tpLayer, tpFrame, tpAnim, tpLayerOps} {
					v.tpage = pg
					idleFrames(s, 2)
					checkTargets(t, s, name(fmt.Sprint("page ", pg)))
					if !s.lay.Canvas.Empty() {
						t.Errorf("%s: the canvas must be inactive under a page", name(fmt.Sprint(pg)))
					}
				}
			}
		}
	}
}

func TestTouchMixerPanelFitsEverySize(t *testing.T) {
	for _, sz := range touchSizes {
		for _, pref := range []layout.Pref{layout.Auto, layout.ForceHorizontal, layout.ForceVertical, layout.ForceCombined} {
			s := newTouchEditor(t, sz, pref, true)
			v := &s.vimg
			normal := s.tl
			v.tpage = tpColor
			idleFrames(s, 2)
			what := fmt.Sprintf("%v %v mixer", sz, pref)
			checkTargets(t, s, what)
			l := s.tl
			if !s.lay.Canvas.Empty() {
				t.Errorf("%s: the canvas must get no input", what)
			}
			if l.Canvas.Dx() < 150 || l.Canvas.Dy() < 150 {
				t.Errorf("%s: the canvas %v is too small beside the mixer", what, l.Canvas.Size())
			}
			if l.Dock == layout.DockBottom {
				if l.Panel.Dy()*100 > sz.Y*layout.MixerMaxFrac+100 || l.Panel.Dy() < normal.Panel.Dy() {
					t.Errorf("%s: panel %d high (normal %d, window %d)", what, l.Panel.Dy(), normal.Panel.Dy(), sz.Y)
				}
			}
			for _, name := range []string{"color wheel", "preview", "field vimg.hex", "alpha", "add color", "apply color", "remove color", "back"} {
				r := find(t, s, name)
				if !r.In(l.Panel) {
					t.Errorf("%s: %q %v is outside the panel %v", what, name, r, l.Panel)
				}
			}
			// closing the mixer gives the normal panel back
			tap(s, center(find(t, s, "back")))
			idleFrames(s, 2)
			if v.tpage != tpNone || s.tl.Panel != normal.Panel {
				t.Errorf("%s: the panel did not return to %v: %v", what, normal.Panel, s.tl.Panel)
			}
		}
	}
}

func TestTouchPanelsDoNotScroll(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 800), layout.Auto, true)
	v := &s.vimg
	for tab := layout.TTab(0); tab < layout.NumTTabs; tab++ {
		v.ttab = tab
		idleFrames(s, 1)
		for i := 0; i < 5; i++ {
			s.ui.Clear()
			s.ui.MX, s.ui.MY = s.tl.Content.Min.X+60, s.tl.Content.Min.Y+30
			s.ui.Wheel = -3
			s.frame()
		}
	}
	if v.sideScroll != 0 || v.toolScroll != 0 || v.frameScroll != 0 || v.animScroll != 0 {
		t.Fatal("the touch panels must not scroll")
	}
	// a drag over a panel is not a scroll either
	step := func(ts ...input.Touch) { s.ui.Clear(); s.handleTouches(ts); s.frame() }
	c := s.tl.Content
	step(input.Touch{ID: 1, Pos: image.Pt(c.Min.X+100, c.Max.Y-20)})
	for i := 1; i < 8; i++ {
		step(input.Touch{ID: 1, Pos: image.Pt(c.Min.X+100, c.Max.Y-20-i*10)})
	}
	step()
	step()
	if v.sideScroll != 0 {
		t.Fatal("a drag scrolled a panel")
	}
}

// find returns the target with the name.
func find(t *testing.T, s *App, name string) image.Rectangle {
	t.Helper()
	for _, a := range s.targets {
		if a.name == name {
			return a.r
		}
	}
	t.Fatalf("no target %q among %d", name, len(s.targets))
	return image.Rectangle{}
}

func center(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

func tap(s *App, p image.Point) {
	s.ui.Clear()
	s.handleTouches([]input.Touch{{ID: 1, Pos: p}})
	s.frame()
	s.ui.Clear()
	s.handleTouches(nil)
	s.frame()
	s.ui.Clear() // the release of the tap
	s.handleTouches(nil)
	s.frame()
}

func TestTouchPaletteIsReachableInTwoTaps(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, true)
		v := &s.vimg
		// from drawing: another tab is open
		v.ttab = layout.TTFrames
		idleFrames(s, 2)
		taps := 0
		tap(s, center(find(t, s, "tab Color")))
		taps++
		if v.ttab != layout.TTColor {
			t.Fatalf("%v: the Color tab did not open", sz)
		}
		// the palette is already visible: pick a swatch of the page (tap 2)
		var want int
		var r image.Rectangle
		for _, a := range s.targets {
			if _, err := fmt.Sscanf(a.name, "color %d", &want); err == nil {
				r = a.r
				break
			}
		}
		tap(s, center(r))
		taps++
		if v.color != want || taps > 2 {
			t.Fatalf("%v: color %d, wanted %d in %d taps", sz, v.color, want, taps)
		}
	}
}

func TestTouchEveryColorAndLayerAndFrameIsReachable(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 640), layout.Auto, true)
	v := &s.vimg
	reach := func(tab layout.TTab, prefix, next string, want int) {
		v.ttab = tab
		idleFrames(s, 2)
		seen := map[int]bool{}
		for page := 0; page < 400; page++ {
			for _, a := range s.targets {
				var i int
				if strings.HasPrefix(a.name, prefix+" ") {
					if _, err := fmt.Sscanf(a.name, prefix+" %d", &i); err == nil {
						seen[i] = true
					}
				}
			}
			var nr image.Rectangle
			for _, a := range s.targets {
				if a.name == next {
					nr = a.r
				}
			}
			if nr.Empty() {
				break
			}
			tap(s, center(nr))
		}
		if len(seen) < want {
			t.Fatalf("%s: %d of %d reachable", prefix, len(seen), want)
		}
	}
	reach(layout.TTLayers, "layer", "layer next", len(v.layers()))
	reach(layout.TTFrames, "frame", "frame next", len(v.ed.Doc.Frames))
	reach(layout.TTAnims, "anim", "anim next", len(v.ed.Doc.Anims))
}

func TestTouchCurrentLayerAndFrameStayVisible(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 640), layout.Auto, true)
	v := &s.vimg
	v.selectFrame(33)
	v.selectLayer(7)
	for _, c := range []struct {
		tab    layout.TTab
		prefix string
		want   int
	}{{layout.TTLayers, "layer", 7}, {layout.TTFrames, "frame", 33}} {
		v.ttab = c.tab
		idleFrames(s, 2)
		ok := false
		for _, a := range s.targets {
			if a.name == fmt.Sprintf("%s %d", c.prefix, c.want) {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("the current %s %d is not on the visible page", c.prefix, c.want)
		}
	}
}

func TestTouchToolColumnSelectsTools(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, false)
		v := &s.vimg
		l := s.tl
		if l.Tools.Min.X != 0 {
			t.Fatalf("%v: tools not at the left edge", sz)
		}
		tap(s, center(find(t, s, "tool "+vimgToolNames[toolFill])))
		if v.leftTool != toolFill {
			t.Fatalf("%v: tool %v", sz, v.leftTool)
		}
		tap(s, center(find(t, s, "tool "+vimgToolNames[toolLine])))
		if v.leftTool != toolLine {
			t.Fatalf("%v: tool %v", sz, v.leftTool)
		}
	}
}

func TestTouchColorMixerDragsDoNotDraw(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, false)
		v := &s.vimg
		before := append([]byte(nil), v.ed.Doc.Frames[0].Layers[0].Pix...)
		hist := v.ed.Hist.Len()
		tap(s, center(find(t, s, "current color")))
		if v.tpage != tpColor {
			t.Fatalf("%v: the mixer did not open", sz)
		}
		w, sq, _, _ := mixerGeom(s.tl.Panel.Inset(4))
		step := func(p image.Point, down bool) {
			s.ui.Clear()
			if down {
				s.handleTouches([]input.Touch{{ID: 1, Pos: p}})
			} else {
				s.handleTouches(nil)
			}
			s.frame()
		}
		// drag along the ring: the hue follows the angle
		start := v.picker.H
		var last image.Point
		for _, h := range []float64{0.1, 0.35, 0.6, 0.85} {
			rp := w.RingPoint(h)
			last = image.Pt(int(rp.X+0.5), int(rp.Y+0.5))
			step(last, true)
			step(last, true)
		}
		step(last, false)
		if v.picker.H == start {
			t.Fatalf("%v: the ring did not change the hue", sz)
		}
		if got := w.HueAt(editor.Point{X: float64(last.X), Y: float64(last.Y)}); got < 0.8 || got > 0.9 || abs(v.picker.H-got) > 0.01 {
			t.Fatalf("%v: hue %v, ring angle %v", sz, v.picker.H, got)
		}
		// drag in the triangle, also far outside it (clamped to the triangle)
		a, wh, _ := w.Vertices(v.picker.H)
		for _, p := range []editor.Point{{X: float64(sq.Min.X), Y: float64(sq.Min.Y) + 3}, {X: (a.X + wh.X) / 2, Y: (a.Y + wh.Y) / 2}} {
			q := image.Pt(int(p.X), int(p.Y))
			step(q, true)
			step(q, true)
			step(image.Point{}, false)
		}
		step(image.Point{}, false)
		step(image.Point{}, false)
		cand := v.picker
		if cand.S < 0 || cand.S > 1 || cand.V < 0 || cand.V > 1 {
			t.Fatalf("%v: s=%v v=%v", sz, cand.S, cand.V)
		}
		// the preview is live; the palette and the canvas did not change
		if v.picker.RGBA() == v.selectedRGBA() && v.picker.H != start {
			t.Logf("%v: picker equals the selected color (possible)", sz)
		}
		if hex := vimg.FormatColor(v.picker.RGBA()); v.pickerHex != hex {
			t.Fatalf("%v: hex %q does not follow the picker %q", sz, v.pickerHex, hex)
		}
		pix := v.ed.Doc.Frames[0].Layers[0].Pix
		if string(pix) != string(before) || v.ed.Hist.Len() != hist {
			t.Fatalf("%v: a color gesture changed the canvas or the history", sz)
		}
		// Add puts the color in the palette
		n := len(v.ed.Doc.Palette)
		want := v.picker.RGBA()
		tap(s, center(find(t, s, "add color")))
		if v.tpage != tpNone || len(v.ed.Doc.Palette) != n+1 || v.selectedRGBA() != want {
			t.Fatalf("%v: Add: page %v, palette %d->%d, color %v want %v", sz, v.tpage, n, len(v.ed.Doc.Palette), v.selectedRGBA(), want)
		}
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

func TestTouchMixerKeyboardDoesNotCoverTheHexField(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, false)
		v := &s.vimg
		v.tpage = tpColor
		idleFrames(s, 2)
		hex := find(t, s, "field vimg.hex")
		inset := s.h * 40 / 100 // a keyboard takes about 40% of the screen
		lift := softkb.Lift(hex.Min.Y, hex.Max.Y, s.h, inset, kbMargin)
		if hex.Max.Y-lift > s.h-inset {
			t.Fatalf("%v: the hex field %v stays under the keyboard (lift %d, keyboard %d)", sz, hex, lift, inset)
		}
		if hex.Min.Y-lift < 0 {
			t.Fatalf("%v: the hex field is lifted off the screen", sz)
		}
	}
}

func TestTouchMixerMatchesRGBA(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 800), layout.Auto, false)
	v := &s.vimg
	v.tpage = tpColor
	idleFrames(s, 2)
	w, _, _, _ := mixerGeom(s.tl.Panel.Inset(4))
	// a point on the pure-hue corner of the triangle gives the fully saturated hue
	v.picker = editor.NewCandidate(color.NRGBA{10, 20, 30, 255})
	v.picker.SetHueAt(w, w.RingPoint(0))
	a, _, _ := w.Vertices(0)
	v.picker.SetSVAt(w, a)
	if v.picker.RGBA() != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("%v", v.picker.RGBA())
	}
}

func TestTouchBarAndPanelNeverCoverEachOther(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, true)
		l := s.tl
		if l.Canvas.Overlaps(l.Panel) || l.Canvas.Overlaps(l.Tools) || l.Bar.Overlaps(l.Tools) {
			t.Fatalf("%v: areas overlap", sz)
		}
		if l.Canvas.Dx() < 150 || l.Canvas.Dy() < 190 {
			t.Fatalf("%v: canvas %v is too small", sz, l.Canvas.Size())
		}
		frac := float64(l.Panel.Dy()) / float64(sz.Y)
		if l.Dock == layout.DockBottom && frac > 0.27 {
			t.Fatalf("%v: the bottom panel takes %.0f%% of the height", sz, frac*100)
		}
	}
}

// A list drawn after an action of the same frame must see the document as the
// action left it (deleting a layer used to leave the chip list reading the old
// layer slice).
func TestTouchActionsThatChangeTheListsDoNotLeaveStaleState(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 640), layout.Auto, true)
	v := &s.vimg
	for _, c := range []struct {
		tab  layout.TTab
		name string
	}{{layout.TTLayers, "layer del"}, {layout.TTFrames, "frame del"}, {layout.TTAnims, "anim del"}} {
		v.ttab = c.tab
		idleFrames(s, 2)
		if c.tab == layout.TTAnims {
			for len(v.ed.Doc.Anims) < 4 {
				v.ed.AddAnim(vimg.Anim{Name: fmt.Sprint("n", len(v.ed.Doc.Anims)), DurationMs: 100, Frames: []int{0}})
			}
			v.selectAnim(0)
			idleFrames(s, 1)
		}
		for i := 0; i < 60; i++ {
			tap(s, center(find(t, s, c.name)))
			if err := checkApp(s); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
	}
}

// dragTouch moves one finger from a to b in steps, lifts it, and waits until
// the content has stopped coasting.
func dragTouch(s *App, a, b image.Point, steps int) {
	flingTouch(s, a, b, steps)
	settle(s)
}

// settle runs idle frames until no strip is coasting.
func settle(s *App) {
	for i := 0; i < 1000 && (s.vimg.toolScr.Moving() || s.vimg.clrScr.Moving()); i++ {
		idleFrames(s, 1)
	}
}

// flingTouch is a drag without the wait: the strip may still be coasting.
func flingTouch(s *App, a, b image.Point, steps int) {
	step := func(ts ...input.Touch) { s.ui.Clear(); s.handleTouches(ts); s.frame() }
	step(input.Touch{ID: 1, Pos: a})
	for i := 1; i <= steps; i++ {
		step(input.Touch{ID: 1, Pos: a.Add(b.Sub(a).Mul(i).Div(steps))})
	}
	step()
	step()
}

func colorTargets(s *App) map[int]image.Rectangle {
	m := map[int]image.Rectangle{}
	for _, a := range s.targets {
		var i int
		if _, err := fmt.Sscanf(a.name, "color %d", &i); err == nil && strings.HasPrefix(a.name, "color ") {
			m[i] = a.r
		}
	}
	return m
}

func TestTouchPaletteRowScrollsSideways(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, true)
		v := &s.vimg
		v.ttab = layout.TTColor
		v.selectColor(0)
		idleFrames(s, 2)
		first := colorTargets(s)
		if _, ok := first[0]; !ok || len(first) >= len(v.ed.Doc.Palette) {
			t.Fatalf("%v: %d of %d colors visible, color 0 %v", sz, len(first), len(v.ed.Doc.Palette), ok)
		}
		before := append([]byte(nil), v.ed.Doc.Frames[0].Layers[0].Pix...)
		hist, col, off := v.ed.Hist.Len(), v.color, int(v.clrScr.Off)
		// a drag to the left scrolls the row and selects nothing
		from := center(first[1])
		dragTouch(s, from, from.Sub(image.Pt(150, 0)), 10)
		if v.color != col || int(v.clrScr.Off) <= off || v.ed.Hist.Len() != hist || string(v.ed.Doc.Frames[0].Layers[0].Pix) != string(before) {
			t.Fatalf("%v: drag: color %d->%d, offset %d->%d", sz, col, v.color, off, int(v.clrScr.Off))
		}
		if _, ok := colorTargets(s)[0]; ok {
			t.Fatalf("%v: color 0 is still visible after scrolling", sz)
		}
		// a tap after the scroll selects the swatch that is under the finger
		vis := colorTargets(s)
		k, r := -1, image.Rectangle{}
		for i, rr := range vis {
			if i > k && rr.Dx() >= clrMin {
				k, r = i, rr
			}
		}
		if k < 0 {
			t.Fatalf("%v: no swatch after scrolling", sz)
		}
		tap(s, center(r))
		if v.color != k {
			t.Fatalf("%v: tapped color %d, got %d", sz, k, v.color)
		}
		// dragging right comes back; far past the end stops at the last color
		dragTouch(s, center(r), center(r).Add(image.Pt(5000, 0)), 20)
		if int(v.clrScr.Off) != 0 {
			t.Fatalf("%v: offset %d after dragging back", sz, int(v.clrScr.Off))
		}
		for i := 0; i < 80; i++ {
			dragTouch(s, image.Pt(s.tl.Content.Max.X-20, s.tl.Content.Min.Y+30), image.Pt(s.tl.Content.Min.X+80, s.tl.Content.Min.Y+30), 3)
		}
		if _, ok := colorTargets(s)[len(v.ed.Doc.Palette)-1]; !ok {
			t.Fatalf("%v: the last color is not reachable", sz)
		}
		// the current color is scrolled into view when it changes
		v.selectColor(100)
		idleFrames(s, 2)
		if _, ok := colorTargets(s)[100]; !ok {
			t.Fatalf("%v: the current color is not visible", sz)
		}
		v.selectColor(3)
		idleFrames(s, 2)
		if _, ok := colorTargets(s)[3]; !ok {
			t.Fatalf("%v: the current color 3 is not visible", sz)
		}
	}
}

func TestTouchToolColumnScrollsAndKeepsTheToolVisible(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, false)
		v := &s.vimg
		col := s.tl.Tools
		toolRects := func() map[string]image.Rectangle {
			m := map[string]image.Rectangle{}
			for _, a := range s.targets {
				if strings.HasPrefix(a.name, "tool ") {
					m[a.name] = a.r
					if !a.r.In(col) {
						t.Fatalf("%v: %s %v outside the column %v", sz, a.name, a.r, col)
					}
				}
			}
			return m
		}
		if len(toolRects()) == 0 {
			t.Fatalf("%v: no tools", sz)
		}
		before := append([]byte(nil), v.ed.Doc.Frames[0].Layers[0].Pix...)
		hist := v.ed.Hist.Len()
		// a drag up scrolls, selects nothing and draws nothing
		tool := v.leftTool
		for i := 0; i < 4; i++ {
			dragTouch(s, image.Pt(col.Min.X+20, col.Max.Y-30), image.Pt(col.Min.X+20, col.Min.Y+20), 6)
		}
		if v.leftTool != tool || v.ed.Hist.Len() != hist || string(v.ed.Doc.Frames[0].Layers[0].Pix) != string(before) {
			t.Fatalf("%v: a drag in the tool column changed the tool or the image", sz)
		}
		rs := toolRects()
		if _, ok := rs["tool center"]; !ok {
			t.Fatalf("%v: the last button is not reachable (offset %d)", sz, int(v.toolScr.Off))
		}
		if _, ok := rs["tool "+vimgToolNames[toolPencil]]; ok && s.tl.ToolContent(10+numToolExtras) > col.Dy() {
			if r := rs["tool "+vimgToolNames[toolPencil]]; r.Dy() >= layout.TouchTarget-2 {
				t.Fatalf("%v: the first tool is fully visible at the end of a scrolled column", sz)
			}
		}
		// dragging down brings the first tools back; a tap selects what is under the finger
		for i := 0; i < 4; i++ {
			dragTouch(s, image.Pt(col.Min.X+20, col.Min.Y+20), image.Pt(col.Min.X+20, col.Max.Y-30), 6)
		}
		if int(v.toolScr.Off) != 0 {
			t.Fatalf("%v: offset %d after dragging back", sz, int(v.toolScr.Off))
		}
		tap(s, center(find(t, s, "tool "+vimgToolNames[toolLine])))
		if _, ok := toolRects()["tool "+vimgToolNames[toolLine]]; !ok || v.leftTool != toolLine {
			t.Fatalf("%v: tool %v", sz, v.leftTool)
		}
		// the current tool is scrolled into view when it changes (e.g. by key)
		v.assignTool(0, toolPencil)
		idleFrames(s, 2)
		if r, ok := toolRects()["tool "+vimgToolNames[toolPencil]]; !ok || r.Dy() < layout.TouchTarget-2 {
			t.Fatalf("%v: the current tool is not fully visible: %v", sz, r)
		}
		v.assignTool(0, toolMoveSel)
		idleFrames(s, 2)
		if r, ok := toolRects()["tool "+vimgToolNames[toolMoveSel]]; !ok || r.Dy() < layout.TouchTarget-2 {
			t.Fatalf("%v: the current tool is not fully visible: %v", sz, r)
		}
		// the column is one column
		for _, r := range toolRects() {
			if r.Min.X < col.Min.X || r.Max.X > col.Max.X {
				t.Fatalf("%v: a tool leaves the single column", sz)
			}
		}
	}
}

func TestTouchMixerCanvasGetsNoInputAndHexIsVisible(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, false)
		v := &s.vimg
		tap(s, center(find(t, s, "current color")))
		if v.tpage != tpColor {
			t.Fatalf("%v: the mixer did not open", sz)
		}
		before := append([]byte(nil), v.ed.Doc.Frames[0].Layers[0].Pix...)
		c := s.tl.Canvas
		dragTouch(s, c.Min.Add(image.Pt(20, 20)), c.Max.Sub(image.Pt(20, 20)), 8)
		tap(s, center(c))
		if v.ed.Hist.Len() != 0 || string(v.ed.Doc.Frames[0].Layers[0].Pix) != string(before) {
			t.Fatalf("%v: a gesture on the canvas drew while the mixer was open", sz)
		}
		hex := find(t, s, "field vimg.hex")
		if !hex.In(s.tl.Panel) || hex.Dy() < 44 {
			t.Fatalf("%v: the hex field %v is outside the panel %v", sz, hex, s.tl.Panel)
		}
	}
}

// tapFor holds one finger at p (with a small jitter) for n frames, lifts it,
// and runs the frames after the lift like the real loop does.
func tapFor(s *App, p image.Point, n int, jitter int) {
	step := func(ts ...input.Touch) { s.ui.Clear(); s.handleTouches(ts); s.frame() }
	for i := 0; i < n; i++ {
		q := p
		if jitter > 0 && i%2 == 1 {
			q = p.Add(image.Pt(jitter, -jitter))
		}
		step(input.Touch{ID: 1, Pos: q})
	}
	step()
	step()
	step()
}

func TestTouchTapsWorkOnTheFirstTapAtAnyDuration(t *testing.T) {
	for _, sz := range touchSizes {
		for n := 1; n <= 20; n++ {
			for _, jit := range []int{0, 3, 8, 11} {
				s := newTouchEditor(t, sz, layout.Auto, true)
				v := &s.vimg
				what := fmt.Sprintf("%v frames=%d jitter=%d", sz, n, jit)
				// a tool
				tapFor(s, center(find(t, s, "tool "+vimgToolNames[toolLine])), n, jit)
				if v.leftTool != toolLine {
					t.Fatalf("%s: tool tap ignored (tool %v)", what, v.leftTool)
				}
				// a palette color
				v.ttab = layout.TTColor
				idleFrames(s, 2)
				cs := colorTargets(s)
				want := 5
				r, ok := cs[want]
				if !ok {
					t.Fatalf("%s: color 5 not visible", what)
				}
				tapFor(s, center(r), n, jit)
				if v.color != want {
					t.Fatalf("%s: color tap ignored (%d)", what, v.color)
				}
				// a tab
				tapFor(s, center(find(t, s, "tab Layers")), n, jit)
				if v.ttab != layout.TTLayers {
					t.Fatalf("%s: tab tap ignored", what)
				}
				// top bar: undo needs history; Menu opens a dialog
				tapFor(s, center(find(t, s, "menu")), n, jit)
				if s.dlg == nil {
					t.Fatalf("%s: Menu tap ignored", what)
				}
			}
		}
	}
}

func canvasState(s *App) string {
	v := &s.vimg
	return fmt.Sprint(v.panX, v.panY, v.zoom, v.ed.Hist.Len(), string(v.ed.Doc.Frames[0].Layers[0].Pix))
}

// A drag belongs to the region where it began: running into the end of the
// list, leaving the region or going over the canvas never moves the canvas.
func TestTouchScrollDoesNotChainToTheCanvas(t *testing.T) {
	for _, sz := range touchSizes {
		s := newTouchEditor(t, sz, layout.Auto, true)
		v := &s.vimg
		v.ttab = layout.TTColor
		idleFrames(s, 2)
		before := canvasState(s)
		col, c := s.tl.Tools, s.tl.Canvas
		cc := s.tl.Content
		// the tool column: far down, up, off to the side and over the canvas
		for _, to := range []image.Point{
			{col.Min.X + 20, col.Min.Y - 3000}, {col.Min.X + 20, col.Max.Y + 3000},
			{c.Max.X - 10, c.Min.Y + 30}, c.Min.Add(c.Size().Div(2)),
		} {
			from := image.Pt(col.Min.X+20, col.Min.Y+col.Dy()/2)
			dragTouch(s, from, to, 25)
			if got := canvasState(s); got != before {
				t.Fatalf("%v: a tool column drag to %v moved the canvas", sz, to)
			}
		}
		// the palette row: past both ends, out of the panel and over the canvas
		y := cc.Min.Y + 30
		for _, to := range []image.Point{{cc.Min.X - 600, y}, {cc.Max.X + 600, y}, {cc.Min.X + 150, c.Min.Y + 40}, {cc.Min.X + 150, c.Max.Y - 40}} {
			from := image.Pt(cc.Max.X-30, y)
			for i := 0; i < 3; i++ {
				dragTouch(s, from, to, 25)
			}
			if got := canvasState(s); got != before {
				t.Fatalf("%v: a palette drag to %v moved the canvas", sz, to)
			}
		}
		if v.color != 1 {
			t.Fatalf("%v: a drag selected color %d", sz, v.color)
		}
	}
}

func TestTouchPaletteScrollGainAndFling(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 800), layout.Auto, true)
	v := &s.vimg
	v.ttab = layout.TTColor
	v.selectColor(0)
	idleFrames(s, 2)
	cc := s.tl.Content
	y := cc.Min.Y + 30
	from := image.Pt(cc.Max.X-20, y)
	// slow drag: 3 px per frame (180 px/s): while the finger is down the content
	// moves 2x the finger (the first Slop pixels only decide that it is a drag)
	step := func(ts ...input.Touch) { s.ui.Clear(); s.handleTouches(ts); s.frame() }
	for i := 0; i <= 20; i++ {
		step(input.Touch{ID: 1, Pos: from.Sub(image.Pt(3*i, 0))})
	}
	moved := v.clrScr.Off
	if moved < 2*(60-input.Slop-3) || moved > 2*60+1 {
		t.Fatalf("slow drag of 60 moved the palette by %v (want about 2x)", moved)
	}
	step()
	settle(s)
	// a fast flick coasts after the finger is up, then stops
	v.clrScr.Set(0, 1e9)
	flingTouch(s, from, from.Sub(image.Pt(150, 0)), 4)
	at := v.clrScr.Off
	if !v.clrScr.Moving() {
		t.Fatal("a fast flick must coast")
	}
	idleFrames(s, 10)
	if v.clrScr.Off <= at {
		t.Fatal("no coasting")
	}
	// a tap on the moving strip stops it and selects nothing ...
	colorBefore := v.color
	var r image.Rectangle
	for _, rr := range colorTargets(s) {
		if rr.Dx() >= clrMin {
			r = rr
			break
		}
	}
	tapFor(s, center(r), 2, 0)
	if v.clrScr.Moving() || v.color != colorBefore {
		t.Fatalf("tap on a coasting strip: moving %v, color %d -> %d", v.clrScr.Moving(), colorBefore, v.color)
	}
	// ... the next tap selects
	stopped := v.clrScr.Off
	idleFrames(s, 5)
	if v.clrScr.Off != stopped {
		t.Fatal("the strip moved after it was stopped")
	}
	k := -1
	for i, rr := range colorTargets(s) {
		if rr.Dx() >= clrMin {
			k, r = i, rr
			break
		}
	}
	tapFor(s, center(r), 2, 0)
	if v.color != k {
		t.Fatalf("tap on a still strip: wanted %d got %d", k, v.color)
	}
}

func TestTouchToolColumnCoastsAndStopsAtTheEnd(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 480), layout.Auto, false)
	v := &s.vimg
	col := s.tl.Tools
	from := image.Pt(col.Min.X+20, col.Max.Y-40)
	flingTouch(s, from, from.Sub(image.Pt(0, 90)), 3)
	if !v.toolScr.Moving() {
		t.Fatal("no fling")
	}
	settle(s)
	maxOff := float64(s.tl.ToolContent(10+numToolExtras) - col.Dy())
	if v.toolScr.Off != maxOff {
		t.Fatalf("the fling stops at the end: %v of %v", v.toolScr.Off, maxOff)
	}
	// 1:1 for slow drags: finger 100 px (beyond the slop), column 100-ish
	v.toolScr.Set(0, maxOff)
	from = image.Pt(col.Min.X+20, col.Min.Y+20)
	flingTouch(s, from, from.Add(image.Pt(0, 0)), 1)
	settle(s)
	flingTouch(s, image.Pt(col.Min.X+20, col.Max.Y-40), image.Pt(col.Min.X+20, col.Max.Y-40-80), 40)
	settle(s)
	if v.toolScr.Off < 60 || v.toolScr.Off > 100 {
		t.Fatalf("a slow drag of 80 moved the tools by %v", v.toolScr.Off)
	}
}

func TestTouchSelectionInViewDoesNotFightTheFling(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 480), layout.Auto, false)
	v := &s.vimg
	col := s.tl.Tools
	from := image.Pt(col.Min.X+20, col.Max.Y-40)
	flingTouch(s, from, from.Sub(image.Pt(0, 300)), 5)
	v.assignTool(0, toolEraser) // the key: brings the eraser into view
	idleFrames(s, 1)
	if v.toolScr.Moving() {
		t.Fatal("the jump must stop the coasting")
	}
	off := v.toolScr.Off
	idleFrames(s, 30)
	if v.toolScr.Off != off || off != 48 {
		t.Fatalf("offset %v -> %v", off, v.toolScr.Off)
	}
}
