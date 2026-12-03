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
		{toolTriangle, true, true, [4]int{5, 5, 15, 15}},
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
