package editor

import (
	"github.com/mefoxdev/vide-formats/vimg"
)

// Clip is a copied piece of a layer: the palette indices of the bounding box
// of the selection and which of its pixels were selected. Indices refer to the
// palette of the document it came from, so it only makes sense in that one.
type Clip struct {
	W, H int
	Pix  []byte // W*H palette indices
	Mask []bool // W*H, the selected pixels
}

// Copy takes the selected pixels of the selection's layer. It returns nil if
// nothing is selected; the selection must match the document.
func Copy(d *vimg.Doc, sel *Selection) (*Clip, error) {
	if sel == nil || d.Layer(sel.Frame, sel.Layer) == nil || sel.W != d.W || sel.H != d.H {
		return nil, vimg.ErrRange
	}
	x0, y0, x1, y1, ok := sel.Bounds()
	if !ok {
		return nil, nil
	}
	src := d.Layer(sel.Frame, sel.Layer).Pix
	c := &Clip{W: x1 - x0 + 1, H: y1 - y0 + 1}
	c.Pix, c.Mask = make([]byte, c.W*c.H), make([]bool, c.W*c.H)
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			if i := (y0+y)*d.W + x0 + x; sel.Mask[i] {
				c.Pix[y*c.W+x], c.Mask[y*c.W+x] = src[i], true
			}
		}
	}
	return c, nil
}

// Cut copies the selected pixels and replaces them with the transparent index,
// as one undo step. The palette needs a fully transparent color (ErrNoClear
// otherwise, with no change and no clip).
func (e *Editor) Cut(sel *Selection) (*Clip, error) {
	e.CancelStroke()
	d := e.Doc
	c, err := Copy(d, sel)
	if err != nil || c == nil {
		return nil, err
	}
	clear := d.TransparentIndex()
	if clear < 0 {
		return nil, vimg.ErrNoClear
	}
	pix := append([]byte(nil), d.Layer(sel.Frame, sel.Layer).Pix...)
	for i, m := range sel.Mask {
		if m {
			pix[i] = byte(clear)
		}
	}
	if err := e.applyPixels(sel.Frame, sel.Layer, pix); err != nil {
		return nil, err
	}
	return c, nil
}

// Paste puts the clip on a layer with its top-left corner at (x,y), clipped by
// the canvas; only the clip's selected pixels are written (transparent ones
// overwrite too, as when a selection is moved). It returns the selection of
// the pasted pixels, which the move tool can drag, and is one undo step. A
// clip with an index outside the palette, or one that lands completely
// outside the canvas, is refused.
func (e *Editor) Paste(frame, layer int, c *Clip, x, y int) (*Selection, error) {
	e.CancelStroke()
	d := e.Doc
	l := d.Layer(frame, layer)
	if l == nil || c == nil || len(c.Pix) != c.W*c.H || len(c.Mask) != len(c.Pix) || !inRange(x, y) {
		return nil, vimg.ErrRange
	}
	pix := append([]byte(nil), l.Pix...)
	sel := &Selection{Frame: frame, Layer: layer, W: d.W, H: d.H, Mask: make([]bool, d.PixelCount())}
	n := 0
	for cy := 0; cy < c.H; cy++ {
		for cx := 0; cx < c.W; cx++ {
			ci := cy*c.W + cx
			dx, dy := x+cx, y+cy
			if !c.Mask[ci] || dx < 0 || dy < 0 || dx >= d.W || dy >= d.H {
				continue
			}
			if int(c.Pix[ci]) >= len(d.Palette) {
				return nil, vimg.ErrRange
			}
			pix[dy*d.W+dx] = c.Pix[ci]
			sel.Mask[dy*d.W+dx] = true
			n++
		}
	}
	if n == 0 {
		return nil, vimg.ErrRange
	}
	if err := e.applyPixels(frame, layer, pix); err != nil {
		return nil, err
	}
	return sel, nil
}

// Duplicate copies the selected pixels next to the selection: to the right of
// its bounding box if the copy fits there, else below it, else one pixel down
// and to the right (clipped). The original stays; the copy is selected. It
// returns the old selection if nothing is selected.
func (e *Editor) Duplicate(sel *Selection) (*Selection, error) {
	d := e.Doc
	c, err := Copy(d, sel)
	if err != nil || c == nil {
		return sel, err
	}
	x0, y0, x1, y1, _ := sel.Bounds()
	nx, ny := x0+1, y0+1
	switch {
	case x1+c.W < d.W:
		nx, ny = x1+1, y0
	case y1+c.H < d.H:
		nx, ny = x0, y1+1
	}
	out, err := e.Paste(sel.Frame, sel.Layer, c, nx, ny)
	if err != nil {
		return sel, err
	}
	return out, nil
}
