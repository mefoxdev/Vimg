package editor

import (
	"fmt"

	"github.com/mefoxdev/vide-formats/vimg"
)

// resize gives the document the size nw×nh as one undo step: conv makes the
// new pixels of every layer of every frame from the old ones (len nw*nh). The
// old pixels are kept for undo (a snapshot, like Crop). The caller has checked
// the size.
func (e *Editor) resize(nw, nh int, conv func(l *vimg.Layer) []byte) {
	d := e.Doc
	type change struct {
		l        *vimg.Layer
		old, new []byte
	}
	var changes []change
	cost := 128
	for _, f := range d.Frames {
		for _, l := range f.Layers {
			n := conv(l)
			changes = append(changes, change{l, l.Pix, n})
			cost += len(l.Pix) + len(n)
		}
	}
	ow, oh := d.W, d.H
	e.run(func(d *vimg.Doc) {
		d.W, d.H = nw, nh
		for _, c := range changes {
			c.l.Pix = c.new
		}
	}, func(d *vimg.Doc) {
		d.W, d.H = ow, oh
		for _, c := range changes {
			c.l.Pix = c.old
		}
	}, cost)
}

// checkSize reports whether the document may get the size w×h: the limits of
// a side, of the pixel count and of the pixel data of all layers.
func (e *Editor) checkSize(w, h int) error {
	if w < 1 || h < 1 || w > vimg.MaxSide || h > vimg.MaxSide || w*h > vimg.MaxPixels {
		return fmt.Errorf("%w: the size must be 1..%d per side and at most %d pixels in all", vimg.ErrRange, vimg.MaxSide, vimg.MaxPixels)
	}
	layers := 0
	for _, f := range e.Doc.Frames {
		layers += len(f.Layers)
	}
	if layers*w*h > vimg.MaxDataBytes {
		return fmt.Errorf("%w: pixel data would exceed %d MiB", vimg.ErrTooBig, vimg.MaxDataBytes>>20)
	}
	return nil
}

// Anchor is one of the nine places that stay fixed when the canvas is resized:
// the row (top, middle, bottom) times the column (left, center, right).
type Anchor int

const (
	AnchorTopLeft Anchor = iota
	AnchorTop
	AnchorTopRight
	AnchorLeft
	AnchorCenter
	AnchorRight
	AnchorBottomLeft
	AnchorBottom
	AnchorBottomRight
)

// offset is where the old content starts in the new canvas, per axis: 0 at the
// near edge, half the size difference in the middle, all of it at the far edge.
func (a Anchor) offset(dw, dh int) (ox, oy int) {
	return dw * (int(a) % 3) / 2, dh * (int(a) / 3) / 2
}

// ResizeCanvas gives every layer of every frame the size w×h without scaling:
// the content is placed by the anchor, cropped where the canvas shrinks and
// padded with the blank (transparent) index where it grows. It reports false,
// with no change, when the size stays the same. The selection of the caller
// is no longer valid afterwards.
func (e *Editor) ResizeCanvas(w, h int, a Anchor) (bool, error) {
	e.CancelStroke()
	d := e.Doc
	if a < AnchorTopLeft || a > AnchorBottomRight {
		return false, vimg.ErrRange
	}
	if err := e.checkSize(w, h); err != nil {
		return false, err
	}
	if w == d.W && h == d.H {
		return false, nil
	}
	ow, oh := d.W, d.H
	ox, oy := a.offset(w-ow, h-oh)
	blank := byte(d.BlankIndex())
	e.resize(w, h, func(l *vimg.Layer) []byte {
		out := make([]byte, w*h)
		if blank != 0 {
			for i := range out {
				out[i] = blank
			}
		}
		for y := 0; y < h; y++ {
			sy := y - oy
			if sy < 0 || sy >= oh {
				continue
			}
			for x := 0; x < w; x++ {
				if sx := x - ox; sx >= 0 && sx < ow {
					out[y*w+x] = l.Pix[sy*ow+sx]
				}
			}
		}
		return out
	})
	return true, nil
}

// ScaleImage resizes every layer of every frame to w×h with the nearest
// neighbor, so no new colors appear. It reports false, with no change, when
// the size stays the same.
func (e *Editor) ScaleImage(w, h int) (bool, error) {
	e.CancelStroke()
	d := e.Doc
	if err := e.checkSize(w, h); err != nil {
		return false, err
	}
	if w == d.W && h == d.H {
		return false, nil
	}
	ow, oh := d.W, d.H
	e.resize(w, h, func(l *vimg.Layer) []byte {
		out := make([]byte, w*h)
		for y := 0; y < h; y++ {
			sy := (2*y + 1) * oh / (2 * h) // the source pixel under the center of the new one
			for x := 0; x < w; x++ {
				out[y*w+x] = l.Pix[sy*ow+(2*x+1)*ow/(2*w)]
			}
		}
		return out
	})
	return true, nil
}
