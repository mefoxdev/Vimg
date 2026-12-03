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
