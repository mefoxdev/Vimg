package export

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

// mkDoc makes a w×h document of n frames. Frame i has its pixel (0,0) in
// palette color 3+i (frame 0 red) and the pixel (w-1,h-1) black; the rest is
// transparent.
func mkDoc(t testing.TB, w, h, n int) *vimg.Doc {
	t.Helper()
	d, err := vimg.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	d.Frames = nil
	for i := 0; i < n; i++ {
		l := &vimg.Layer{Name: "L", Visible: true, Opacity: 255, Pix: make([]byte, w*h)}
		l.Pix[0] = byte(3 + i)
		l.Pix[w*h-1] = 1
		d.Frames = append(d.Frames, &vimg.Frame{Name: "f", Layers: []*vimg.Layer{l}})
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d
}

func nrgba(d *vimg.Doc, i int) color.NRGBA { return d.Palette[3+i] }

func sameColor(a, b color.Color) bool {
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

func TestOptionsValidate(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatal(err)
	}
	for _, o := range []Options{
		{Format: "bmp", Scale: 1},
		{Format: PNG, Scale: 0},
		{Format: PNG, Scale: 17},
		{Format: Sheet, Scale: 1, Cols: -1},
		{Format: Sheet, Scale: 1, Pad: 17},
		{Format: Sheet, Scale: 1, Pad: -1},
	} {
		if o.Validate() == nil {
			t.Errorf("%+v accepted", o)
		}
		if n := o.Normalize(); n.Validate() != nil {
			t.Errorf("%+v does not normalize: %+v", o, n)
		}
	}
}

func TestPNGScaled(t *testing.T) {
	d := mkDoc(t, 3, 2, 2)
	r, err := Render(d, Options{Format: PNG, Scale: 4, Anim: -1})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(r.Data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 12 || img.Bounds().Dy() != 8 || r.Ext != ".png" {
		t.Fatalf("size %v", img.Bounds())
	}
	for _, p := range [][2]int{{0, 0}, {3, 3}, {2, 1}} {
		if !sameColor(img.At(p[0], p[1]), nrgba(d, 0)) {
			t.Fatalf("block (0,0) at %v: %v", p, img.At(p[0], p[1]))
		}
	}
	if _, _, _, a := img.At(4, 0).RGBA(); a != 0 {
		t.Fatal("neighbour block must be transparent")
	}
	if !sameColor(img.At(11, 7), d.Palette[1]) || !sameColor(img.At(8, 4), d.Palette[1]) {
		t.Fatal("last block must be black")
	}
	m := r.Meta
	if m.FrameW != 12 || m.FrameH != 8 || m.SourceW != 3 || m.Scale != 4 || len(m.Cells) != 1 {
		t.Fatalf("meta %+v", m)
	}
}

func TestSheetRowMatchesRuntime(t *testing.T) {
	d := mkDoc(t, 4, 4, 3)
	r, err := Render(d, Options{Format: Sheet, Scale: 1, Anim: -1})
	if err != nil {
		t.Fatal(err)
	}
	want, err := d.ExportSheet()
	if err != nil {
		t.Fatal(err)
	}
	a, _ := png.Decode(bytes.NewReader(r.Data))
	b, _ := png.Decode(bytes.NewReader(want))
	if a.Bounds() != b.Bounds() {
		t.Fatalf("%v vs %v", a.Bounds(), b.Bounds())
	}
	for y := 0; y < 4; y++ {
		for x := 0; x < 12; x++ {
			if !sameColor(a.At(x, y), b.At(x, y)) {
				t.Fatalf("pixel %d,%d", x, y)
			}
		}
	}
	if r.Meta.Columns != 3 || r.Meta.Rows != 1 {
		t.Fatalf("meta %+v", r.Meta)
	}
}

func TestSheetGridPaddingScale(t *testing.T) {
	d := mkDoc(t, 2, 2, 5)
	o := Options{Format: Sheet, Scale: 3, Cols: 2, Pad: 4, Anim: -1}
	r, err := Render(d, o)
	if err != nil {
		t.Fatal(err)
	}
	img, _ := png.Decode(bytes.NewReader(r.Data))
	// cell 6×6, 2 columns, 3 rows, pad 4: 16 × 26
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 26 {
		t.Fatalf("size %v", img.Bounds())
	}
	m := r.Meta
	if m.Columns != 2 || m.Rows != 3 || m.Padding != 4 || m.ImageW != 16 || m.ImageH != 26 || len(m.Cells) != 5 {
		t.Fatalf("meta %+v", m)
	}
	for i, c := range m.Cells {
		if c.Frame != i || c.X != (i%2)*10 || c.Y != (i/2)*10 || c.W != 6 || c.H != 6 {
			t.Fatalf("cell %d: %+v", i, c)
		}
		if !sameColor(img.At(c.X, c.Y), nrgba(d, i)) || !sameColor(img.At(c.X+5, c.Y+5), d.Palette[1]) {
			t.Fatalf("cell %d pixels", i)
		}
	}
	// the gaps stay transparent
	for _, p := range [][2]int{{6, 0}, {9, 3}, {0, 6}, {5, 9}, {13, 25}} {
		if _, _, _, a := img.At(p[0], p[1]).RGBA(); a != 0 {
			t.Fatalf("gap pixel %v is not transparent", p)
		}
	}
	// the empty last cell of the grid is transparent as well
	if _, _, _, a := img.At(10, 20).RGBA(); a != 0 {
		t.Fatal("unused cell")
	}
	// more columns than frames behaves like a single row
	o.Cols, o.Pad = 50, 0
	r, err = Render(d, o)
	if err != nil || r.Meta.Columns != 5 || r.Meta.Rows != 1 || r.Meta.ImageW != 30 {
		t.Fatalf("%v %+v", err, r.Meta)
	}
}

func TestLimits(t *testing.T) {
	d := mkDoc(t, 512, 512, 3)
	// 512*16 = 8192 fits one side, 8192*8192 is over the pixel limit
	if _, err := Render(d, Options{Format: PNG, Scale: 16, Anim: -1}); err == nil || !strings.Contains(err.Error(), "pixels") {
		t.Fatalf("pixel limit: %v", err)
	}
	if _, err := Render(d, Options{Format: Sheet, Scale: 1, Anim: -1}); err != nil {
		t.Fatalf("three 512 frames fit: %v", err)
	}
	if _, err := Render(d, Options{Format: Sheet, Scale: 6, Anim: -1}); err == nil || !strings.Contains(err.Error(), "per side") {
		t.Fatalf("side limit: %v", err)
	}
	d2 := mkDoc(t, 4, 4, 2)
	if _, err := Render(d2, Options{Format: Sheet, Scale: 1, Pad: 16, Cols: 2, Anim: -1}); err != nil {
		t.Fatal(err)
	}
	if _, err := Render(d2, Options{Format: PNG, Scale: 99, Anim: -1}); err == nil {
		t.Fatal("scale 99 accepted")
	}
	// the exact side limit passes, one more fails
	d3 := mkDoc(t, 2048, 8, 1)
	if _, err := Render(d3, Options{Format: PNG, Scale: 4, Anim: -1}); err != nil {
		t.Fatalf("8192 wide: %v", err)
	}
	d4 := mkDoc(t, 2049, 8, 1)
	if _, err := Render(d4, Options{Format: PNG, Scale: 4, Anim: -1}); err == nil {
		t.Fatal("8196 wide accepted")
	}
	// an animation too big in total
	big := mkDoc(t, 1024, 1024, 1)
	big.Anims = []vimg.Anim{{Name: "long", DurationMs: 50, Frames: make([]int, 200)}}
	if _, err := Render(big, Options{Format: GIF, Scale: 1, Anim: 0}); err == nil || !strings.Contains(err.Error(), "in all") {
		t.Fatalf("animation total: %v", err)
	}
}

func animDoc(t testing.TB) *vimg.Doc {
	d := mkDoc(t, 3, 3, 3)
	d.Anims = []vimg.Anim{
		{Name: "walk", DurationMs: 120, Frames: []int{2, 0, 1, 0}},
		{Name: "fast", DurationMs: 3, Frames: []int{1}},
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestGIFRoundTrip(t *testing.T) {
	d := animDoc(t)
	r, err := Render(d, Options{Format: GIF, Scale: 2, Anim: 0})
	if err != nil {
		t.Fatal(err)
	}
	if r.Ext != ".gif" {
		t.Fatal(r.Ext)
	}
	g, err := gif.DecodeAll(bytes.NewReader(r.Data))
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Image) != 4 || g.LoopCount != 0 {
		t.Fatalf("frames %d loop %d", len(g.Image), g.LoopCount)
	}
	if g.Config.Width != 6 || g.Config.Height != 6 {
		t.Fatalf("config %v", g.Config)
	}
	for i, f := range []int{2, 0, 1, 0} {
		if g.Delay[i] != 12 {
			t.Fatalf("delay %d = %d", i, g.Delay[i])
		}
		img := g.Image[i]
		if img.Bounds() != image.Rect(0, 0, 6, 6) {
			t.Fatalf("frame bounds %v", img.Bounds())
		}
		for _, p := range [][2]int{{0, 0}, {1, 1}} {
			if !sameColor(img.At(p[0], p[1]), nrgba(d, f)) {
				t.Fatalf("step %d (frame %d) at %v: %v", i, f, p, img.At(p[0], p[1]))
			}
		}
		if _, _, _, a := img.At(2, 0).RGBA(); a != 0 {
			t.Fatalf("step %d: pixel must be transparent", i)
		}
		if !sameColor(img.At(5, 5), d.Palette[1]) {
			t.Fatalf("step %d: black corner", i)
		}
	}
	if len(r.Meta.Steps) != 4 || r.Meta.Steps[0] != (Step{2, 120}) || r.Meta.Loop != "infinite" || r.Meta.Played != "walk" {
		t.Fatalf("meta %+v", r.Meta)
	}
	if r.Note != "" {
		t.Fatalf("unexpected note %q", r.Note)
	}
}

func TestGIFDelayRounding(t *testing.T) {
	for ms, want := range map[int]int{1: 2, 3: 2, 20: 2, 24: 2, 25: 3, 100: 10, 104: 10, 105: 11, 60000: 6000} {
		if got := GIFDelay(ms); got != want {
			t.Errorf("GIFDelay(%d) = %d, want %d", ms, got, want)
		}
	}
	d := animDoc(t)
	r, err := Render(d, Options{Format: GIF, Scale: 1, Anim: 1})
	if err != nil {
		t.Fatal(err)
	}
	g, _ := gif.DecodeAll(bytes.NewReader(r.Data))
	if len(g.Image) != 1 || g.Delay[0] != 2 || r.Meta.Steps[0].Ms != 20 {
		t.Fatalf("delay %v meta %+v", g.Delay, r.Meta.Steps)
	}
}

func TestGIFAllFramesAndTransparency(t *testing.T) {
	d := mkDoc(t, 2, 2, 3)
	r, err := Render(d, Options{Format: GIF, Scale: 1, Anim: -1})
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(r.Data))
	if err != nil || len(g.Image) != 3 {
		t.Fatalf("%v", err)
	}
	for i := range g.Image {
		if g.Delay[i] != 10 {
			t.Fatalf("delay %d", g.Delay[i])
		}
		if _, _, _, a := g.Image[i].At(1, 0).RGBA(); a != 0 {
			t.Fatal("transparent pixel lost")
		}
		if g.Disposal[i] != gif.DisposalBackground {
			t.Fatal("disposal")
		}
	}
}

func TestGIFManyColorsAndPartialAlpha(t *testing.T) {
	d := mkDoc(t, 20, 20, 1)
	d.Palette = d.Palette[:0]
	for i := 0; i < 256; i++ { // 256 visible colors: one too many for a GIF with a transparent index
		d.Palette = append(d.Palette, color.NRGBA{uint8(i), uint8(255 - i), uint8(i * 7), 255})
	}
	l := d.Frames[0].Layers[0]
	for i := range l.Pix {
		l.Pix[i] = byte(i % 256)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	r, err := Render(d, Options{Format: GIF, Scale: 1, Anim: -1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Note, "256 colors") {
		t.Fatalf("note %q", r.Note)
	}
	if _, err := gif.DecodeAll(bytes.NewReader(r.Data)); err != nil {
		t.Fatal(err)
	}
	// 100 visible colors: exact
	d2 := mkDoc(t, 10, 10, 1)
	l = d2.Frames[0].Layers[0]
	for i := range l.Pix {
		l.Pix[i] = byte(1 + i%70)
	}
	r, err = Render(d2, Options{Format: GIF, Scale: 1, Anim: -1})
	if err != nil || r.Note != "" {
		t.Fatalf("%v %q", err, r.Note)
	}
	g, _ := gif.DecodeAll(bytes.NewReader(r.Data))
	for i, v := range l.Pix {
		x, y := i%10, i/10
		if !sameColor(g.Image[0].At(x, y), d2.Palette[v]) {
			t.Fatalf("pixel %d: %v vs %v", i, g.Image[0].At(x, y), d2.Palette[v])
		}
	}
	// partial alpha gives a note
	d3 := mkDoc(t, 2, 2, 1)
	d3.Palette[3] = color.NRGBA{9, 9, 9, 60}
	d3.Palette[1] = color.NRGBA{9, 9, 200, 200}
	r, err = Render(d3, Options{Format: GIF, Scale: 1, Anim: -1})
	if err != nil || !strings.Contains(r.Note, "partial transparency") {
		t.Fatalf("%v %q", err, r.Note)
	}
	g, _ = gif.DecodeAll(bytes.NewReader(r.Data))
	if _, _, _, a := g.Image[0].At(0, 0).RGBA(); a != 0 {
		t.Fatal("alpha 60 must be transparent")
	}
	if _, _, _, a := g.Image[0].At(1, 1).RGBA(); a == 0 {
		t.Fatal("alpha 200 must be opaque")
	}
}

func TestAPNGRoundTrip(t *testing.T) {
	d := animDoc(t)
	r, err := Render(d, Options{Format: APNG, Scale: 3, Anim: 0})
	if err != nil {
		t.Fatal(err)
	}
	if r.Ext != ".png" {
		t.Fatal(r.Ext)
	}
	// readable as a plain PNG too: the default image is step 0
	def, err := png.Decode(bytes.NewReader(r.Data))
	if err != nil || def.Bounds().Dx() != 9 {
		t.Fatalf("default image: %v", err)
	}
	frames, plays, err := DecodeAPNG(r.Data)
	if err != nil {
		t.Fatal(err)
	}
	if plays != 0 || len(frames) != 4 {
		t.Fatalf("plays %d frames %d", plays, len(frames))
	}
	for i, f := range []int{2, 0, 1, 0} {
		if frames[i].Delay != 120 {
			t.Fatalf("delay %d", frames[i].Delay)
		}
		img := frames[i].Image
		if img.Bounds() != image.Rect(0, 0, 9, 9) {
			t.Fatal(img.Bounds())
		}
		if img.NRGBAAt(2, 2) != nrgba(d, f) || img.NRGBAAt(8, 8) != d.Palette[1] || img.NRGBAAt(3, 0).A != 0 {
			t.Fatalf("step %d pixels", i)
		}
	}
	// ms-accurate: 3 ms stays 3 ms
	r, err = Render(d, Options{Format: APNG, Scale: 1, Anim: 1})
	if err != nil {
		t.Fatal(err)
	}
	frames, _, err = DecodeAPNG(r.Data)
	if err != nil || len(frames) != 1 || frames[0].Delay != 3 {
		t.Fatalf("%v %+v", err, frames)
	}
	// all frames: 100 ms
	r, _ = Render(d, Options{Format: APNG, Scale: 1, Anim: -1})
	frames, _, err = DecodeAPNG(r.Data)
	if err != nil || len(frames) != 3 || frames[2].Delay != 100 {
		t.Fatal(err)
	}
	if frames[1].Image.NRGBAAt(0, 0) != nrgba(d, 1) {
		t.Fatal("frame order")
	}
}

func TestAPNGOpaqueFramesKeepAlphaType(t *testing.T) {
	d := mkDoc(t, 2, 1, 2)
	for _, f := range d.Frames {
		f.Layers[0].Pix = []byte{byte(3), 1} // fully opaque frames
	}
	r, err := Render(d, Options{Format: APNG, Scale: 1, Anim: -1})
	if err != nil {
		t.Fatal(err)
	}
	if ct := r.Data[8+8+9]; ct != 6 {
		t.Fatalf("color type %d, want 6", ct)
	}
	if _, _, err := DecodeAPNG(r.Data); err != nil {
		t.Fatal(err)
	}
}

func TestAPNGStrictValidation(t *testing.T) {
	d := animDoc(t)
	r, err := Render(d, Options{Format: APNG, Scale: 1, Anim: 0})
	if err != nil {
		t.Fatal(err)
	}
	good := r.Data
	cs, _ := readChunks(good)
	var types []string
	for _, c := range cs {
		types = append(types, c.typ)
	}
	if strings.Join(types, " ") != "IHDR acTL fcTL IDAT fcTL fdAT fcTL fdAT fcTL fdAT IEND" {
		t.Fatalf("chunk order %v", types)
	}
	bad := map[string]func([]byte) []byte{
		"signature": func(b []byte) []byte { b[0] = 0; return b },
		"crc": func(b []byte) []byte {
			b[len(b)-1] ^= 1
			return b
		},
		"truncated": func(b []byte) []byte { return b[:len(b)-20] },
		"trailing":  func(b []byte) []byte { return append(b, 0) },
		"frame count": func(b []byte) []byte {
			// acTL data starts at 8 + 25 + 8
			binary.BigEndian.PutUint32(b[8+25+8:], 9)
			fixCRC(b, 8+25)
			return b
		},
		"sequence": func(b []byte) []byte {
			// the first fcTL data (sequence number) is at 8+25+20+8
			binary.BigEndian.PutUint32(b[8+25+20+8:], 5)
			fixCRC(b, 8+25+20)
			return b
		},
	}
	for name, mod := range bad {
		if _, _, err := DecodeAPNG(mod(append([]byte(nil), good...))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// a plain PNG is not an APNG
	plain, _ := Render(d, Options{Format: PNG, Scale: 1, Anim: -1})
	if _, _, err := DecodeAPNG(plain.Data); err == nil {
		t.Fatal("plain PNG accepted")
	}
}

// fixCRC recomputes the CRC of the chunk that starts at offset p.
func fixCRC(b []byte, p int) {
	n := int(binary.BigEndian.Uint32(b[p:]))
	binary.BigEndian.PutUint32(b[p+8+n:], crc32.ChecksumIEEE(b[p+4:p+8+n]))
}

func TestStepsForErrors(t *testing.T) {
	d := animDoc(t)
	if _, _, err := StepsFor(d, 7); err == nil {
		t.Fatal("missing animation")
	}
	d.Anims[0].Frames = []int{9}
	if _, _, err := StepsFor(d, 0); err == nil {
		t.Fatal("bad frame")
	}
	if _, err := Render(d, Options{Format: GIF, Scale: 1, Anim: 0}); err == nil {
		t.Fatal("render must fail")
	}
}

func TestSidecarJSON(t *testing.T) {
	d := animDoc(t)
	r, err := Render(d, Options{Format: Sheet, Scale: 2, Cols: 2, Pad: 1, Anim: -1})
	if err != nil {
		t.Fatal(err)
	}
	data, err := MetaJSON(r.Meta, "hero.png")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Image      string `json:"image"`
		Format     string `json:"format"`
		FrameW     int    `json:"frame_width"`
		FrameH     int    `json:"frame_height"`
		ImageW     int    `json:"image_width"`
		Cells      []Cell `json:"cells"`
		Animations []struct {
			Name       string `json:"name"`
			Frames     []int  `json:"frames"`
			DurationMs int    `json:"frame_duration_ms"`
			TotalMs    int    `json:"total_ms"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Image != "hero.png" || m.Format != "sheet" || m.FrameW != 6 || m.FrameH != 6 || m.ImageW != 13 || len(m.Cells) != 3 {
		t.Fatalf("%+v", m)
	}
	if c := m.Cells[2]; c.X != 0 || c.Y != 7 {
		t.Fatalf("cell 2 %+v", c)
	}
	if len(m.Animations) != 2 || m.Animations[0].Name != "walk" || m.Animations[0].DurationMs != 120 || m.Animations[0].TotalMs != 480 || len(m.Animations[0].Frames) != 4 {
		t.Fatalf("animations %+v", m.Animations)
	}
	// a document without animations gives an empty list, not null
	r, _ = Render(mkDoc(t, 2, 2, 1), Options{Format: PNG, Scale: 1, Anim: -1})
	data, _ = MetaJSON(r.Meta, "a.png")
	if !strings.Contains(string(data), `"animations": []`) {
		t.Fatalf("%s", data)
	}
}

func TestScale(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(1, 0, color.NRGBA{1, 2, 3, 4})
	if Scale(img, 1) != img {
		t.Fatal("scale 1 must return the image")
	}
	s := Scale(img, 3)
	for y := 0; y < 6; y++ {
		for x := 0; x < 6; x++ {
			want := color.NRGBA{}
			if x >= 3 && y < 3 {
				want = color.NRGBA{1, 2, 3, 4}
			}
			if s.NRGBAAt(x, y) != want {
				t.Fatalf("(%d,%d)", x, y)
			}
		}
	}
}
