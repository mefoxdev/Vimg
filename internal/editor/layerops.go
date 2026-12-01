package editor

import (
	"errors"
	"fmt"
	"image/color"
	"slices"

	"github.com/mefoxdev/vide-formats/vimg"
)

// ErrNothingToMerge reports a merge or flatten with fewer than two layers.
var ErrNothingToMerge = errors.New("editor: there is nothing to merge")

// mergeLayers replaces the layers of frame at the ascending indices idxs
// (at least two) with ONE layer at idxs[0]. The new layer is the composite of
// those layers (the document's composite rules: only visible layers count,
// opacity, source-over), named like the lowest of them, visible, opacity 255.
// Since source-over is associative, the picture of the frame does not change
// (up to the 8-bit rounding of the composite).
//
// Exactness: the pixels of an indexed layer are palette entries, so every
// composed color must be one. A color that the palette lacks (a half
// transparent blend, say) is appended to the palette; a fully transparent
// result uses the first transparent entry. If the palette would grow past 256
// entries nothing happens and the error says how many colors are missing. One
// undo step (the palette is restored with the layers). The layer count only
// shrinks, so the 64 layer and 8 MiB limits cannot be hit.
func (e *Editor) mergeLayers(frame int, idxs []int) (int, error) {
	e.CancelStroke()
	ls, err := e.layers(frame)
	if err != nil {
		return 0, err
	}
	if len(idxs) < 2 {
		return 0, ErrNothingToMerge
	}
	drop := map[int]bool{}
	var src []*vimg.Layer
	for k, i := range idxs {
		if i < 0 || i >= len(ls) || (k > 0 && i <= idxs[k-1]) {
			return 0, vimg.ErrRange
		}
		if k > 0 {
			drop[i] = true
		}
		src = append(src, ls[i])
	}
	d := e.Doc
	pix, extra, err := composeIndexed(d, src)
	if err != nil {
		return 0, err
	}
	merged := &vimg.Layer{Name: src[0].Name, Visible: true, Opacity: 255, Pix: pix}
	var next []*vimg.Layer
	for i, l := range ls {
		switch {
		case i == idxs[0]:
			next = append(next, merged)
		case !drop[i]:
			next = append(next, l)
		}
	}
	oldLayers, oldPal := slices.Clone(ls), slices.Clone(d.Palette)
	cost := 128 + len(pix)
	for _, l := range src {
		cost += len(l.Pix)
	}
	e.run(func(d *vimg.Doc) {
		d.Frames[frame].Layers = slices.Clone(next)
		d.Palette = append(slices.Clone(oldPal), extra...)
	}, func(d *vimg.Doc) {
		d.Frames[frame].Layers = slices.Clone(oldLayers)
		d.Palette = slices.Clone(oldPal)
	}, cost)
	return idxs[0], nil
}

// composeIndexed composites layers (bottom first) over nothing and maps the
// result to palette indices; extra are the colors that had to be appended.
func composeIndexed(d *vimg.Doc, layers []*vimg.Layer) (pix []byte, extra []color.NRGBA, err error) {
	tmp := &vimg.Doc{W: d.W, H: d.H, Palette: d.Palette, Frames: []*vimg.Frame{{Layers: layers}}}
	img := tmp.Flatten(0)
	index := make(map[color.NRGBA]int, len(d.Palette)+8)
	for i := len(d.Palette) - 1; i >= 0; i-- {
		index[d.Palette[i]] = i // the first of equal entries wins
	}
	blank := d.TransparentIndex() // -1: a [0,0,0,0] entry is added on demand
	pix = make([]byte, d.W*d.H)
	for i := range pix {
		c := color.NRGBA{img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3]}
		if c.A == 0 && blank >= 0 {
			pix[i] = byte(blank)
			continue
		}
		k, ok := index[c]
		if !ok {
			k = len(d.Palette) + len(extra)
			index[c] = k
			extra = append(extra, c)
			if k >= vimg.MaxPalette {
				// count every missing color for the message
				return nil, nil, missingColors(d, img)
			}
		}
		pix[i] = byte(k)
	}
	return pix, extra, nil
}

// missingColors builds the "palette is full" error with the real number of
// colors that the composite needs and the palette lacks.
func missingColors(d *vimg.Doc, img interface{ At(x, y int) color.Color }) error {
	have := map[color.NRGBA]bool{}
	for _, c := range d.Palette {
		have[c] = true
	}
	need := map[color.NRGBA]bool{}
	for y := 0; y < d.H; y++ {
		for x := 0; x < d.W; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if !have[c] && !(c.A == 0 && d.TransparentIndex() >= 0) {
				need[c] = true
			}
		}
	}
	return fmt.Errorf("%w: merging needs %d new colors but the palette has room for %d", vimg.ErrPaletteFull, len(need), vimg.MaxPalette-len(d.Palette))
}

// MergeDown merges layer i into the layer below it (see mergeLayers) and
// returns the index of the result.
func (e *Editor) MergeDown(frame, i int) (int, error) {
	if _, err := e.checkLayer(frame, i); err != nil {
		return 0, err
	}
	if i == 0 {
		return 0, fmt.Errorf("%w: there is no layer below", ErrNothingToMerge)
	}
	return e.mergeLayers(frame, []int{i - 1, i})
}

// FlattenFrame merges all visible layers of a frame into one (see
// mergeLayers); hidden layers stay as they are. It returns the index of the
// result, which takes the place of the lowest visible layer.
func (e *Editor) FlattenFrame(frame int) (int, error) {
	ls, err := e.layers(frame)
	if err != nil {
		return 0, err
	}
	var idxs []int
	for i, l := range ls {
		if l.Visible {
			idxs = append(idxs, i)
		}
	}
	if len(idxs) < 2 {
		return 0, fmt.Errorf("%w: the frame has fewer than two visible layers", ErrNothingToMerge)
	}
	return e.mergeLayers(frame, idxs)
}

// copyName is the name of a copy of a layer: "<name> copy", shortened to fit.
func copyName(name string) string {
	const suffix = " copy"
	r := []rune(name)
	if len(r)+len(suffix) > vimg.MaxNameLen {
		r = r[:vimg.MaxNameLen-len(suffix)]
	}
	return string(r) + suffix
}

// insertCopy inserts an independent copy of layer src of frame into frame dst
// at index at.
func (e *Editor) insertCopy(frame, i, dst, at int) error {
	l, err := e.checkLayer(frame, i)
	if err != nil {
		return err
	}
	dl, err := e.layers(dst)
	if err != nil {
		return err
	}
	if at < 0 || at > len(dl) {
		return vimg.ErrRange
	}
	if len(dl) >= vimg.MaxLayers {
		return fmt.Errorf("%w: at most %d layers per frame", vimg.ErrLimit, vimg.MaxLayers)
	}
	if err := e.fits(1); err != nil {
		return err
	}
	c := cloneLayer(l)
	c.Name = copyName(l.Name)
	e.run(func(d *vimg.Doc) { f := d.Frames[dst]; f.Layers = slices.Insert(f.Layers, at, c) },
		func(d *vimg.Doc) { f := d.Frames[dst]; f.Layers = slices.Delete(f.Layers, at, at+1) }, 64+len(c.Pix))
	return nil
}

// DuplicateLayer inserts a copy of layer i right above it and returns the
// index of the copy.
func (e *Editor) DuplicateLayer(frame, i int) (int, error) {
	if err := e.insertCopy(frame, i, frame, i+1); err != nil {
		return 0, err
	}
	return i + 1, nil
}

// CopyLayerToFrame puts a copy of layer i of frame on top of the layers of
// frame dst (another frame) and returns its index there.
func (e *Editor) CopyLayerToFrame(frame, i, dst int) (int, error) {
	if dst == frame {
		return 0, fmt.Errorf("%w: choose another frame", vimg.ErrRange)
	}
	dl, err := e.layers(dst)
	if err != nil {
		return 0, err
	}
	at := len(dl)
	if err := e.insertCopy(frame, i, dst, at); err != nil {
		return 0, err
	}
	return at, nil
}
