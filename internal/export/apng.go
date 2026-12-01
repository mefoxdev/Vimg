package export

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"

	"github.com/mefoxdev/vide-formats/vimg"
)

// APNG is written by hand over the chunks of image/png: every frame is encoded
// as an ordinary PNG, the pieces are re-wrapped as acTL / fcTL / IDAT / fdAT.
// All frames are full canvas, blend source, dispose none (a frame replaces the
// previous one entirely, so transparency never accumulates). The animation
// loops forever and the delays are exact milliseconds (delay_num/1000).

var pngSig = []byte("\x89PNG\r\n\x1a\n")

// alpha forces the 8-bit RGBA color type of the encoder even for an opaque
// frame: all frames of an APNG must have the type of the default image.
type alpha struct{ *image.NRGBA }

func (alpha) Opaque() bool { return false }

type chunk struct {
	typ  string
	data []byte
}

func appendChunk(b []byte, typ string, data []byte) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(data)))
	start := len(b)
	b = append(b, typ...)
	b = append(b, data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[start:]))
}

// readChunks splits a PNG into chunks and verifies the signature, lengths and
// CRCs. It requires IHDR first and IEND last, with nothing after it.
func readChunks(data []byte) ([]chunk, error) {
	if !bytes.HasPrefix(data, pngSig) {
		return nil, errors.New("not a PNG: bad signature")
	}
	var out []chunk
	p := len(pngSig)
	for {
		if len(data)-p < 12 {
			return nil, errors.New("truncated PNG")
		}
		n := int(binary.BigEndian.Uint32(data[p:]))
		if n < 0 || n > len(data)-p-12 {
			return nil, errors.New("PNG chunk longer than the file")
		}
		typ := string(data[p+4 : p+8])
		body := data[p+8 : p+8+n]
		if binary.BigEndian.Uint32(data[p+8+n:]) != crc32.ChecksumIEEE(data[p+4:p+8+n]) {
			return nil, fmt.Errorf("bad CRC in the %s chunk", typ)
		}
		out = append(out, chunk{typ, body})
		p += 12 + n
		if typ == "IEND" {
			if p != len(data) {
				return nil, errors.New("data after IEND")
			}
			break
		}
	}
	if out[0].typ != "IHDR" || len(out[0].data) != 13 {
		return nil, errors.New("the first chunk must be IHDR")
	}
	return out, nil
}

// idatOf returns the IHDR and the joined IDAT data of a PNG made by image/png.
func idatOf(data []byte) (ihdr, idat []byte, err error) {
	cs, err := readChunks(data)
	if err != nil {
		return nil, nil, err
	}
	for _, c := range cs {
		if c.typ == "IDAT" {
			idat = append(idat, c.data...)
		}
	}
	if len(idat) == 0 {
		return nil, nil, errors.New("no IDAT")
	}
	return cs[0].data, idat, nil
}

// encodeAPNG renders the steps (frames scaled by k) as an APNG.
func encodeAPNG(d *vimg.Doc, steps []Step, k int) ([]byte, []Step, error) {
	if len(steps) == 0 || len(steps) > vimg.MaxAnimSteps {
		return nil, nil, fmt.Errorf("an APNG needs 1..%d steps, not %d", vimg.MaxAnimSteps, len(steps))
	}
	type enc struct{ ihdr, idat []byte }
	cache := map[int]enc{}
	var ihdr []byte
	var out []byte
	written := make([]Step, len(steps))
	seq := uint32(0)
	fctl := func(w, h int, ms int) []byte {
		b := binary.BigEndian.AppendUint32(nil, seq)
		seq++
		b = binary.BigEndian.AppendUint32(b, uint32(w))
		b = binary.BigEndian.AppendUint32(b, uint32(h))
		b = binary.BigEndian.AppendUint32(b, 0) // x offset
		b = binary.BigEndian.AppendUint32(b, 0) // y offset
		b = binary.BigEndian.AppendUint16(b, uint16(ms))
		b = binary.BigEndian.AppendUint16(b, 1000)
		return append(b, 0, 0) // dispose none, blend source
	}
	for i, s := range steps {
		if s.Ms < 1 || s.Ms > 65535 {
			return nil, nil, fmt.Errorf("the step delay %d ms is not in 1..65535", s.Ms)
		}
		e, ok := cache[s.Frame]
		if !ok {
			data, err := encodePNG(alpha{scaled(d, s.Frame, k)})
			if err != nil {
				return nil, nil, err
			}
			h, idat, err := idatOf(data)
			if err != nil {
				return nil, nil, err
			}
			if ihdr == nil {
				ihdr = h
			} else if !bytes.Equal(ihdr, h) {
				return nil, nil, errors.New("the frames have different PNG headers")
			}
			e = enc{h, idat}
			cache[s.Frame] = e
		}
		if i == 0 {
			out = append(out, pngSig...)
			out = appendChunk(out, "IHDR", e.ihdr)
			act := binary.BigEndian.AppendUint32(nil, uint32(len(steps)))
			act = binary.BigEndian.AppendUint32(act, 0) // loop forever
			out = appendChunk(out, "acTL", act)
			w, h := int(binary.BigEndian.Uint32(e.ihdr)), int(binary.BigEndian.Uint32(e.ihdr[4:]))
			out = appendChunk(out, "fcTL", fctl(w, h, s.Ms))
			out = appendChunk(out, "IDAT", e.idat)
		} else {
			w, h := int(binary.BigEndian.Uint32(ihdr)), int(binary.BigEndian.Uint32(ihdr[4:]))
			out = appendChunk(out, "fcTL", fctl(w, h, s.Ms))
			fd := binary.BigEndian.AppendUint32(nil, seq)
			seq++
			out = appendChunk(out, "fdAT", append(fd, e.idat...))
		}
		written[i] = s
	}
	out = appendChunk(out, "IEND", nil)
	return out, written, nil
}

// APNGFrame is a decoded APNG frame.
type APNGFrame struct {
	Image *image.NRGBA
	Delay int // milliseconds
}

// DecodeAPNG strictly decodes an APNG written by encodeAPNG (and any APNG of
// full-canvas, source-blend frames): signature, CRCs, chunk order, sequence
// numbers, the frame count of acTL and the sizes are all verified. It returns
// the frames and the number of plays (0 is infinite).
func DecodeAPNG(data []byte) ([]APNGFrame, int, error) {
	cs, err := readChunks(data)
	if err != nil {
		return nil, 0, err
	}
	ihdr := cs[0].data
	w, h := int(binary.BigEndian.Uint32(ihdr)), int(binary.BigEndian.Uint32(ihdr[4:]))
	var frames []APNGFrame
	var cur []byte // IDAT/fdAT data of the frame being read
	var pend *APNGFrame
	haveACTL, seenIDAT := false, false
	wantFrames, plays := 0, 0
	seq := uint32(0)
	next := func(c chunk) error {
		if len(c.data) < 4 || binary.BigEndian.Uint32(c.data) != seq {
			return fmt.Errorf("%s: sequence number out of order", c.typ)
		}
		seq++
		return nil
	}
	flush := func() error {
		if pend == nil {
			return nil
		}
		if len(cur) == 0 {
			return errors.New("a frame has no image data")
		}
		hdr := append([]byte(nil), ihdr...)
		var png1 []byte
		png1 = append(png1, pngSig...)
		png1 = appendChunk(png1, "IHDR", hdr)
		png1 = appendChunk(png1, "IDAT", cur)
		png1 = appendChunk(png1, "IEND", nil)
		img, err := png.Decode(bytes.NewReader(png1))
		if err != nil {
			return fmt.Errorf("frame %d: %w", len(frames), err)
		}
		n := image.NewNRGBA(img.Bounds())
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				n.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
			}
		}
		pend.Image = n
		frames = append(frames, *pend)
		pend, cur = nil, nil
		return nil
	}
	for _, c := range cs[1:] {
		switch c.typ {
		case "acTL":
			if haveACTL || seenIDAT || len(c.data) != 8 {
				return nil, 0, errors.New("bad acTL chunk")
			}
			haveACTL = true
			wantFrames = int(binary.BigEndian.Uint32(c.data))
			plays = int(binary.BigEndian.Uint32(c.data[4:]))
			if wantFrames < 1 {
				return nil, 0, errors.New("acTL: no frames")
			}
		case "fcTL":
			if !haveACTL || len(c.data) != 26 {
				return nil, 0, errors.New("bad fcTL chunk")
			}
			if err := flush(); err != nil {
				return nil, 0, err
			}
			if err := next(c); err != nil {
				return nil, 0, err
			}
			fw, fh := int(binary.BigEndian.Uint32(c.data[4:])), int(binary.BigEndian.Uint32(c.data[8:]))
			fx, fy := binary.BigEndian.Uint32(c.data[12:]), binary.BigEndian.Uint32(c.data[16:])
			num, den := int(binary.BigEndian.Uint16(c.data[20:])), int(binary.BigEndian.Uint16(c.data[22:]))
			if fw != w || fh != h || fx != 0 || fy != 0 {
				return nil, 0, errors.New("only full-canvas frames are supported")
			}
			if c.data[24] != 0 || c.data[25] != 0 {
				return nil, 0, errors.New("only dispose none and blend source are supported")
			}
			if den == 0 {
				den = 100
			}
			pend = &APNGFrame{Delay: (num*1000 + den/2) / den}
		case "IDAT":
			if pend == nil || (seenIDAT && len(frames) > 0) {
				return nil, 0, errors.New("IDAT without its fcTL, or after the first frame")
			}
			seenIDAT = true
			cur = append(cur, c.data...)
		case "fdAT":
			if pend == nil || len(c.data) < 4 {
				return nil, 0, errors.New("fdAT without its fcTL")
			}
			if err := next(c); err != nil {
				return nil, 0, err
			}
			cur = append(cur, c.data[4:]...)
		}
	}
	if err := flush(); err != nil {
		return nil, 0, err
	}
	if !haveACTL {
		return nil, 0, errors.New("not an APNG: no acTL")
	}
	if len(frames) != wantFrames {
		return nil, 0, fmt.Errorf("acTL says %d frames, the file has %d", wantFrames, len(frames))
	}
	return frames, plays, nil
}
