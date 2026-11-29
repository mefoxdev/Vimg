package ui

import (
	"image"
	"testing"
)

func TestSetPointerReplacesTheMouse(t *testing.T) {
	c := &Context{MX: 5, MY: 5}
	c.Down, c.RightDown = true, true
	c.SetPointer(Pointer{X: 40, Y: 30, Down: true, Pressed: true})
	if c.MX != 40 || c.MY != 30 || c.DX != 35 || c.DY != 25 || !c.Down || !c.Pressed || c.RightDown {
		t.Fatalf("%+v", c)
	}
	if !c.Hover(image.Rect(30, 20, 50, 40)) || c.Hover(image.Rect(0, 0, 10, 10)) {
		t.Fatal("hover must follow the touch")
	}
	// a drag scrolls by the dominant axis, in wheel steps of 40 pixels
	c.SetPointer(Pointer{X: 40, Y: 30, ScrollY: 80})
	if c.Wheel != 2 {
		t.Fatalf("wheel %v", c.Wheel)
	}
	c.SetPointer(Pointer{X: 40, Y: 30, ScrollX: -40, ScrollY: 10})
	if c.Wheel != -1 || c.WheelX != 0 {
		t.Fatalf("wheel %v %v", c.Wheel, c.WheelX)
	}
}

func TestMuteHidesAndRestoresInput(t *testing.T) {
	c := &Context{MX: 7, MY: 9, Pressed: true, Down: true, Wheel: 3, RightPressed: true}
	restore := c.Mute()
	if c.Pressed || c.Down || c.Wheel != 0 || c.RightPressed || c.Hover(image.Rect(-100, -100, 100, 100)) {
		t.Fatal("input leaked through the mute")
	}
	restore()
	if !c.Pressed || !c.Down || c.Wheel != 3 || !c.RightPressed || c.MX != 7 || c.MY != 9 {
		t.Fatalf("not restored: %+v", c)
	}
}

func TestClear(t *testing.T) {
	c := &Context{Pressed: true, Down: true, Wheel: 1}
	c.Emit(nil)
	c.Clear()
	if c.Pressed || c.Down || c.Wheel != 0 || len(c.cmds) != 0 {
		t.Fatal("Clear")
	}
}
