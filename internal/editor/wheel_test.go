package editor

import (
	"math"
	"math/rand"
	"testing"
)

var tw = Wheel{CX: 100, CY: 120, R: 90, Thick: 30}

func near(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestWheelVerticesAreOnInnerCircleAndTurnWithHue(t *testing.T) {
	for _, h := range []float64{0, 0.1, 0.25, 0.5, 0.9} {
		a, b, c := tw.Vertices(h)
		for _, p := range []Point{a, b, c} {
			if d := math.Hypot(p.X-tw.CX, p.Y-tw.CY); !near(d, tw.Inner(), 1e-9) {
				t.Fatalf("h=%v vertex at distance %v", h, d)
			}
		}
		if got := tw.HueAt(a); !near(got, h, 1e-9) {
			t.Fatalf("pure-hue vertex has hue %v, want %v", got, h)
		}
	}
	a, _, _ := tw.Vertices(0)
	if !near(a.X, tw.CX+tw.Inner(), 1e-9) || !near(a.Y, tw.CY, 1e-9) {
		t.Fatalf("hue 0 must point east, got %v", a)
	}
	a, _, _ = tw.Vertices(0.25) // clockwise on the screen: south
	if !near(a.X, tw.CX, 1e-9) || a.Y <= tw.CY {
		t.Fatalf("hue 0.25 must point south, got %v", a)
	}
}

func TestWheelHueAtAngle(t *testing.T) {
	cases := []struct {
		p Point
		h float64
	}{
		{Point{200, 120}, 0}, {Point{100, 220}, 0.25}, {Point{0, 120}, 0.5}, {Point{100, 20}, 0.75},
	}
	for _, c := range cases {
		if got := tw.HueAt(c.p); !near(got, c.h, 1e-9) {
			t.Fatalf("HueAt(%v) = %v, want %v", c.p, got, c.h)
		}
	}
	for i := 0; i < 1000; i++ {
		h := rand.Float64()
		if got := tw.HueAt(tw.RingPoint(h)); !near(got, h, 1e-9) {
			t.Fatalf("ring round trip %v -> %v", h, got)
		}
		if !tw.OnRing(tw.RingPoint(h)) {
			t.Fatal("ring point not on ring")
		}
	}
	if tw.OnRing(Point{tw.CX, tw.CY}) || tw.OnRing(Point{tw.CX + tw.R + 1, tw.CY}) {
		t.Fatal("center and outside are not on the ring")
	}
}

func TestWheelSVRoundTrip(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 5000; i++ {
		h, s, v := r.Float64(), r.Float64(), 0.001+0.999*r.Float64()
		p := tw.PointAt(h, s, v)
		if !tw.InTriangle(h, p) {
			t.Fatalf("PointAt(%v,%v,%v) = %v outside the triangle", h, s, v, p)
		}
		gs, gv := tw.SVAt(h, p)
		if !near(gs, s, 1e-6) || !near(gv, v, 1e-6) {
			t.Fatalf("(%v,%v) -> (%v,%v)", s, v, gs, gv)
		}
		// and the other way, from a point
		q := tw.PointAt(h, gs, gv)
		if math.Hypot(q.X-p.X, q.Y-p.Y) > 1e-6 {
			t.Fatalf("point round trip %v -> %v", p, q)
		}
	}
}

func TestWheelCorners(t *testing.T) {
	h := 0.3
	a, b, c := tw.Vertices(h)
	for _, tc := range []struct {
		p    Point
		s, v float64
	}{{a, 1, 1}, {b, 0, 1}, {c, 0, 0}} {
		s, v := tw.SVAt(h, tc.p)
		if !near(s, tc.s, 1e-9) || !near(v, tc.v, 1e-9) {
			t.Fatalf("corner %v: got (%v,%v) want (%v,%v)", tc.p, s, v, tc.s, tc.v)
		}
	}
	// the middle of the white-black edge is gray: s=0, v=0.5
	s, v := tw.SVAt(h, Point{(b.X + c.X) / 2, (b.Y + c.Y) / 2})
	if !near(s, 0, 1e-9) || !near(v, 0.5, 1e-9) {
		t.Fatalf("gray edge: (%v,%v)", s, v)
	}
}

func TestWheelClampsToNearestPointOfTheTriangle(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	for i := 0; i < 3000; i++ {
		h := r.Float64()
		p := Point{tw.CX + (r.Float64()-0.5)*400, tw.CY + (r.Float64()-0.5)*400}
		q := tw.ClampToTriangle(h, p)
		if !tw.InTriangle(h, q) && !tw.InTriangle(h, tw.ClampToTriangle(h, q)) {
			t.Fatalf("clamped point %v is outside", q)
		}
		if tw.InTriangle(h, p) {
			if q != p {
				t.Fatal("a point inside must not move")
			}
			continue
		}
		// no triangle point sampled on a grid is closer than the projection
		d := math.Hypot(q.X-p.X, q.Y-p.Y)
		for k := 0; k < 40; k++ {
			s, v := r.Float64(), r.Float64()
			o := tw.PointAt(h, s, v)
			if math.Hypot(o.X-p.X, o.Y-p.Y) < d-1e-6 {
				t.Fatalf("a closer point exists: %v vs %v", o, q)
			}
		}
		// and SVAt of the outside point equals SVAt of its projection
		s1, v1 := tw.SVAt(h, p)
		s2, v2 := tw.SVAt(h, q)
		if !near(s1, s2, 1e-9) || !near(v1, v2, 1e-9) {
			t.Fatal("outside point must act as its projection")
		}
	}
}

func TestWheelMatchesColorCandidate(t *testing.T) {
	// The triangle's corners and edges give the colors the square gives for
	// the same (h,s,v), through the existing RGBA math.
	h := 0.0
	c := ColorCandidate{Alpha: 255}
	a, b, k := tw.Vertices(h)
	c.H = tw.HueAt(a)
	c.SetSVAt(tw, a)
	if got := c.RGBA(); got != (nrgba(255, 0, 0, 255)) {
		t.Fatalf("hue vertex: %v", got)
	}
	c.SetSVAt(tw, b)
	if got := c.RGBA(); got != nrgba(255, 255, 255, 255) {
		t.Fatalf("white vertex: %v", got)
	}
	c.SetSVAt(tw, k)
	if got := c.RGBA(); got != nrgba(0, 0, 0, 255) {
		t.Fatalf("black vertex: %v", got)
	}
	if c.H != 0 {
		t.Fatal("the hue must survive the black corner")
	}
	// any color's picker state maps to a point and back to the same color
	r := rand.New(rand.NewSource(3))
	for i := 0; i < 3000; i++ {
		want := nrgba(uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256)), 255)
		cand := NewCandidate(want)
		p := tw.PointAt(cand.H, cand.S, cand.V)
		back := cand
		back.SetHueAt(tw, tw.RingPoint(cand.H))
		back.SetSVAt(tw, p)
		if got := back.RGBA(); got != want {
			t.Fatalf("%v -> %v (h=%v s=%v v=%v) -> %v", want, p, cand.H, cand.S, cand.V, got)
		}
	}
}
