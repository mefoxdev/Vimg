package app

import (
	"image"
	"math"
	"testing"
)

func TestViewRotationWheelAndReset(t *testing.T) {
	p := newPad(t, 20, 20)
	v := p.v()
	pos := image.Pt(200, 200)
	p.frame(pos, nil, nil, pin{ctrl: true, shift: true, sy: vimgScrollPx})
	if v.rotation != 5 || v.zoom != 8 {
		t.Fatalf("Ctrl+Shift+wheel: angle %d, zoom %v", v.rotation, v.zoom)
	}
	p.frame(pos, nil, nil, pin{ctrl: true, shift: true, sx: -vimgScrollPx})
	if v.rotation != 0 {
		t.Fatalf("horizontal Shift+wheel did not undo rotation: %d", v.rotation)
	}
	v.rotateView(-5)
	if v.rotation != 355 {
		t.Fatalf("negative angle was not normalized: %d", v.rotation)
	}
	actions := p.s.extraActions(extraTransform)
	for _, action := range actions {
		if action.name == "view rotation reset" {
			action.fn()
			if v.rotation != 0 {
				t.Fatalf("reset left rotation at %d", v.rotation)
			}
			return
		}
	}
	t.Fatal("Transform has no view rotation reset")
}

func TestRotatedViewPaintsUnderPointer(t *testing.T) {
	for _, angle := range []int{5, 45, 90, 185, 355} {
		p := newPad(t, 20, 20)
		v := p.v()
		v.color = pxRed
		v.rotateView(angle)
		p.frame(image.Pt(200, 200), nil, nil) // clear blocked gesture
		target := image.Pt(12, 8)
		src := p.at(target.X, target.Y)
		center := image.Pt(200, 200)
		a := float64(angle) * math.Pi / 180
		sin, cos := math.Sincos(a)
		dx, dy := float64(src.X)+0.5-float64(center.X), float64(src.Y)+0.5-float64(center.Y)
		pos := image.Pt(int(math.Floor(float64(center.X)+dx*cos-dy*sin)), int(math.Floor(float64(center.Y)+dx*sin+dy*cos)))
		p.frame(pos, []int{0}, nil)
		p.frame(pos, nil, []int{0})
		p.frame(pos, nil, nil)
		x, y := v.ed.Doc.W, v.ed.Doc.H
		if v.ed.Doc.At(v.frame, v.layer, target.X, target.Y) != pxRed {
			t.Fatalf("%d°: target %v was not painted (image %dx%d)", angle, target, x, y)
		}
	}
}
