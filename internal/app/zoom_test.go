package app

import (
	"image"
	"math"
	"testing"

	"github.com/mefoxdev/vimg/internal/input"
)

// The screen pixel -> image pixel mapping must be the one the nearest filter
// draws: the pixel under the center of the screen pixel. span and index are
// inverse to each other at every zoom and origin, also left of / above the
// screen (negative coordinates).
func TestIndexAndSpanAgreeAtFractionalZooms(t *testing.T) {
	p := newPad(t, 37, 23)
	v := p.v()
	for _, z := range []float64{0.25, 0.5, 0.7, 1, 1.25, 1.37, 2.5, 3, 7.9, 8, 11.11, 64} {
		v.zoom = z
		for _, o := range []int{-1000, -37, -1, 0, 1, 5, 101} {
			for i := -3; i < 40; i++ {
				a, b := v.span(o, i), v.span(o, i+1)
				if b < a {
					t.Fatalf("zoom %v: span(%d) %d > span(%d) %d", z, i, a, i+1, b)
				}
				for x := a; x < b; x++ {
					if got := v.index(o, x); got != i {
						t.Fatalf("zoom %v origin %d: screen %d is in pixel %d but index says %d", z, o, x, i, got)
					}
				}
				if a < b { // the pixel is drawn: its first screen pixel is inside it
					if v.index(o, a-1) == i || v.index(o, b) == i {
						t.Fatalf("zoom %v origin %d: pixel %d leaks outside [%d,%d)", z, o, i, a, b)
					}
				}
			}
		}
	}
}

func TestPixelAtMatchesDrawnPixelsAtFractionalZoomAndPan(t *testing.T) {
	p := newPad(t, 16, 9)
	v := p.v()
	for _, z := range []float64{0.5, 1.37, 2.5, 8.3, 13} {
		for _, pan := range [][2]float64{{0, 0}, {-123.4, 55.5}, {200.25, -300.75}} {
			v.zoom, v.panX, v.panY = z, pan[0], pan[1]
			r := v.canvasRect(p.view)
			for y := 0; y < 9; y++ {
				for x := 0; x < 16; x++ {
					a := image.Pt(v.span(r.Min.X, x), v.span(r.Min.Y, y))
					b := image.Pt(v.span(r.Min.X, x+1)-1, v.span(r.Min.Y, y+1)-1)
					for _, q := range []image.Point{a, b, pixelCenter(v, r, x, y)} {
						if q.X < v.span(r.Min.X, x) || q.Y < v.span(r.Min.Y, y) || q.X >= v.span(r.Min.X, x+1) || q.Y >= v.span(r.Min.Y, y+1) {
							continue // a pixel narrower than a screen pixel owns none
						}
						px, py, ok := v.pixelAt(r, q)
						if !ok || px != x || py != y {
							t.Fatalf("zoom %v pan %v: screen %v is pixel (%d,%d), got (%d,%d,%v)", z, pan, q, x, y, px, py, ok)
						}
					}
				}
			}
			// the very last screen pixels of the rect belong to the last pixel
			if px, py, ok := v.pixelAt(r, r.Max.Sub(image.Pt(1, 1))); !ok || px != 15 || py != 8 {
				t.Fatalf("zoom %v: last corner is (%d,%d,%v)", z, px, py, ok)
			}
			if _, _, ok := v.pixelAt(r, r.Max); ok {
				t.Fatal("outside the rect")
			}
		}
	}
}

// Drawing with the mouse paints the pixel that the cursor is shown over.
func TestPaintHitsTheShownPixelAtFractionalZoom(t *testing.T) {
	for _, z := range []float64{0.5, 1.37, 2.6, 5.5} {
		p := newPad(t, 20, 20)
		v := p.v()
		v.zoom, v.panX, v.panY = z, -13.3, 7.7
		v.color = pxRed
		r := v.canvasRect(p.view)
		target := image.Pt(7, 11)
		pos := pixelCenter(v, r, target.X, target.Y)
		wantX, wantY, ok := v.pixelAt(r, pos)
		if !ok || wantX != target.X || wantY != target.Y {
			continue // not representable at this zoom
		}
		p.frame(pos, []int{0}, nil)
		p.frame(pos, nil, []int{0})
		p.frame(pos, nil, nil)
		if v.ed.Doc.At(v.frame, v.layer, target.X, target.Y) != pxRed {
			t.Fatalf("zoom %v: the pixel under the cursor was not painted", z)
		}
	}
}

func TestZoomLimitsAndSteps(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	s := p.s
	s.lay.Canvas = p.view
	v.zoom = 8
	s.zoomStep(vimgZoomStep)
	if !approx(v.zoom, 10) {
		t.Fatalf("+ gives %v", v.zoom)
	}
	s.zoomStep(1 / vimgZoomStep)
	s.zoomStep(1 / vimgZoomStep)
	if !approx(v.zoom, 6.4) {
		t.Fatalf("- gives %v", v.zoom)
	}
	for i := 0; i < 60; i++ {
		s.zoomStep(vimgZoomStep)
	}
	if v.zoom != vimgMaxZoom {
		t.Fatalf("max %v", v.zoom)
	}
	for i := 0; i < 80; i++ {
		s.zoomStep(1 / vimgZoomStep)
	}
	if v.zoom != vimgMinZoom {
		t.Fatalf("min %v", v.zoom)
	}
	if zoomLabel(1.37) != "137%" || zoomLabel(8) != "800%" || zoomLabel(0.25) != "25%" {
		t.Fatalf("labels %s %s", zoomLabel(1.37), zoomLabel(8))
	}
	// the point in the middle of the view stays put
	v.zoom, v.panX, v.panY = 4, 0, 0
	mid := image.Pt(200, 200)
	ox, oy := v.origin(p.view)
	fx, fy := (200-ox)/v.zoom, (200-oy)/v.zoom
	s.zoomStep(vimgZoomStep)
	nx, ny := v.origin(p.view)
	if math.Abs(nx+fx*v.zoom-float64(mid.X)) > 1e-9 || math.Abs(ny+fy*v.zoom-float64(mid.Y)) > 1e-9 {
		t.Fatal("zoom step must keep the middle of the view")
	}
}

func TestCycleZoomFitHundredWhole(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	view := p.view // 400x400: fit = 384/16 = 24
	v.zoom, v.panX = 3.3, 40
	v.cycleZoom(view)
	if !approx(v.zoom, 24) || v.panX != 0 {
		t.Fatalf("fit %v", v.zoom)
	}
	v.cycleZoom(view)
	if !approx(v.zoom, 1) {
		t.Fatalf("100%% %v", v.zoom)
	}
	v.cycleZoom(view)
	if !approx(v.zoom, 24) {
		t.Fatalf("whole %v", v.zoom)
	}
	// an image that fits at a fractional zoom: fit is exact, whole rounds down
	p2 := newPad(t, 100, 100)
	v2 := p2.v()
	v2.cycleZoom(p2.view)
	if !approx(v2.zoom, 3.84) {
		t.Fatalf("fractional fit %v", v2.zoom)
	}
	v2.cycleZoom(p2.view)
	v2.cycleZoom(p2.view)
	if !approx(v2.zoom, 3) {
		t.Fatalf("whole fit %v", v2.zoom)
	}
}

// ctrl+wheel multiplies the zoom smoothly around the cursor.
func TestWheelZoomIsMultiplicativeAroundTheCursor(t *testing.T) {
	p := newPad(t, 32, 32)
	v := p.v()
	v.zoom = 8
	pt := p.at(5, 5)
	ox, oy := v.origin(p.view)
	fx, fy := (float64(pt.X)-ox)/v.zoom, (float64(pt.Y)-oy)/v.zoom
	p.frame(pt, nil, nil, pin{ctrl: true, sy: 40})
	p.frame(pt, nil, nil, pin{ctrl: true, sy: 40})
	if !approx(v.zoom, 8*vimgWheelZoom*vimgWheelZoom) {
		t.Fatalf("zoom %v", v.zoom)
	}
	nx, ny := v.origin(p.view)
	if math.Abs(nx+fx*v.zoom-float64(pt.X)) > 1e-6 || math.Abs(ny+fy*v.zoom-float64(pt.Y)) > 1e-6 {
		t.Fatal("the point under the cursor moved")
	}
	p.frame(pt, nil, nil, pin{ctrl: true, sy: -40})
	if !approx(v.zoom, 8*vimgWheelZoom) {
		t.Fatalf("zoom out %v", v.zoom)
	}
}

// ---- pinch ----

func pinchApp(t *testing.T) (*App, func(ts ...input.Touch)) {
	t.Helper()
	s := newUIApp(t, image.Pt(360, 800))
	s.touchMode = true
	setMetrics(true)
	openNew(t, s, 16, 16)
	step := func(ts ...input.Touch) {
		s.ui.Clear()
		s.handleTouches(ts)
		s.frame()
	}
	step()
	step()
	s.vimg.zoom = 8 // the first frame fitted the image
	step()
	t.Cleanup(func() { setMetrics(false) })
	return s, step
}

func TestPinchIsContinuousAndKeepsThePointUnderTheFingers(t *testing.T) {
	s, step := pinchApp(t)
	v := &s.vimg
	c := s.lay.Canvas
	mid := image.Pt((c.Min.X+c.Max.X)/2, (c.Min.Y+c.Max.Y)/2)
	tp := func(id int, p image.Point) input.Touch { return input.Touch{ID: id, Pos: p} }
	// the image point under the middle between the fingers
	ox, oy := v.origin(c)
	fx, fy := (float64(mid.X)-ox)/v.zoom, (float64(mid.Y)-oy)/v.zoom
	prev := v.zoom
	step(tp(1, mid.Add(image.Pt(-40, 0))), tp(2, mid.Add(image.Pt(40, 0))))
	var seen []float64
	for d := 40; d <= 100; d += 3 { // spread slowly: small steps in, small steps out
		step(tp(1, mid.Add(image.Pt(-d, 0))), tp(2, mid.Add(image.Pt(d, 0))))
		if v.zoom < prev || v.zoom/prev > 1.1 {
			t.Fatalf("jump %v -> %v", prev, v.zoom)
		}
		prev = v.zoom
		seen = append(seen, v.zoom)
		nx, ny := v.origin(c)
		if math.Abs(nx+fx*v.zoom-float64(mid.X)) > 1e-6 || math.Abs(ny+fy*v.zoom-float64(mid.Y)) > 1e-6 {
			t.Fatalf("zoom %v: the point under the fingers moved: %v,%v want %v,%v pan %v,%v", v.zoom, nx+fx*v.zoom, ny+fy*v.zoom, mid.X, mid.Y, v.panX, v.panY)
		}
	}
	frac := 0
	for _, z := range seen {
		if z != math.Trunc(z) {
			frac++
		}
	}
	if frac < 10 {
		t.Fatalf("the zoom must be fractional, %d of %d steps were", frac, len(seen))
	}
	// the fingers swap for a new pair (one lifts, another lands elsewhere):
	// no jump of the zoom
	before := v.zoom
	step(tp(1, mid.Add(image.Pt(-100, 0))))
	step(tp(1, mid.Add(image.Pt(-100, 0))), tp(3, mid.Add(image.Pt(30, 50))))
	if math.Abs(v.zoom-before) > 1e-9 {
		t.Fatalf("a new finger changed the zoom %v -> %v", before, v.zoom)
	}
	step(tp(1, mid.Add(image.Pt(-100, 0))), tp(3, mid.Add(image.Pt(30, 52))))
	if v.zoom/before > 1.05 || before/v.zoom > 1.05 {
		t.Fatalf("zoom jumped after the new pair: %v -> %v", before, v.zoom)
	}
	// lifting the fingers keeps the zoom
	step(tp(1, mid.Add(image.Pt(-100, 0))))
	step()
	step()
	if v.zoom/before > 1.05 || before/v.zoom > 1.05 {
		t.Fatalf("lifting changed the zoom %v -> %v", before, v.zoom)
	}
}

func TestPinchIsLimited(t *testing.T) {
	s, step := pinchApp(t)
	v := &s.vimg
	c := s.lay.Canvas
	mid := image.Pt((c.Min.X+c.Max.X)/2, (c.Min.Y+c.Max.Y)/2)
	tp := func(id int, p image.Point) input.Touch { return input.Touch{ID: id, Pos: p} }
	step(tp(1, mid.Add(image.Pt(-5, 0))), tp(2, mid.Add(image.Pt(5, 0))))
	step(tp(1, mid.Add(image.Pt(-150, 0))), tp(2, mid.Add(image.Pt(150, 0))))
	if v.zoom != vimgMaxZoom {
		t.Fatalf("max %v", v.zoom)
	}
	step()
	step(tp(1, mid.Add(image.Pt(-150, 0))), tp(2, mid.Add(image.Pt(150, 0))))
	step(tp(1, mid.Add(image.Pt(-1, 0))), tp(2, mid.Add(image.Pt(1, 0))))
	if v.zoom < vimgMinZoom || v.zoom > 1 {
		t.Fatalf("min %v", v.zoom)
	}
}
