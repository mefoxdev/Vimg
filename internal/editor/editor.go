package editor

import (
	"fmt"
	"github.com/mefoxdev/vide-formats/vimg"
	"image/color"
	"slices"
)

// Editor is a document with its undo history. All edits of the UI go through
// it: either strokes (pixel tools) or the methods below, each of which is one
// undo step. Selections are not part of it (see Selection).
type Editor struct {
	Doc  *vimg.Doc
	Hist *History
	open *Stroke // the stroke being drawn, if any
}

// CancelStroke reverts and closes the open stroke, if there is one. Every
// history step (Undo, Redo and each edit) does this first: a stroke writes into
// the document outside the history, so it must not outlive a change of the
// document under it.
func (e *Editor) CancelStroke() {
	if s := e.open; s != nil {
		s.Cancel()
	}
}

// NewEditor wraps d with an empty history. d must be valid.
func NewEditor(d *vimg.Doc) *Editor { return &Editor{Doc: d, Hist: NewHistory()} }

func (e *Editor) Undo() bool { e.CancelStroke(); return e.Hist.Undo(e.Doc) }
func (e *Editor) Redo() bool { e.CancelStroke(); return e.Hist.Redo(e.Doc) }

// fnCmd is a command made of two functions.
type fnCmd struct {
	do, undo func(d *vimg.Doc)
	cost     int
}

func (c *fnCmd) Do(d *vimg.Doc)   { c.do(d) }
func (c *fnCmd) Undo(d *vimg.Doc) { c.undo(d) }
func (c *fnCmd) Cost() int        { return c.cost }

func (e *Editor) run(do, undo func(d *vimg.Doc), cost int) {
	e.CancelStroke()
	e.Hist.Do(e.Doc, &fnCmd{do, undo, cost})
}

func (e *Editor) layers(frame int) ([]*vimg.Layer, error) {
	if frame < 0 || frame >= len(e.Doc.Frames) {
		return nil, vimg.ErrRange
	}
	return e.Doc.Frames[frame].Layers, nil
}

func (e *Editor) checkLayer(frame, i int) (*vimg.Layer, error) {
	ls, err := e.layers(frame)
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= len(ls) {
		return nil, vimg.ErrRange
	}
	return ls[i], nil
}

func (e *Editor) fits(extraLayers int) error {
	if e.Doc.DataBytes()+extraLayers*e.Doc.PixelCount() > vimg.MaxDataBytes {
		return fmt.Errorf("%w: pixel data would exceed %d MiB", vimg.ErrTooBig, vimg.MaxDataBytes>>20)
	}
	return nil
}

// ---- layers (of one frame) ----

// AddLayer inserts a layer filled with the blank (transparent) index into the
// layer set of a frame at index at (0 = bottom).
func (e *Editor) AddLayer(frame, at int, name string) error {
	ls, err := e.layers(frame)
	if err != nil {
		return err
	}
	if !vimg.ValidName(name) {
		return vimg.ErrName
	}
	if at < 0 || at > len(ls) {
		return vimg.ErrRange
	}
	if len(ls) >= vimg.MaxLayers {
		return fmt.Errorf("%w: at most %d layers per frame", vimg.ErrLimit, vimg.MaxLayers)
	}
	if err := e.fits(1); err != nil {
		return err
	}
	l := newLayer(e.Doc, name)
	e.run(func(d *vimg.Doc) { f := d.Frames[frame]; f.Layers = slices.Insert(f.Layers, at, l) },
		func(d *vimg.Doc) { f := d.Frames[frame]; f.Layers = slices.Delete(f.Layers, at, at+1) }, 64+len(l.Pix))
	return nil
}

// DeleteLayer removes a layer; the last layer of a frame cannot be deleted.
func (e *Editor) DeleteLayer(frame, i int) error {
	l, err := e.checkLayer(frame, i)
	if err != nil {
		return err
	}
	if len(e.Doc.Frames[frame].Layers) == 1 {
		return fmt.Errorf("%w: a frame needs at least one layer", vimg.ErrLimit)
	}
	e.run(func(d *vimg.Doc) { f := d.Frames[frame]; f.Layers = slices.Delete(f.Layers, i, i+1) },
		func(d *vimg.Doc) { f := d.Frames[frame]; f.Layers = slices.Insert(f.Layers, i, l) }, 64+len(l.Pix))
	return nil
}

// RenameLayer changes a layer's name.
func (e *Editor) RenameLayer(frame, i int, name string) error {
	l, err := e.checkLayer(frame, i)
	if err != nil {
		return err
	}
	if !vimg.ValidName(name) {
		return vimg.ErrName
	}
	old := l.Name
	if old == name {
		return nil
	}
	e.run(func(*vimg.Doc) { l.Name = name }, func(*vimg.Doc) { l.Name = old }, 64)
	return nil
}

// SetLayerVisible shows or hides a layer.
func (e *Editor) SetLayerVisible(frame, i int, v bool) error {
	l, err := e.checkLayer(frame, i)
	if err != nil {
		return err
	}
	old := l.Visible
	if old == v {
		return nil
	}
	e.run(func(*vimg.Doc) { l.Visible = v }, func(*vimg.Doc) { l.Visible = old }, 16)
	return nil
}

// SetLayerOpacity sets a layer's opacity (0..255).
func (e *Editor) SetLayerOpacity(frame, i, op int) error {
	l, err := e.checkLayer(frame, i)
	if err != nil {
		return err
	}
	if op < 0 || op > 255 {
		return vimg.ErrRange
	}
	old := l.Opacity
	if old == op {
		return nil
	}
	e.run(func(*vimg.Doc) { l.Opacity = op }, func(*vimg.Doc) { l.Opacity = old }, 16)
	return nil
}

// MoveLayer moves the layer at index from to index to within its frame.
func (e *Editor) MoveLayer(frame, from, to int) error {
	if _, err := e.checkLayer(frame, from); err != nil {
		return err
	}
	if _, err := e.checkLayer(frame, to); err != nil {
		return err
	}
	if from == to {
		return nil
	}
	move := func(d *vimg.Doc, a, b int) {
		f := d.Frames[frame]
		l := f.Layers[a]
		f.Layers = slices.Delete(f.Layers, a, a+1)
		f.Layers = slices.Insert(f.Layers, b, l)
	}
	e.run(func(d *vimg.Doc) { move(d, from, to) }, func(d *vimg.Doc) { move(d, to, from) }, 32)
	return nil
}

// ---- frames ----

func remapInsert(as []vimg.Anim, at int) []vimg.Anim {
	out := slices.Clone(as)
	for k := range out {
		out[k].Frames = slices.Clone(out[k].Frames)
		for s, f := range out[k].Frames {
			if f >= at {
				out[k].Frames[s] = f + 1
			}
		}
	}
	return out
}

// remapDelete drops the steps that show frame at and renumbers the later
// frames; an animation left without steps is removed.
func remapDelete(as []vimg.Anim, at int) []vimg.Anim {
	out := make([]vimg.Anim, 0, len(as))
	for _, a := range as {
		var steps []int
		for _, f := range a.Frames {
			switch {
			case f == at:
			case f > at:
				steps = append(steps, f-1)
			default:
				steps = append(steps, f)
			}
		}
		if len(steps) > 0 {
			a.Frames = steps
			out = append(out, a)
		}
	}
	return out
}

func cloneLayer(l *vimg.Layer) *vimg.Layer {
	c := *l
	c.Pix = slices.Clone(l.Pix)
	return &c
}

func (e *Editor) insertFrame(at int, f *vimg.Frame) {
	before := slices.Clone(e.Doc.Anims)
	cost := 128
	for _, l := range f.Layers {
		cost += len(l.Pix)
	}
	e.run(func(d *vimg.Doc) {
		d.Frames = slices.Insert(d.Frames, at, f)
		d.Anims = remapInsert(before, at)
	}, func(d *vimg.Doc) {
		d.Frames = slices.Delete(d.Frames, at, at+1)
		d.Anims = slices.Clone(before)
	}, cost)
}

// AddFrame inserts a frame at index at with the layer structure (names,
// visibility, opacity) of the frame before it, all pixels blank. Animation
// steps keep showing the frames they showed.
func (e *Editor) AddFrame(at int) error {
	d := e.Doc
	if at < 0 || at > len(d.Frames) {
		return vimg.ErrRange
	}
	if len(d.Frames) >= vimg.MaxFrames {
		return fmt.Errorf("%w: at most %d frames", vimg.ErrLimit, vimg.MaxFrames)
	}
	ref := d.Frames[max(at-1, 0)]
	if err := e.fits(len(ref.Layers)); err != nil {
		return err
	}
	f := &vimg.Frame{Name: fmt.Sprintf("Frame %d", len(d.Frames)+1)}
	for _, l := range ref.Layers {
		nl := newLayer(d, l.Name)
		nl.Visible, nl.Opacity = l.Visible, l.Opacity
		f.Layers = append(f.Layers, nl)
	}
	e.insertFrame(at, f)
	return nil
}

// DuplicateFrame inserts an independent copy of frame i right after it.
func (e *Editor) DuplicateFrame(i int) error {
	d := e.Doc
	if i < 0 || i >= len(d.Frames) {
		return vimg.ErrRange
	}
	if len(d.Frames) >= vimg.MaxFrames {
		return fmt.Errorf("%w: at most %d frames", vimg.ErrLimit, vimg.MaxFrames)
	}
	if err := e.fits(len(d.Frames[i].Layers)); err != nil {
		return err
	}
	f := &vimg.Frame{Name: fmt.Sprintf("Frame %d", len(d.Frames)+1)}
	for _, l := range d.Frames[i].Layers {
		f.Layers = append(f.Layers, cloneLayer(l))
	}
	e.insertFrame(i+1, f)
	return nil
}

// DeleteFrame removes frame i; the last frame cannot be deleted. Animation
// steps that showed it are dropped (an animation left empty is removed).
func (e *Editor) DeleteFrame(i int) error {
	d := e.Doc
	if i < 0 || i >= len(d.Frames) {
		return vimg.ErrRange
	}
	if len(d.Frames) == 1 {
		return fmt.Errorf("%w: a document needs at least one frame", vimg.ErrLimit)
	}
	fr := d.Frames[i]
	cost := 128
	for _, l := range fr.Layers {
		cost += len(l.Pix)
	}
	before := slices.Clone(d.Anims)
	for k := range before {
		before[k].Frames = slices.Clone(before[k].Frames)
	}
	e.run(func(d *vimg.Doc) {
		d.Frames = slices.Delete(d.Frames, i, i+1)
		d.Anims = remapDelete(before, i)
	}, func(d *vimg.Doc) {
		d.Frames = slices.Insert(d.Frames, i, fr)
		d.Anims = slices.Clone(before)
	}, cost)
	return nil
}

// RenameFrame changes a frame's name.
func (e *Editor) RenameFrame(i int, name string) error {
	if i < 0 || i >= len(e.Doc.Frames) {
		return vimg.ErrRange
	}
	if !vimg.ValidName(name) {
		return vimg.ErrName
	}
	f, old := e.Doc.Frames[i], e.Doc.Frames[i].Name
	if old == name {
		return nil
	}
	e.run(func(*vimg.Doc) { f.Name = name }, func(*vimg.Doc) { f.Name = old }, 64)
	return nil
}

// ---- palette ----

// AddColor appends a color to the palette and returns its index.
func (e *Editor) AddColor(c color.NRGBA) (int, error) {
	n := len(e.Doc.Palette)
	if n >= vimg.MaxPalette {
		return 0, vimg.ErrPaletteFull
	}
	e.run(func(d *vimg.Doc) { d.Palette = append(d.Palette, c) },
		func(d *vimg.Doc) { d.Palette = d.Palette[:n] }, 16)
	return n, nil
}

// SetColor changes palette entry i: every pixel that uses the index changes
// its color with it.
func (e *Editor) SetColor(i int, c color.NRGBA) error {
	if i < 0 || i >= len(e.Doc.Palette) {
		return vimg.ErrRange
	}
	old := e.Doc.Palette[i]
	if old == c {
		return nil
	}
	e.run(func(d *vimg.Doc) { d.Palette[i] = c }, func(d *vimg.Doc) { d.Palette[i] = old }, 16)
	return nil
}

// RemoveColor deletes palette entry i. Pixels that used it become index 0, and
// the indices above i move down by one, so nothing else changes its color.
// The last color cannot be removed.
func (e *Editor) RemoveColor(i int) error {
	e.CancelStroke()
	d := e.Doc
	if i < 0 || i >= len(d.Palette) {
		return vimg.ErrRange
	}
	if len(d.Palette) == 1 {
		return fmt.Errorf("%w: the palette needs at least one color", vimg.ErrLimit)
	}
	type change struct {
		l        *vimg.Layer
		old, new []byte
	}
	var changes []change
	cost := 64
	for _, f := range d.Frames {
		for _, l := range f.Layers {
			nw, changed := make([]byte, len(l.Pix)), false
			for k, p := range l.Pix {
				q := p
				switch {
				case int(p) == i:
					q = 0
				case int(p) > i:
					q = p - 1
				}
				changed = changed || q != p
				nw[k] = q
			}
			if changed {
				changes = append(changes, change{l, slices.Clone(l.Pix), nw})
				cost += 2 * len(nw)
			}
		}
	}
	if d.Palette[i].A == 0 {
		others := 0
		for k, c := range d.Palette {
			if k != i && c.A == 0 {
				others++
			}
		}
		if others == 0 {
			return fmt.Errorf("%w: it is the only fully transparent color; the eraser, new layers and moving a selection need one", vimg.ErrLastClear)
		}
	}
	oldColor := d.Palette[i]
	e.run(func(d *vimg.Doc) {
		d.Palette = slices.Delete(d.Palette, i, i+1)
		for _, c := range changes {
			copy(c.l.Pix, c.new)
		}
	}, func(d *vimg.Doc) {
		d.Palette = slices.Insert(d.Palette, i, oldColor)
		for _, c := range changes {
			copy(c.l.Pix, c.old)
		}
	}, cost)
	return nil
}

// ---- animations ----

func (e *Editor) setAnims(next []vimg.Anim) {
	before := slices.Clone(e.Doc.Anims)
	next = slices.Clone(next)
	steps := 0
	for _, a := range before {
		steps += len(a.Frames)
	}
	for _, a := range next {
		steps += len(a.Frames)
	}
	e.run(func(d *vimg.Doc) { d.Anims = slices.Clone(next) }, func(d *vimg.Doc) { d.Anims = slices.Clone(before) }, 64*(len(before)+len(next))+8*steps)
}

func (e *Editor) checkAnim(a vimg.Anim, skip int) error {
	if !vimg.ValidName(a.Name) {
		return vimg.ErrName
	}
	if a.DurationMs < vimg.MinDuration || a.DurationMs > vimg.MaxDuration || len(a.Frames) < 1 || len(a.Frames) > vimg.MaxAnimSteps {
		return vimg.ErrRange
	}
	for _, f := range a.Frames {
		if f < 0 || f >= len(e.Doc.Frames) {
			return vimg.ErrRange
		}
	}
	for i, o := range e.Doc.Anims {
		if i != skip && o.Name == a.Name {
			return fmt.Errorf("%w: animation %q exists", vimg.ErrName, a.Name)
		}
	}
	return nil
}

// AddAnim adds a named animation (a sequence of frame indices, repeats allowed).
func (e *Editor) AddAnim(a vimg.Anim) error {
	if len(e.Doc.Anims) >= vimg.MaxAnims {
		return fmt.Errorf("%w: at most %d animations", vimg.ErrLimit, vimg.MaxAnims)
	}
	if err := e.checkAnim(a, -1); err != nil {
		return err
	}
	a.Frames = slices.Clone(a.Frames)
	e.setAnims(append(slices.Clone(e.Doc.Anims), a))
	return nil
}

// UpdateAnim replaces animation i.
func (e *Editor) UpdateAnim(i int, a vimg.Anim) error {
	if i < 0 || i >= len(e.Doc.Anims) {
		return vimg.ErrRange
	}
	if err := e.checkAnim(a, i); err != nil {
		return err
	}
	if o := e.Doc.Anims[i]; o.Name == a.Name && o.DurationMs == a.DurationMs && slices.Equal(o.Frames, a.Frames) {
		return nil
	}
	next := slices.Clone(e.Doc.Anims)
	a.Frames = slices.Clone(a.Frames)
	next[i] = a
	e.setAnims(next)
	return nil
}

// RemoveAnim deletes animation i.
func (e *Editor) RemoveAnim(i int) error {
	if i < 0 || i >= len(e.Doc.Anims) {
		return vimg.ErrRange
	}
	e.setAnims(slices.Delete(slices.Clone(e.Doc.Anims), i, i+1))
	return nil
}

// ---- layer transforms (each is one undo step, stored as a pixel diff) ----

func (e *Editor) transform(frame, layer int, fn func(w, h int, src, dst []byte) error) error {
	e.CancelStroke()
	d := e.Doc
	l := d.Layer(frame, layer)
	if l == nil {
		return vimg.ErrRange
	}
	dst := make([]byte, len(l.Pix))
	if err := fn(d.W, d.H, l.Pix, dst); err != nil {
		return err
	}
	return e.applyPixels(frame, layer, dst)
}

// applyPixels makes the layer equal to want, as one undo step with a pixel diff.
func (e *Editor) applyPixels(frame, layer int, want []byte) error {
	d := e.Doc
	l := d.Layer(frame, layer)
	s, err := e.BeginStroke(frame, layer, nil)
	if err != nil {
		return err
	}
	for i, v := range want {
		if v != l.Pix[i] {
			s.Set(i%d.W, i/d.W, int(v))
		}
	}
	s.Commit()
	return nil
}

// Clear fills the layer with the blank (transparent) index.
func (e *Editor) Clear(frame, layer int) error {
	b := byte(e.Doc.BlankIndex())
	return e.transform(frame, layer, func(w, h int, src, dst []byte) error {
		for i := range dst {
			dst[i] = b
		}
		return nil
	})
}

// FlipH mirrors the layer left to right.
func (e *Editor) FlipH(frame, layer int) error {
	return e.transform(frame, layer, func(w, h int, src, dst []byte) error {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst[y*w+x] = src[y*w+w-1-x]
			}
		}
		return nil
	})
}

// FlipV mirrors the layer top to bottom.
func (e *Editor) FlipV(frame, layer int) error {
	return e.transform(frame, layer, func(w, h int, src, dst []byte) error {
		for y := 0; y < h; y++ {
			copy(dst[y*w:(y+1)*w], src[(h-1-y)*w:(h-y)*w])
		}
		return nil
	})
}

// Rotate90 rotates the layer by 90 degrees (clockwise if cw). The canvas must
// be square: the content cannot change its shape.
func (e *Editor) Rotate90(frame, layer int, cw bool) error {
	if e.Doc.W != e.Doc.H {
		return vimg.ErrSquare
	}
	return e.transform(frame, layer, func(w, h int, src, dst []byte) error {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				nx, ny := h-1-y, x // clockwise: (x,y) -> (h-1-y, x)
				if !cw {
					nx, ny = y, w-1-x
				}
				dst[ny*w+nx] = src[y*w+x]
			}
		}
		return nil
	})
}

// Shift moves the whole layer by (dx,dy); pixels moved off the canvas are lost
// and the freed area gets the blank index.
func (e *Editor) Shift(frame, layer, dx, dy int) error {
	if !inRange(dx, dy) {
		return vimg.ErrRange
	}
	b := byte(e.Doc.BlankIndex())
	return e.transform(frame, layer, func(w, h int, src, dst []byte) error {
		for i := range dst {
			dst[i] = b
		}
		for y := 0; y < h; y++ {
			ny := y + dy
			if ny < 0 || ny >= h {
				continue
			}
			for x := 0; x < w; x++ {
				if nx := x + dx; nx >= 0 && nx < w {
					dst[ny*w+nx] = src[y*w+x]
				}
			}
		}
		return nil
	})
}

// MoveSelection moves the selected pixels of the selection's layer by (dx,dy):
// they leave the transparent index behind and land at the new place, clipped
// to the canvas (transparent pixels overwrite their destination too). It
// returns the moved selection, or nil if nothing of it is left on the canvas. The palette needs a fully transparent color.
func (e *Editor) MoveSelection(sel *Selection, dx, dy int) (*Selection, error) {
	e.CancelStroke()
	d := e.Doc
	if sel == nil || d.Layer(sel.Frame, sel.Layer) == nil || sel.W != d.W || sel.H != d.H {
		return nil, vimg.ErrRange
	}
	if !inRange(dx, dy) {
		return nil, vimg.ErrRange
	}
	if dx == 0 && dy == 0 {
		return sel, nil
	}
	clear := d.TransparentIndex()
	if clear < 0 {
		return sel, vimg.ErrNoClear
	}
	src := d.Layer(sel.Frame, sel.Layer).Pix
	pix := slices.Clone(src)
	mask := make([]bool, len(sel.Mask))
	for i, m := range sel.Mask {
		if m {
			pix[i] = byte(clear)
		}
	}
	for i, m := range sel.Mask {
		if !m {
			continue
		}
		x, y := i%d.W+dx, i/d.W+dy
		if x >= 0 && y >= 0 && x < d.W && y < d.H {
			pix[y*d.W+x] = src[i]
			mask[y*d.W+x] = true
		}
	}
	if err := e.applyPixels(sel.Frame, sel.Layer, pix); err != nil {
		return sel, err
	}
	moved := &Selection{Frame: sel.Frame, Layer: sel.Layer, W: sel.W, H: sel.H, Mask: mask}
	if moved.Count() == 0 {
		return nil, nil // moved completely off the canvas: nothing is selected any more
	}
	return moved, nil
}

// Crop cuts every layer of every frame to the rectangle that the selection
// forms (it must be a solid rectangle without gaps). It reports false, with no
// change, when the selection is the whole canvas or empty.
func (e *Editor) Crop(sel *Selection) (bool, error) {
	e.CancelStroke()
	d := e.Doc
	if sel == nil || sel.W != d.W || sel.H != d.H {
		return false, vimg.ErrRange
	}
	x0, y0, x1, y1, ok := sel.Bounds()
	if !ok {
		return false, nil
	}
	if !sel.isRect(x0, y0, x1, y1) {
		return false, vimg.ErrNotRect
	}
	nw, nh := x1-x0+1, y1-y0+1
	if nw == d.W && nh == d.H {
		return false, nil
	}
	e.resize(nw, nh, func(l *vimg.Layer) []byte {
		out := make([]byte, nw*nh)
		for y := 0; y < nh; y++ {
			copy(out[y*nw:(y+1)*nw], l.Pix[(y0+y)*d.W+x0:(y0+y)*d.W+x0+nw])
		}
		return out
	})
	return true, nil
}

func (s *Selection) isRect(x0, y0, x1, y1 int) bool {
	return s.Count() == (x1-x0+1)*(y1-y0+1)
}

// Pick is the eyedropper: the palette index of the pixel (x,y) of a layer.
func (e *Editor) Pick(frame, layer, x, y int) (int, bool) {
	if e.Doc.Layer(frame, layer) == nil || x < 0 || y < 0 || x >= e.Doc.W || y >= e.Doc.H {
		return 0, false
	}
	return e.Doc.At(frame, layer, x, y), true
}

// newLayer makes a visible, fully opaque layer filled with the document's
// blank index. (vimg.New builds its first layer the same way.)
func newLayer(d *vimg.Doc, name string) *vimg.Layer {
	l := &vimg.Layer{Name: name, Visible: true, Opacity: 255, Pix: make([]byte, d.W*d.H)}
	if b := d.BlankIndex(); b != 0 {
		for i := range l.Pix {
			l.Pix[i] = byte(b)
		}
	}
	return l
}

// ---- moving and aligning (selection if there is one, else the layer's content) ----

// AlignKind places the content along one axis.
type AlignKind int

const (
	AlignKeep   AlignKind = iota // leave this axis alone
	AlignMin                     // left / top edge
	AlignCenter                  // middle
	AlignMax                     // right / bottom edge
)

// opaque reports whether the pixel p of the document is visible (its palette
// color is not fully transparent).
func opaque(d *vimg.Doc, p byte) bool { return int(p) < len(d.Palette) && d.Palette[p].A != 0 }

// contentBounds is the bounding box (inclusive) of the visible pixels of a
// layer; ok is false for an empty layer.
func contentBounds(d *vimg.Doc, pix []byte) (x0, y0, x1, y1 int, ok bool) {
	x0, y0, x1, y1 = d.W, d.H, -1, -1
	for i, p := range pix {
		if opaque(d, p) {
			x, y := i%d.W, i/d.W
			x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
		}
	}
	return x0, y0, x1, y1, x1 >= 0
}

// target is where a span [lo,hi] of a canvas of the given size goes.
func (k AlignKind) delta(lo, hi, size int) int {
	switch k {
	case AlignMin:
		return -lo
	case AlignCenter:
		return (size-(hi-lo+1))/2 - lo
	case AlignMax:
		return size - 1 - hi
	}
	return 0
}

// Nudge moves the selected pixels (sel matching the layer) or, without a
// selection, the whole layer by (dx,dy). It returns the selection to keep.
func (e *Editor) Nudge(frame, layer int, sel *Selection, dx, dy int) (*Selection, error) {
	if sel != nil && sel.Matches(e.Doc, frame, layer) {
		return e.MoveSelection(sel, dx, dy)
	}
	return nil, e.Shift(frame, layer, dx, dy)
}

// Align moves the selection (if it matches the layer) or else the visible
// content of the layer so that it touches the given edge or sits in the middle
// of the canvas, on each axis. An empty layer is left alone.
func (e *Editor) Align(frame, layer int, sel *Selection, ax, ay AlignKind) (*Selection, error) {
	d := e.Doc
	l := d.Layer(frame, layer)
	if l == nil {
		return sel, vimg.ErrRange
	}
	var x0, y0, x1, y1 int
	var ok bool
	if sel != nil && sel.Matches(d, frame, layer) {
		x0, y0, x1, y1, ok = sel.Bounds()
	} else {
		sel = nil
		x0, y0, x1, y1, ok = contentBounds(d, l.Pix)
	}
	if !ok {
		return sel, nil
	}
	return e.Nudge(frame, layer, sel, ax.delta(x0, x1, d.W), ay.delta(y0, y1, d.H))
}

// Autocrop cuts every frame and layer to the box that holds all visible pixels
// of the document. It reports false, with no change, when there is nothing to
// cut or nothing visible.
func (e *Editor) Autocrop() (bool, error) {
	d := e.Doc
	ux0, uy0, ux1, uy1 := d.W, d.H, -1, -1
	for _, f := range d.Frames {
		for _, l := range f.Layers {
			if x0, y0, x1, y1, ok := contentBounds(d, l.Pix); ok {
				ux0, uy0, ux1, uy1 = min(ux0, x0), min(uy0, y0), max(ux1, x1), max(uy1, y1)
			}
		}
	}
	if ux1 < 0 {
		return false, nil
	}
	return e.Crop(SelectRegion(d, SelectRect, 0, 0, ux0, uy0, ux1, uy1))
}

// SelectAll selects the whole layer.
func SelectAll(d *vimg.Doc, frame, layer int) *Selection {
	return SelectRegion(d, SelectRect, frame, layer, 0, 0, d.W-1, d.H-1)
}

// Invert returns the selection of every pixel this one leaves out, or nil if
// that is nothing.
func (s *Selection) Invert() *Selection {
	n := &Selection{Frame: s.Frame, Layer: s.Layer, W: s.W, H: s.H, Mask: make([]bool, len(s.Mask))}
	any := false
	for i, m := range s.Mask {
		n.Mask[i] = !m
		any = any || !m
	}
	if !any {
		return nil
	}
	return n
}
