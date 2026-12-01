package app

import (
	"encoding/binary"
	"hash/fnv"
	"image"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/ui"
)

// Small, frame-content-keyed previews: never keep full-size flattened frames
// on the GPU merely because they appeared in the timeline.
type frameThumb struct {
	doc     *vimg.Doc
	rev     uint64
	content uint64
	img     *ebiten.Image
}

// A document revision is global, but most edits affect only one frame. On a
// changed revision, hashing the visible source pixels avoids flattening and
// uploading every other visible frame. Palette and dimensions are included:
// they affect all frame previews. Hidden layers need no pixel scan.
func thumbContent(d *vimg.Doc, i int) uint64 {
	h := fnv.New64a()
	var buf [8]byte
	put := func(n uint64) {
		binary.LittleEndian.PutUint64(buf[:], n)
		_, _ = h.Write(buf[:])
	}
	put(uint64(d.W))
	put(uint64(d.H))
	for _, c := range d.Palette {
		_, _ = h.Write([]byte{c.R, c.G, c.B, c.A})
	}
	for _, l := range d.Frames[i].Layers {
		if !l.Visible || l.Opacity == 0 {
			continue
		}
		put(uint64(l.Opacity))
		_, _ = h.Write(l.Pix)
	}
	return h.Sum64()
}

func (v *vimgState) thumbnail(i int) *ebiten.Image {
	d := v.ed.Doc
	if v.thumbs == nil {
		v.thumbs = make(map[*vimg.Frame]frameThumb)
	}
	f := d.Frames[i]
	t := v.thumbs[f]
	if t.img != nil && t.doc == d && t.rev == d.Rev() {
		return t.img
	}
	content := thumbContent(d, i)
	if t.img != nil && t.doc == d && t.content == content {
		t.rev = d.Rev()
		v.thumbs[f] = t
		return t.img
	}
	const side = 64
	src := d.Flatten(i)
	pix := make([]byte, side*side*4)
	for y := 0; y < side; y++ {
		for x := 0; x < side; x++ {
			sx, sy := x*d.W/side, y*d.H/side
			o := (y*side + x) * 4
			p := src.Pix[sy*src.Stride+sx*4 : sy*src.Stride+sx*4+4]
			premultiply(pix[o:o+4], p)
		}
	}
	if t.img == nil {
		t.img = ebiten.NewImage(side, side)
	}
	t.img.WritePixels(pix)
	t.doc, t.rev, t.content = d, d.Rev(), content
	v.thumbs[f] = t
	return t.img
}

func (v *vimgState) freeThumbs() {
	for _, t := range v.thumbs {
		if t.img != nil {
			t.img.Deallocate()
		}
	}
	v.thumbs = nil
}

// drawFrameCell draws a flattened thumbnail, its frame number and the
// selection/reference/playback indicators inside a clipped cell.
func (s *App) drawFrameCell(cell, clip image.Rectangle, i int, selected, playing, inAnim bool) {
	u, v := s.ui, &s.vimg
	im := v.thumbnail(i)
	ref := v.reference == v.ed.Doc.Frames[i]
	u.Emit(func(dst *ebiten.Image) {
		sub := ui.Sub(dst, clip)
		ui.FillRect(sub, cell, u.Theme.Bg)
		preview := cell.Inset(3)
		preview.Max.Y -= 16
		if preview.Dy() > 0 {
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
			op.GeoM.Scale(float64(preview.Dx())/64, float64(preview.Dy())/64)
			op.GeoM.Translate(float64(preview.Min.X), float64(preview.Min.Y))
			ui.Geo(op)
			sub.DrawImage(im, op)
		}
		name := u.FitText(v.ed.Doc.Frames[i].Name, float64(cell.Dx()-6))
		u.DrawText(sub, name, float64(cell.Min.X+3), float64(cell.Min.Y+2), u.Theme.Text)
		bc := u.Theme.Border
		if selected {
			bc = u.Theme.Accent
		} else if ref {
			bc = markAnim
		}
		ui.StrokeRect(sub, cell, bc)
		if selected {
			ui.StrokeRect(sub, cell.Inset(1), bc)
		}
		label := "#" + strconv.Itoa(i)
		if ref {
			label += " Ref"
		}
		u.DrawText(sub, u.FitText(label, float64(cell.Dx()-6)), float64(cell.Min.X+3), float64(cell.Max.Y-16), u.Theme.Text)
		if playing || inAnim {
			mark := markAnim
			if playing {
				mark = markPlay
			}
			ui.FillRect(sub, image.Rect(cell.Min.X+2, cell.Max.Y-3, cell.Max.X-2, cell.Max.Y-1), mark)
		}
	})
}
