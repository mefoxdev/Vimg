package editor

// Brush options of a stroke: size, shape, pixel-perfect freehand and mirror
// symmetry. They are view state (not in undo); a stroke takes a copy with
// SetBrush and everything it draws then goes through them. The zero Brush is
// the plain 1-pixel brush without symmetry.

// MaxBrush is the largest brush size.
const MaxBrush = 16

// Symmetry mirrors drawing across axes through the canvas center.
type Symmetry int

const (
	SymNone Symmetry = 0
	SymV    Symmetry = 1 // vertical axis: x -> W-1-x
	SymH    Symmetry = 2 // horizontal axis: y -> H-1-y
	SymBoth Symmetry = SymV | SymH
)

var symNames = [4]string{"Off", "V", "H", "Both"}

func (s Symmetry) String() string { return symNames[s&3] }

// Next cycles Off -> V -> H -> Both -> Off.
func (s Symmetry) Next() Symmetry { return (s + 1) & 3 }

// Brush is the drawing brush of a stroke.
type Brush struct {
	Size    int      `json:"size,omitempty"`    // 1..MaxBrush (0 means 1)
	Round   bool     `json:"round,omitempty"`   // a disk instead of a square
	Perfect bool     `json:"perfect,omitempty"` // pixel-perfect freehand (size 1 only)
	Sym     Symmetry `json:"sym,omitempty"`
}

// Normalized clamps the size to 1..MaxBrush and the symmetry to a valid value.
func (b Brush) Normalized() Brush {
	b.Size = min(max(b.Size, 1), MaxBrush)
	b.Sym &= SymBoth
	return b
}

type ipt struct{ x, y int }

// offsets lists the pixels of the brush around its center. The center of an
// even brush is its lower-right middle pixel.
func (b Brush) offsets() []ipt {
	n := b.Size
	o := (n - 1) / 2
	r := float64(n)/2 - 0.25
	var out []ipt
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			if b.Round {
				dx, dy := float64(i)+0.5-float64(n)/2, float64(j)+0.5-float64(n)/2
				if dx*dx+dy*dy > r*r {
					continue
				}
			}
			out = append(out, ipt{i - o, j - o})
		}
	}
	return out
}

// SetBrush sets the brush of the stroke (also resets the freehand path).
func (s *Stroke) SetBrush(b Brush) {
	s.brush = b.Normalized()
	s.offs = s.brush.offsets()
	s.fhBreak()
}

// SetWrap makes the stroke wrap around the canvas edges: a pixel written past
// an edge appears on the opposite side (seamless tiles). The selection mask
// still applies to the wrapped pixel.
func (s *Stroke) SetWrap(on bool) { s.wrap = on }

// wrapMod is x modulo n in 0..n-1 (n > 0).
func wrapMod(x, n int) int {
	x %= n
	if x < 0 {
		x += n
	}
	return x
}

// mirrors returns the pixel and its mirror images (without repeats).
func (s *Stroke) mirrors(x, y int, buf *[4]ipt) []ipt {
	buf[0] = ipt{x, y}
	n := 1
	add := func(p ipt) {
		for _, q := range buf[:n] {
			if q == p {
				return
			}
		}
		buf[n] = p
		n++
	}
	mx, my := s.w-1-x, s.h-1-y
	if s.brush.Sym&SymV != 0 {
		add(ipt{mx, y})
	}
	if s.brush.Sym&SymH != 0 {
		add(ipt{x, my})
	}
	if s.brush.Sym == SymBoth {
		add(ipt{mx, my})
	}
	return buf[:n]
}

// put writes one pixel and its mirror images. With a dither color set, pixels
// of odd (x+y) get it instead.
func (s *Stroke) put(x, y, c int) {
	var buf [4]ipt
	for _, p := range s.mirrors(x, y, &buf) {
		col := c
		if s.alt >= 0 && (p.x+p.y)&1 == 1 {
			col = s.alt
		}
		s.Set(p.x, p.y, col)
	}
}

// stamp draws the brush centered on (x,y), mirrored.
func (s *Stroke) stamp(x, y, c int) {
	if len(s.offs) == 1 {
		s.put(x, y, c)
		return
	}
	var buf [4]ipt
	near := s.wrap // a wrapping stroke reaches the canvas from anywhere
	for _, p := range s.mirrors(x, y, &buf) {
		if p.x > -MaxBrush && p.y > -MaxBrush && p.x < s.w+MaxBrush && p.y < s.h+MaxBrush {
			near = true
		}
	}
	if !near {
		return
	}
	for _, o := range s.offs {
		s.put(x+o.x, y+o.y, c)
	}
}

// revert puts a pixel back to its value before the stroke.
func (s *Stroke) revert(x, y int) {
	if s.wrap {
		x, y = wrapMod(x, s.w), wrapMod(y, s.h)
	}
	if x < 0 || y < 0 || x >= s.w || y >= s.h {
		return
	}
	i := y*s.w + x
	if k, ok := s.pos[int32(i)]; ok && s.pix[i] != s.old[k] {
		s.pix[i] = s.old[k]
		s.e.Doc.Touch()
	}
}

// freehand state of a stroke (pixel-perfect needs the kept path)
type freehand struct {
	has  bool
	path []ipt       // kept points, newest last (pixel-perfect only)
	cnt  map[ipt]int // how many kept points painted a pixel (pixel-perfect only)
}

func (s *Stroke) fhBreak() { s.fh = freehand{} }

// FreehandBreak ends the connected line: the next Freehand point starts a new
// one (the pointer left the canvas).
func (s *Stroke) FreehandBreak() { s.fhBreak() }

func (s *Stroke) perfect() bool { return s.brush.Perfect && s.brush.Size == 1 }

// Freehand continues the freehand line to (x,y) with palette index c: the
// first point is a dab, later ones are connected to the previous by a line.
// With the pixel-perfect option (size 1) the corner pixel of every L-shaped
// bend is removed as the stroke goes on.
func (s *Stroke) Freehand(x, y, c int) {
	if s.closed || !inRange(x, y) {
		return
	}
	if !s.fh.has {
		s.fh.has = true
		s.fh.path = append(s.fh.path[:0], ipt{x, y})
		s.fh.cnt = map[ipt]int{}
		s.fhPaint(ipt{x, y}, c)
		return
	}
	last := s.fh.path[len(s.fh.path)-1]
	if last == (ipt{x, y}) {
		return
	}
	if !s.perfect() {
		Line(last.x, last.y, x, y, func(px, py int) { s.stamp(px, py, c) })
		s.fh.path[len(s.fh.path)-1] = ipt{x, y}
		return
	}
	first := true
	Line(last.x, last.y, x, y, func(px, py int) {
		if first { // the start point is already in the path
			first = false
			return
		}
		s.fh.path = append(s.fh.path, ipt{px, py})
		s.fhPaint(ipt{px, py}, c)
		n := len(s.fh.path)
		if n >= 3 {
			a, b, r := s.fh.path[n-3], s.fh.path[n-2], s.fh.path[n-1]
			if abs(a.x-b.x)+abs(a.y-b.y) == 1 && abs(b.x-r.x)+abs(b.y-r.y) == 1 && abs(a.x-r.x) == 1 && abs(a.y-r.y) == 1 {
				s.fhUnpaint(b)
				s.fh.path = append(s.fh.path[:n-2], r)
			}
		}
	})
	if len(s.fh.path) > 4096 { // only the newest points matter for the corners
		s.fh.path = append(s.fh.path[:0], s.fh.path[len(s.fh.path)-3:]...)
	}
}

// fhPaint paints a kept point and counts the pixels it covers.
func (s *Stroke) fhPaint(p ipt, c int) {
	var buf [4]ipt
	for _, m := range s.mirrors(p.x, p.y, &buf) {
		s.fh.cnt[m]++
	}
	s.stamp(p.x, p.y, c)
}

// fhUnpaint takes a point out of the path; pixels no other kept point covers
// go back to their old value.
func (s *Stroke) fhUnpaint(p ipt) {
	var buf [4]ipt
	for _, m := range s.mirrors(p.x, p.y, &buf) {
		if s.fh.cnt[m]--; s.fh.cnt[m] <= 0 {
			delete(s.fh.cnt, m)
			s.revert(m.x, m.y)
		}
	}
}
