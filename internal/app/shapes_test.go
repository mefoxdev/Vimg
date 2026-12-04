package app

import "testing"

func TestShapeBoundsModifiers(t *testing.T) {
	tests := []struct {
		tool        vimgTool
		ctrl, shift bool
		want        [4]int
	}{
		{toolRect, false, false, [4]int{10, 10, 13, 15}},
		{toolRect, false, true, [4]int{10, 10, 15, 15}},
		{toolEllipse, true, false, [4]int{7, 5, 13, 15}},
		{toolTriangle, false, false, [4]int{10, 10, 13, 15}},
		{toolTriangle, false, true, [4]int{10, 10, 16, 15}},
		{toolTriangle, true, true, [4]int{4, 5, 16, 15}},
		{toolLine, false, true, [4]int{10, 10, 15, 15}},
		{toolLine, true, true, [4]int{5, 5, 15, 15}},
	}
	for _, tt := range tests {
		got := [4]int{}
		got[0], got[1], got[2], got[3] = shapeBounds([2]int{10, 10}, [2]int{13, 15}, tt.tool, tt.ctrl, tt.shift)
		if got != tt.want {
			t.Errorf("%v ctrl=%v shift=%v: got %v, want %v", tt.tool, tt.ctrl, tt.shift, got, tt.want)
		}
	}
}

func TestEquilateralTriangleBoundsDirections(t *testing.T) {
	for _, tt := range []struct {
		end    [2]int
		width  int
		height int
	}{
		{[2]int{20, 10}, 10, 9},
		{[2]int{0, 10}, 10, 9},
		{[2]int{10, 20}, 12, 10},
		{[2]int{10, 0}, 12, 10},
		{[2]int{0, 0}, 12, 10},
	} {
		end := tt.end
		x0, y0, x1, y1 := shapeBounds([2]int{10, 10}, end, toolTriangle, false, true)
		w, h := absInt(x1-x0), absInt(y1-y0)
		if w != tt.width || h != tt.height {
			t.Errorf("end=%v: got width=%d height=%d", end, w, h)
		}
		if (x1-x0)*(end[0]-10) < 0 || (y1-y0)*(end[1]-10) < 0 {
			t.Errorf("end=%v: wrong direction (%d,%d)", end, x1-x0, y1-y0)
		}
	}
}
