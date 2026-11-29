package app

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The touch color mixer: a hue ring with the saturation/value triangle inside
// (the geometry is editor.Wheel), a live preview, the hex field, alpha and the
// buttons that put the color in the palette. It lives in the touch panel, which
// grows while it is open; the canvas above / beside it stays visible but gets
// no input, so a finger on the ring can never draw.

// mixerGeom places the wheel and the controls inside the page c.
func mixerGeom(c image.Rectangle) (wheel editor.Wheel, sq image.Rectangle, controls image.Rectangle, wide bool) {
	rows := 3*(layout.MixerRowH+tgap) + tgap
	wide = c.Dx() > c.Dy()*12/10
	var d int
	if wide {
		d = min(c.Dy(), c.Dx()*55/100)
		sq = image.Rect(c.Min.X, c.Min.Y+(c.Dy()-d)/2, c.Min.X+d, c.Min.Y+(c.Dy()-d)/2+d)
		controls = image.Rect(sq.Max.X+10, c.Min.Y, c.Max.X, c.Max.Y)
	} else {
		d = min(c.Dx(), c.Dy()-rows)
		sq = image.Rect(c.Min.X+(c.Dx()-d)/2, c.Min.Y, c.Min.X+(c.Dx()-d)/2+d, c.Min.Y+d)
		controls = image.Rect(c.Min.X, sq.Max.Y+tgap, c.Max.X, c.Max.Y)
	}
	thick := min(max(d*19/100, 36), 56)
	wheel = editor.Wheel{CX: float64(sq.Min.X) + float64(d)/2, CY: float64(sq.Min.Y) + float64(d)/2, R: float64(d) / 2, Thick: float64(thick)}
	return
}

func (s *App) touchMixer(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	w, sq, ctl, _ := mixerGeom(c)
	s.reg("color wheel", sq)
	s.dragAreas = append(s.dragAreas, sq)

	// dragging: the ring sets the hue, the inside sets saturation and value
	p := editor.Point{X: float64(u.MX), Y: float64(u.MY)}
	if u.Pressed && v.pickerDrag == 0 && u.Hover(sq) {
		dist := math.Hypot(p.X-w.CX, p.Y-w.CY)
		switch {
		case dist >= w.Inner()-6 && dist <= w.R+10:
			v.pickerDrag = 2
		case dist < w.Inner()-6:
			v.pickerDrag = 1
		}
	}
	if v.pickerDrag == 1 || v.pickerDrag == 2 {
		if u.Down {
			if v.pickerDrag == 2 {
				v.picker.SetHueAt(w, p)
			} else {
				v.picker.SetSVAt(w, p)
			}
			v.syncHex()
		} else {
			v.pickerDrag = 0
		}
	}
	h, sat, val := v.picker.H, v.picker.S, v.picker.V
	k := float64(max(s.k, 1))
	white := v.tex.whitePixel()
	u.Emit(func(dst *ebiten.Image) { drawWheel(dst, white, w, h, sat, val, k, u.Theme.Border) })

	// controls
	f := formRows{c: ctl, y: ctl.Min.Y, h: layout.MixerRowH}
	r := f.next()
	sw := image.Rect(r.Min.X, r.Min.Y, r.Min.X+layout.MixerRowH, r.Max.Y)
	s.reg("preview", sw)
	pc := v.picker.RGBA()
	u.Emit(func(dst *ebiten.Image) { vimgSwatchDraw(dst, sw, pc, false) })
	u.Text(image.Rect(sw.Max.X+6, r.Min.Y, sw.Max.X+36, r.Max.Y), "Hex", u.Theme.TextDim)
	if t, ok := s.tfield("vimg.hex", image.Rect(sw.Max.X+40, r.Min.Y, min(r.Max.X, sw.Max.X+40+130), r.Max.Y), v.pickerHex, false); ok {
		v.setHex(t)
	}
	// alpha
	rr := f.next()
	tr := image.Rect(rr.Min.X+52, rr.Min.Y+8, rr.Max.X-8, rr.Max.Y-8)
	s.reg("alpha", rr)
	s.dragAreas = append(s.dragAreas, rr)
	if u.Pressed && v.pickerDrag == 0 && u.Hover(rr) {
		v.pickerDrag = 3
	}
	if v.pickerDrag == 3 {
		if u.Down {
			a := float64(u.MX-tr.Min.X) / float64(max(tr.Dx(), 1))
			v.picker.Alpha = uint8(min(max(a, 0), 1)*255 + 0.5)
			v.syncHex()
		} else {
			v.pickerDrag = 0
		}
	}
	u.Text(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+52, rr.Max.Y), fmt.Sprintf("A %d", v.picker.Alpha), u.Theme.TextDim)
	a := int(v.picker.Alpha)
	u.Emit(func(dst *ebiten.Image) {
		ui.FillRect(dst, tr, color.RGBA{0x16, 0x17, 0x1c, 0xff})
		wd := tr.Dx() * a / 255
		ui.FillRect(dst, image.Rect(tr.Min.X, tr.Min.Y, tr.Min.X+wd, tr.Max.Y), color.RGBA{pc.R, pc.G, pc.B, 0xff})
		ui.FillRect(dst, image.Rect(tr.Min.X+wd-2, rr.Min.Y+2, tr.Min.X+wd+2, rr.Max.Y-2), color.RGBA{255, 255, 255, 255})
		ui.StrokeRect(dst, tr, u.Theme.Border)
	})
	// buttons: add to the palette, apply to the selected entry, remove, back
	bs := layoutRow(f.next(), 4)
	if s.tbtn("add color", bs[0], "Add", true) {
		s.vimgFail(v.commitPicker())
		v.tpage = tpNone
	}
	if s.tbtn("apply color", bs[1], "Apply", true) {
		s.vimgFail(v.ed.SetColor(v.color, v.picker.RGBA()))
		v.cancelPicker()
		v.tpage = tpNone
	}
	if s.tbtn("remove color", bs[2], "Remove", len(v.ed.Doc.Palette) > 1) {
		s.vimgFail(v.ed.RemoveColor(v.color))
		v.clamp()
		v.cancelPicker()
	}
	if s.tbtn("back", bs[3], "Back", true) {
		v.cancelPicker()
		v.tpage = tpNone
	}
}

func layoutRow(r image.Rectangle, n int) []image.Rectangle {
	out := make([]image.Rectangle, n)
	w := (r.Dx() - (n-1)*tgap) / n
	for i := range out {
		x := r.Min.X + i*(w+tgap)
		out[i] = image.Rect(x, r.Min.Y, x+w, r.Max.Y)
	}
	return out
}

func (t *vimgTextures) whitePixel() *ebiten.Image {
	if t.white == nil {
		t.white = ebiten.NewImage(1, 1)
		t.white.Fill(color.White)
	}
	return t.white
}

func hueRGB(h float64) (r, g, b float32) {
	c := editor.ColorCandidate{H: h, S: 1, V: 1, Alpha: 255}.RGBA()
	return float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255
}

// drawWheel draws the ring, the triangle (three colored vertices: the GPU
// interpolates exactly the saturation/value mix) and the two markers. All
// coordinates are logical; k device pixels each.
func drawWheel(dst *ebiten.Image, white *ebiten.Image, w editor.Wheel, h, s, v, k float64, edge color.RGBA) {
	const seg = 240
	vs := make([]ebiten.Vertex, 0, 2*(seg+1))
	var is []uint16
	for i := 0; i <= seg; i++ {
		a := 2 * math.Pi * float64(i) / seg
		r, g, b := hueRGB(float64(i) / seg)
		for _, rad := range []float64{w.R, w.Inner()} {
			vs = append(vs, ebiten.Vertex{DstX: float32((w.CX + rad*math.Cos(a)) * k), DstY: float32((w.CY + rad*math.Sin(a)) * k),
				SrcX: 0.5, SrcY: 0.5, ColorR: r, ColorG: g, ColorB: b, ColorA: 1})
		}
	}
	for i := 0; i < seg; i++ {
		o, n := uint16(2*i), uint16(2*i+2)
		is = append(is, o, o+1, n, o+1, n+1, n)
	}
	dst.DrawTriangles(vs, is, white, &ebiten.DrawTrianglesOptions{})
	vector.StrokeCircle(dst, float32(w.CX*k), float32(w.CY*k), float32(w.R*k), float32(1.5*k), edge, true)
	vector.StrokeCircle(dst, float32(w.CX*k), float32(w.CY*k), float32(w.Inner()*k), float32(1.5*k), edge, true)

	a, wh, bk := w.Vertices(h)
	hr, hg, hb := hueRGB(h)
	tv := func(p editor.Point, r, g, b float32) ebiten.Vertex {
		return ebiten.Vertex{DstX: float32(p.X * k), DstY: float32(p.Y * k), SrcX: 0.5, SrcY: 0.5, ColorR: r, ColorG: g, ColorB: b, ColorA: 1}
	}
	dst.DrawTriangles([]ebiten.Vertex{tv(a, hr, hg, hb), tv(wh, 1, 1, 1), tv(bk, 0, 0, 0)}, []uint16{0, 1, 2}, white,
		&ebiten.DrawTrianglesOptions{AntiAlias: true})

	marker := func(p editor.Point, r float64) {
		vector.StrokeCircle(dst, float32(p.X*k), float32(p.Y*k), float32(r*k), float32(3*k), color.RGBA{0, 0, 0, 255}, true)
		vector.StrokeCircle(dst, float32(p.X*k), float32(p.Y*k), float32(r*k), float32(1.5*k), color.RGBA{255, 255, 255, 255}, true)
	}
	marker(w.RingPoint(h), math.Max(w.Thick/2-4, 8))
	marker(w.PointAt(h, s, v), 12)
}
