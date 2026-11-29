package editor

import "math"

// Wheel is the geometry of the touch color picker: a hue ring and, inside it,
// a saturation/value triangle. It is pure arithmetic (no drawing), in any
// coordinate system with y pointing down.
//
// The ring spans radius R-Thick .. R around (CX, CY). The hue is the angle
// of a point on the ring, 0 at the right (east) increasing clockwise on the
// screen. The triangle is inscribed in the inner circle and turns with the hue:
// its first vertex is the pure hue (S=1, V=1) and lies at the hue's angle on
// the ring; the second is white (S=0, V=1) and the third black (V=0), each 120
// degrees further clockwise.
type Wheel struct {
	CX, CY, R, Thick float64
}

// Point is a position in the picker's coordinate system.
type Point struct{ X, Y float64 }

// Inner is the radius of the circle the triangle is inscribed in.
func (w Wheel) Inner() float64 { return w.R - w.Thick }

// Vertices returns the pure-hue, white and black corners for hue h (0..1).
func (w Wheel) Vertices(h float64) (hue, white, black Point) {
	a := hueAngle(h)
	r := w.Inner()
	at := func(ang float64) Point { return Point{w.CX + r*math.Cos(ang), w.CY + r*math.Sin(ang)} }
	return at(a), at(a + 2*math.Pi/3), at(a + 4*math.Pi/3)
}

func hueAngle(h float64) float64 { return (h - math.Floor(h)) * 2 * math.Pi }

// HueAt is the hue (0..1) at the angle of the point as seen from the center.
func (w Wheel) HueAt(p Point) float64 {
	a := math.Atan2(p.Y-w.CY, p.X-w.CX)
	h := a / (2 * math.Pi)
	if h < 0 {
		h++
	}
	if h >= 1 {
		h = 0
	}
	return h
}

// OnRing reports whether the point is on the ring (between the two circles).
func (w Wheel) OnRing(p Point) bool {
	d := math.Hypot(p.X-w.CX, p.Y-w.CY)
	return d >= w.Inner() && d <= w.R
}

// RingPoint is the center of the ring at hue h (where the hue marker sits).
func (w Wheel) RingPoint(h float64) Point {
	a, r := hueAngle(h), w.R-w.Thick/2
	return Point{w.CX + r*math.Cos(a), w.CY + r*math.Sin(a)}
}

// bary returns the barycentric weights of p in the triangle a, b, c.
func bary(p, a, b, c Point) (wa, wb, wc float64) {
	d := (b.Y-c.Y)*(a.X-c.X) + (c.X-b.X)*(a.Y-c.Y)
	wa = ((b.Y-c.Y)*(p.X-c.X) + (c.X-b.X)*(p.Y-c.Y)) / d
	wb = ((c.Y-a.Y)*(p.X-c.X) + (a.X-c.X)*(p.Y-c.Y)) / d
	return wa, wb, 1 - wa - wb
}

// InTriangle reports whether p lies inside (or on the edge of) the triangle
// for hue h.
func (w Wheel) InTriangle(h float64, p Point) bool {
	a, b, c := w.Vertices(h)
	wa, wb, wc := bary(p, a, b, c)
	const eps = 1e-9
	return wa >= -eps && wb >= -eps && wc >= -eps
}

func closestOnSegment(p, a, b Point) Point {
	dx, dy := b.X-a.X, b.Y-a.Y
	t := ((p.X-a.X)*dx + (p.Y-a.Y)*dy) / (dx*dx + dy*dy)
	t = math.Min(math.Max(t, 0), 1)
	return Point{a.X + t*dx, a.Y + t*dy}
}

// ClampToTriangle returns p if it is inside the triangle for hue h, else the
// nearest point of the triangle.
func (w Wheel) ClampToTriangle(h float64, p Point) Point {
	if w.InTriangle(h, p) {
		return p
	}
	a, b, c := w.Vertices(h)
	best, bd := a, math.Inf(1)
	for _, e := range [3][2]Point{{a, b}, {b, c}, {c, a}} {
		q := closestOnSegment(p, e[0], e[1])
		if d := math.Hypot(q.X-p.X, q.Y-p.Y); d < bd {
			best, bd = q, d
		}
	}
	return best
}

// SVAt maps a point to saturation and value for hue h. A point outside the
// triangle is projected onto the nearest point of it first. On the black corner
// the saturation is undefined and comes out as 0.
func (w Wheel) SVAt(h float64, p Point) (s, v float64) {
	p = w.ClampToTriangle(h, p)
	a, b, c := w.Vertices(h)
	wa, wb, wc := bary(p, a, b, c)
	wa, wb, wc = math.Max(wa, 0), math.Max(wb, 0), math.Max(wc, 0)
	v = wa + wb
	if v < 1e-9 {
		return 0, 0
	}
	s = wa / v
	return math.Min(s, 1), math.Min(v, 1)
}

// PointAt is the inverse of SVAt: the position of (s, v) for hue h.
func (w Wheel) PointAt(h, s, v float64) Point {
	a, b, c := w.Vertices(h)
	wa, wb, wc := s*v, (1-s)*v, 1-v
	return Point{wa*a.X + wb*b.X + wc*c.X, wa*a.Y + wb*b.Y + wc*c.Y}
}

// SetHueAt sets the candidate's hue from a point on (or near) the ring.
func (c *ColorCandidate) SetHueAt(w Wheel, p Point) { c.H = w.HueAt(p) }

// SetSVAt sets saturation and value from a point of the triangle (clamped to
// it), keeping the hue. On the black corner the saturation is kept.
func (c *ColorCandidate) SetSVAt(w Wheel, p Point) {
	s, v := w.SVAt(c.H, p)
	if v == 0 {
		s = c.S
	}
	c.S, c.V = s, v
}
