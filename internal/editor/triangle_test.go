package editor

import "testing"

func TestTriangleFillAndOutline(t *testing.T) {
	outline := map[[2]int]bool{}
	filled := map[[2]int]bool{}
	Triangle(1, 1, 7, 7, func(x, y int) { outline[[2]int{x, y}] = true })
	FillTriangleClip(1, 1, 7, 7, 0, 0, 8, 8, func(x, y int) { filled[[2]int{x, y}] = true })
	for p := range outline {
		if !filled[p] {
			t.Fatalf("outline pixel %v missing from fill", p)
		}
	}
	if !filled[[2]int{4, 4}] || filled[[2]int{1, 1}] || !filled[[2]int{1, 7}] {
		t.Fatal("triangle interior or corners incorrect")
	}
	clipped := 0
	FillTriangleClip(-100, -100, 100, 100, 0, 0, 3, 3, func(x, y int) {
		if x < 0 || y < 0 || x > 3 || y > 3 {
			t.Fatal("outside clip")
		}
		clipped++
	})
	if clipped == 0 {
		t.Fatal("empty clipped triangle")
	}
}

func TestSquareTrianglesAreSymmetric(t *testing.T) {
	for side := 1; side <= 20; side++ {
		ax, ay, bx, by := 3, 5, side+2, side+4
		for _, reversed := range []bool{false, true} {
			x0, y0, x1, y1 := ax, ay, bx, by
			if reversed {
				x0, y0, x1, y1 = bx, by, ax, ay
			}
			outline := map[[2]int]bool{}
			filled := map[[2]int]bool{}
			Triangle(x0, y0, x1, y1, func(x, y int) { outline[[2]int{x, y}] = true })
			FillTriangleClip(x0, y0, x1, y1, ax, ay, bx, by, func(x, y int) {
				filled[[2]int{x, y}] = true
			})
			for _, pixels := range []map[[2]int]bool{outline, filled} {
				for p := range pixels {
					if !pixels[[2]int{ax + bx - p[0], p[1]}] {
						t.Fatalf("side %d reversed=%v: %v has no mirrored pixel", side, reversed, p)
					}
				}
			}
			for p := range outline {
				if !filled[p] {
					t.Fatalf("side %d: outline %v is missing from fill", side, p)
				}
			}
			apex := [2]int{ax + (side-1)/2, ay}
			if !outline[apex] || !outline[[2]int{ax + bx - apex[0], ay}] {
				t.Fatalf("side %d: apex is not centered", side)
			}
			for x := ax; x <= bx; x++ {
				if !outline[[2]int{x, by}] {
					t.Fatalf("side %d: missing base pixel %d", side, x)
				}
			}
		}
	}
}
