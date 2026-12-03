package editor

import "math"

// Pixel-exact shape generators (ported from the earlier editor). Each calls
// plot for every pixel of the shape; a pixel may be reported more than once.
// Both corners are included; the order of the corners does not matter for
// rectangles and ellipses. Coordinates may lie outside the canvas, the caller
// clips, but they must stay within +-MaxCoord.

// MaxCoord bounds shape coordinates so a hostile caller cannot make a shape
// loop for billions of steps.
const MaxCoord = 1 << 16

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Line draws a Bresenham line from (x0,y0) to (x1,y1), both ends included.
func Line(x0, y0, x1, y1 int, plot func(x, y int)) {
	dx, dy := abs(x1-x0), -abs(y1-y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for {
		plot(x0, y0)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

func order(x0, y0, x1, y1 int) (int, int, int, int) {
	return min(x0, x1), min(y0, y1), max(x0, x1), max(y0, y1)
}

// Rect draws the 1-pixel outline of the rectangle with opposite corners
// (x0,y0), (x1,y1).
func Rect(x0, y0, x1, y1 int, plot func(x, y int)) {
	ax, ay, bx, by := order(x0, y0, x1, y1)
	for x := ax; x <= bx; x++ {
		plot(x, ay)
		plot(x, by)
	}
	for y := ay; y <= by; y++ {
		plot(ax, y)
		plot(bx, y)
	}
}

// triangleSides visits matching pixels of the two sloping edges. For an even
// width the apex occupies the two central pixels, keeping both sides mirrored.
func triangleSides(ax, ay, bx, by int, plot func(left, right, y int)) {
	Line(ax+(bx-ax)/2, ay, ax, by, func(x, y int) {
		plot(x, ax+bx-x, y)
	})
}

// Triangle draws an isosceles triangle inside the box: the apex is centered
// on the top edge and the base spans the bottom edge.
func Triangle(x0, y0, x1, y1 int, plot func(x, y int)) {
	ax, ay, bx, by := order(x0, y0, x1, y1)
	triangleSides(ax, ay, bx, by, func(left, right, y int) {
		plot(left, y)
		if right != left {
			plot(right, y)
		}
	})
	Line(ax, by, bx, by, plot)
}

// FillTriangleClip fills the triangle, limiting work to the visible area.
func FillTriangleClip(x0, y0, x1, y1, cx0, cy0, cx1, cy1 int, plot func(x, y int)) {
	ax, ay, bx, by := order(x0, y0, x1, y1)
	if ay == by {
		for x := max(ax, cx0); x <= min(bx, cx1); x++ {
			if ay >= cy0 && ay <= cy1 {
				plot(x, ay)
			}
		}
		return
	}
	left, right := make([]int, by-ay+1), make([]int, by-ay+1)
	for i := range left {
		left[i], right[i] = bx, ax
	}
	triangleSides(ax, ay, bx, by, func(xl, xr, y int) {
		left[y-ay] = min(left[y-ay], xl)
		right[y-ay] = max(right[y-ay], xr)
	})
	for y := max(ay, cy0); y <= min(by, cy1); y++ {
		for x := max(left[y-ay], cx0); x <= min(right[y-ay], cx1); x++ {
			plot(x, y)
		}
	}
}

// FillRect draws every pixel of the rectangle.
func FillRect(x0, y0, x1, y1 int, plot func(x, y int)) {
	ax, ay, bx, by := order(x0, y0, x1, y1)
	for y := ay; y <= by; y++ {
		for x := ax; x <= bx; x++ {
			plot(x, y)
		}
	}
}

// Ellipse draws the outline of the ellipse inscribed in the box between the
// two corners, from symmetric row and column extrema, so thin outlines stay
// connected. A box one pixel wide or high degenerates to the line between the
// two points.
func Ellipse(x0, y0, x1, y1 int, plot func(x, y int)) {
	ax, ay, bx, by := order(x0, y0, x1, y1)
	if ax == bx || ay == by {
		Line(x0, y0, x1, y1, plot)
		return
	}
	cx, cy := float64(ax+bx)/2, float64(ay+by)/2
	rx, ry := float64(bx-ax)/2, float64(by-ay)/2
	for x := ax; x <= bx; x++ {
		d := ry * math.Sqrt(math.Max(1-math.Pow((float64(x)-cx)/rx, 2), 0))
		plot(x, int(math.Round(cy-d)))
		plot(x, int(math.Round(cy+d)))
	}
	for y := ay; y <= by; y++ {
		d := rx * math.Sqrt(math.Max(1-math.Pow((float64(y)-cy)/ry, 2), 0))
		plot(int(math.Round(cx-d)), y)
		plot(int(math.Round(cx+d)), y)
	}
}

// FillEllipse draws every pixel of the box whose center lies inside the
// ellipse inscribed in it (the shape of the ellipse selection).
func FillEllipse(x0, y0, x1, y1 int, plot func(x, y int)) {
	FillEllipseClip(x0, y0, x1, y1, -MaxCoord*2, -MaxCoord*2, MaxCoord*2, MaxCoord*2, plot)
}

// FillEllipseClip is FillEllipse reporting only the pixels inside the clip
// rectangle (cx0,cy0)-(cx1,cy1), both included. The shape is that of the whole
// box; only the loop is cut, so a huge ellipse costs its visible part.
func FillEllipseClip(x0, y0, x1, y1, cx0, cy0, cx1, cy1 int, plot func(x, y int)) {
	ax, ay, bx, by := order(x0, y0, x1, y1)
	rx, ry := float64(bx-ax+1)/2, float64(by-ay+1)/2
	cx, cy := float64(ax+bx)/2, float64(ay+by)/2
	for y := max(ay, cy0); y <= min(by, cy1); y++ {
		for x := max(ax, cx0); x <= min(bx, cx1); x++ {
			if math.Pow((float64(x)-cx)/rx, 2)+math.Pow((float64(y)-cy)/ry, 2) <= 1 {
				plot(x, y)
			}
		}
	}
}
