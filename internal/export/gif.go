package export

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"sort"

	"github.com/mefoxdev/vide-formats/vimg"
)

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// GIFDelay converts a step duration to GIF centiseconds: rounded to the
// nearest, at least 2 (many viewers play a smaller delay as 10 cs).
func GIFDelay(ms int) int {
	return max((ms+5)/10, 2)
}

// gifAlphaCut is the alpha from which a pixel is opaque in a GIF (which has
// only fully transparent or fully opaque pixels).
const gifAlphaCut = 128

// encodeGIF writes an infinite-loop GIF. Index 0 of the global palette is the
// transparent color; the others are the colors the frames really use. A
// document palette of at most 255 visible colors therefore fits exactly. Pixels
// with alpha below 128 become transparent, the others opaque (their color kept).
// If more than 255 colors are used, the 255 most used stay and the rest map to
// the nearest of them (the note says so). Every frame is a full canvas and
// disposes to the background, so transparency never accumulates.
func encodeGIF(d *vimg.Doc, steps []Step, k int) ([]byte, []Step, string, error) {
	used := map[int]bool{}
	for _, s := range steps {
		used[s.Frame] = true
	}
	frames := map[int]*image.NRGBA{}
	counts := map[uint32]int{}
	semi := false
	for f := range used {
		img := d.Flatten(f)
		frames[f] = img
		for i := 0; i < len(img.Pix); i += 4 {
			a := img.Pix[i+3]
			if a == 0 {
				continue
			}
			if a < 255 {
				semi = true
			}
			counts[rgbKey(img.Pix[i], img.Pix[i+1], img.Pix[i+2])]++
		}
	}
	keys := make([]uint32, 0, len(counts))
	for c := range counts {
		keys = append(keys, c)
	}
	sort.Slice(keys, func(i, j int) bool {
		if counts[keys[i]] != counts[keys[j]] {
			return counts[keys[i]] > counts[keys[j]]
		}
		return keys[i] < keys[j]
	})
	reduced := len(keys) > 255
	if reduced {
		keys = keys[:255]
	}
	// stable palette order: by color value
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	pal := make(color.Palette, 0, len(keys)+1)
	pal = append(pal, color.RGBA{})
	index := map[uint32]uint8{}
	for _, c := range keys {
		index[c] = uint8(len(pal))
		pal = append(pal, color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255})
	}
	nearest := func(c uint32) uint8 {
		best, bd := 1, 1<<30
		for i := 1; i < len(pal); i++ {
			p := pal[i].(color.RGBA)
			dr, dg, db := int(uint8(c>>16))-int(p.R), int(uint8(c>>8))-int(p.G), int(uint8(c))-int(p.B)
			if dd := dr*dr + dg*dg + db*db; dd < bd {
				best, bd = i, dd
			}
		}
		return uint8(best)
	}
	if len(pal) == 1 {
		pal = append(pal, color.RGBA{0, 0, 0, 255}) // nothing visible: a valid 2-color table
	}
	w, h := d.W*k, d.H*k
	pix := map[int]*image.Paletted{}
	for f, img := range frames {
		p := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		row := make([]uint8, d.W)
		for y := 0; y < d.H; y++ {
			for x := 0; x < d.W; x++ {
				o := y*img.Stride + x*4
				row[x] = 0
				if img.Pix[o+3] >= gifAlphaCut {
					c := rgbKey(img.Pix[o], img.Pix[o+1], img.Pix[o+2])
					i, ok := index[c]
					if !ok {
						i = nearest(c)
						index[c] = i // cache: the nearest color never changes
					}
					row[x] = i
				}
			}
			for j := 0; j < k; j++ {
				out := p.Pix[(y*k+j)*p.Stride:]
				for x, v := range row {
					for i := 0; i < k; i++ {
						out[x*k+i] = v
					}
				}
			}
		}
		pix[f] = p
	}
	g := &gif.GIF{LoopCount: 0, Config: image.Config{ColorModel: pal, Width: w, Height: h}}
	written := make([]Step, len(steps))
	for i, s := range steps {
		cs := GIFDelay(s.Ms)
		g.Image = append(g.Image, pix[s.Frame])
		g.Delay = append(g.Delay, cs)
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
		written[i] = Step{s.Frame, cs * 10}
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, nil, "", err
	}
	note := ""
	switch {
	case reduced:
		note = "GIF has 256 colors: the image uses more, the rarest were mapped to the nearest ones."
	case semi:
		note = "GIF has no partial transparency: pixels under 50% alpha became transparent, the rest opaque."
	}
	if buf.Len() == 0 {
		return nil, nil, "", fmt.Errorf("the GIF is empty")
	}
	return buf.Bytes(), written, note, nil
}

func rgbKey(r, g, b uint8) uint32 { return uint32(r)<<16 | uint32(g)<<8 | uint32(b) }
