// Package export renders a Vimg document to image files without a window:
// PNG (frame 0), a PNG sheet (single row or grid, with padding), an animated
// GIF and an animated PNG (APNG), all with an integer nearest-neighbour scale,
// plus the JSON sidecar that describes the result. The app only chooses the
// options and writes the bytes.
package export

import (
	"errors"
	"fmt"
	"image"

	"github.com/mefoxdev/vide-formats/vimg"
)

// Format is the kind of file an export makes.
type Format string

const (
	PNG   Format = "png"   // frame 0
	Sheet Format = "sheet" // all frames in a grid, one PNG
	GIF   Format = "gif"   // animated, infinite loop
	APNG  Format = "apng"  // animated PNG, infinite loop, ms-accurate delays
)

// Formats lists the formats in the order the UI shows them.
var Formats = []Format{PNG, Sheet, GIF, APNG}

// Limits of an export. Side and pixels are those of the runtime's images
// (vimg.MaxSheetSide, vimg.MaxSheetPixels); the animation limit bounds the
// pixels of all steps together, so that a long animation at a big scale cannot
// exhaust memory.
const (
	MaxScale      = 16
	MaxPad        = 16
	MaxSide       = vimg.MaxSheetSide
	MaxPixels     = vimg.MaxSheetPixels
	MaxAnimPixels = 1 << 27

	// DefaultStepMs is the step of "all frames" (the same as the preview).
	DefaultStepMs = 100
)

// Ext is the file extension of the format.
func (f Format) Ext() string {
	switch f {
	case GIF:
		return ".gif"
	}
	return ".png"
}

// Label is the name shown in the UI.
func (f Format) Label() string {
	switch f {
	case PNG:
		return "PNG"
	case Sheet:
		return "PNG sheet"
	case GIF:
		return "GIF"
	case APNG:
		return "APNG"
	}
	return string(f)
}

// Animated reports whether the format holds a sequence of timed steps.
func (f Format) Animated() bool { return f == GIF || f == APNG }

// Valid reports whether f is a known format.
func (f Format) Valid() bool {
	for _, k := range Formats {
		if f == k {
			return true
		}
	}
	return false
}

// Options says what to export.
type Options struct {
	Format  Format
	Scale   int  // 1..MaxScale
	Cols    int  // sheet: columns of the grid; 0 is a single row
	Pad     int  // sheet: transparent gap between cells, in output pixels (0..MaxPad)
	Anim    int  // animated formats: index of the animation, -1 for all frames
	Sidecar bool // also write the JSON description (the caller does that)
}

// Default is PNG, frame 0, scale 1.
func Default() Options { return Options{Format: PNG, Scale: 1, Anim: -1} }

// Normalize makes the options valid: unknown or out-of-range values become the
// defaults (loaded settings may be anything). Anim is not touched: it depends
// on the document.
func (o Options) Normalize() Options {
	if !o.Format.Valid() {
		o.Format = PNG
	}
	if o.Scale < 1 || o.Scale > MaxScale {
		o.Scale = 1
	}
	if o.Cols < 0 || o.Cols > vimg.MaxFrames {
		o.Cols = 0
	}
	if o.Pad < 0 || o.Pad > MaxPad {
		o.Pad = 0
	}
	return o
}

// Validate reports why the options cannot be used with any document.
func (o Options) Validate() error {
	switch {
	case !o.Format.Valid():
		return fmt.Errorf("unknown export format %q", o.Format)
	case o.Scale < 1 || o.Scale > MaxScale:
		return fmt.Errorf("the scale must be 1..%d, not %d", MaxScale, o.Scale)
	case o.Cols < 0 || o.Cols > vimg.MaxFrames:
		return fmt.Errorf("the sheet columns must be 0..%d, not %d", vimg.MaxFrames, o.Cols)
	case o.Pad < 0 || o.Pad > MaxPad:
		return fmt.Errorf("the padding must be 0..%d, not %d", MaxPad, o.Pad)
	}
	return nil
}

// Step is one step of an animated export.
type Step struct {
	Frame int `json:"frame"`
	Ms    int `json:"ms"` // the delay as written to the file
}

// Cell is a frame's place on a sheet.
type Cell struct {
	Frame int `json:"frame"`
	X     int `json:"x"`
	Y     int `json:"y"`
	W     int `json:"w"`
	H     int `json:"h"`
}

// AnimInfo is an animation of the document.
type AnimInfo struct {
	Name       string `json:"name"`
	Frames     []int  `json:"frames"`
	DurationMs int    `json:"frame_duration_ms"`
	TotalMs    int    `json:"total_ms"`
}

// Meta describes an export; MetaJSON turns it into the sidecar.
type Meta struct {
	Version     int        `json:"version"`
	Image       string     `json:"image"`
	Format      string     `json:"format"`
	SourceW     int        `json:"source_width"`
	SourceH     int        `json:"source_height"`
	Scale       int        `json:"scale"`
	FrameW      int        `json:"frame_width"`
	FrameH      int        `json:"frame_height"`
	ImageW      int        `json:"image_width"`
	ImageH      int        `json:"image_height"`
	Columns     int        `json:"columns,omitempty"`
	Rows        int        `json:"rows,omitempty"`
	Padding     int        `json:"padding,omitempty"`
	Cells       []Cell     `json:"cells,omitempty"`
	Steps       []Step     `json:"steps,omitempty"`
	Loop        string     `json:"loop,omitempty"`
	Played      string     `json:"played_animation,omitempty"`
	Animations  []AnimInfo `json:"animations"`
	FrameCount  int        `json:"frame_count"`
	Description string     `json:"generator"`
}

// Result is a rendered export.
type Result struct {
	Data []byte
	Ext  string // ".png" or ".gif"
	What string // short human description ("sheet of 4 frames")
	Note string // something the user should know (colors reduced), may be empty
	Meta Meta
}

// StepsFor returns the steps of an animated export: the animation anim (its
// frame order and per-step duration) or, for anim < 0, all frames in order at
// DefaultStepMs.
func StepsFor(d *vimg.Doc, anim int) ([]Step, string, error) {
	if anim < 0 {
		steps := make([]Step, len(d.Frames))
		for i := range steps {
			steps[i] = Step{i, DefaultStepMs}
		}
		return steps, "", nil
	}
	if anim >= len(d.Anims) {
		return nil, "", fmt.Errorf("there is no animation %d", anim)
	}
	a := d.Anims[anim]
	if len(a.Frames) == 0 || a.DurationMs < 1 {
		return nil, "", fmt.Errorf("the animation %q is empty", a.Name)
	}
	steps := make([]Step, len(a.Frames))
	for i, f := range a.Frames {
		if f < 0 || f >= len(d.Frames) {
			return nil, "", fmt.Errorf("the animation %q refers to the missing frame %d", a.Name, f)
		}
		steps[i] = Step{f, a.DurationMs}
	}
	return steps, a.Name, nil
}

// checkSize reports a clear error if an image of w×h (the output size) is
// over the limits.
func checkSize(what string, w, h int) error {
	if w > MaxSide || h > MaxSide {
		return fmt.Errorf("the %s would be %d×%d: at most %d pixels per side (lower the scale, the padding or the columns)", what, w, h, MaxSide)
	}
	if w*h > MaxPixels {
		return fmt.Errorf("the %s would be %d×%d = %d pixels: at most %d (lower the scale, the padding or the columns)", what, w, h, w*h, MaxPixels)
	}
	return nil
}

// Grid computes a sheet layout: columns, rows and the cell positions for n
// frames of cw×ch with the padding between cells. cols 0 means one row.
func Grid(n, cw, ch, cols, pad int) (columns, rows int, cells []Cell) {
	if cols <= 0 || cols > n {
		cols = n
	}
	rows = (n + cols - 1) / cols
	cells = make([]Cell, n)
	for i := range cells {
		cells[i] = Cell{Frame: i, X: (i % cols) * (cw + pad), Y: (i / cols) * (ch + pad), W: cw, H: ch}
	}
	return cols, rows, cells
}

// Plan reports the size of the image the options would make for d (a sheet's
// whole size, an animation's frame size) or the clear reason why it is over
// the limits. It renders nothing, so a dialog can call it every frame.
func Plan(d *vimg.Doc, o Options) (w, h int, err error) {
	if d == nil || len(d.Frames) == 0 {
		return 0, 0, errors.New("there is nothing to export")
	}
	if err := o.Validate(); err != nil {
		return 0, 0, err
	}
	fw, fh := d.W*o.Scale, d.H*o.Scale
	switch o.Format {
	case PNG:
		return fw, fh, checkSize("image", fw, fh)
	case Sheet:
		n := len(d.Frames)
		cols, rows, _ := Grid(n, fw, fh, o.Cols, o.Pad)
		w, h = cols*fw+(cols-1)*o.Pad, rows*fh+(rows-1)*o.Pad
		return w, h, checkSize(fmt.Sprintf("sheet of %d frames", n), w, h)
	}
	steps, _, err := StepsFor(d, o.Anim)
	if err != nil {
		return 0, 0, err
	}
	if err := checkSize("animation frame", fw, fh); err != nil {
		return 0, 0, err
	}
	if total := len(steps) * fw * fh; total > MaxAnimPixels {
		return 0, 0, fmt.Errorf("the animation would be %d steps of %d×%d = %d pixels in all: at most %d (lower the scale or export a shorter animation)", len(steps), fw, fh, total, MaxAnimPixels)
	}
	return fw, fh, nil
}

// Render makes the file for the options. The document is not changed.
func Render(d *vimg.Doc, o Options) (*Result, error) {
	if d == nil || len(d.Frames) == 0 {
		return nil, errors.New("there is nothing to export")
	}
	if _, _, err := Plan(d, o); err != nil {
		return nil, err
	}
	m := Meta{Version: 1, Format: string(o.Format), SourceW: d.W, SourceH: d.H, Scale: o.Scale,
		FrameW: d.W * o.Scale, FrameH: d.H * o.Scale, FrameCount: len(d.Frames), Description: "Vimg"}
	for _, a := range d.Anims {
		ai := AnimInfo{Name: a.Name, Frames: append([]int(nil), a.Frames...), DurationMs: a.DurationMs, TotalMs: a.DurationMs * len(a.Frames)}
		m.Animations = append(m.Animations, ai)
	}
	if m.Animations == nil {
		m.Animations = []AnimInfo{}
	}
	r := &Result{Meta: m}
	var err error
	switch o.Format {
	case PNG:
		err = renderPNG(d, o, r)
	case Sheet:
		err = renderSheet(d, o, r)
	case GIF, APNG:
		err = renderAnimated(d, o, r)
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

// scaled flattens a frame and enlarges it by the integer scale k.
func scaled(d *vimg.Doc, frame, k int) *image.NRGBA {
	return Scale(d.Flatten(frame), k)
}

// Scale enlarges img by the integer factor k (nearest neighbour, pixels become
// k×k blocks). k == 1 returns img itself.
func Scale(img *image.NRGBA, k int) *image.NRGBA {
	if k <= 1 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*k, h*k))
	for y := 0; y < h; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+w*4]
		row := out.Pix[(y*k)*out.Stride : (y*k)*out.Stride+w*k*4]
		for x := 0; x < w; x++ {
			for j := 0; j < k; j++ {
				copy(row[(x*k+j)*4:], src[x*4:x*4+4])
			}
		}
		for j := 1; j < k; j++ {
			copy(out.Pix[(y*k+j)*out.Stride:], row)
		}
	}
	return out
}

func renderPNG(d *vimg.Doc, o Options, r *Result) error {
	m := &r.Meta
	data, err := encodePNG(scaled(d, 0, o.Scale))
	if err != nil {
		return err
	}
	m.ImageW, m.ImageH = m.FrameW, m.FrameH
	m.Cells = []Cell{{0, 0, 0, m.FrameW, m.FrameH}}
	r.Data, r.Ext, r.What = data, ".png", "frame 0"
	if o.Scale > 1 {
		r.What += fmt.Sprintf(" at x%d", o.Scale)
	}
	return nil
}

func renderSheet(d *vimg.Doc, o Options, r *Result) error {
	m := &r.Meta
	n := len(d.Frames)
	cols, rows, cells := Grid(n, m.FrameW, m.FrameH, o.Cols, o.Pad)
	w := cols*m.FrameW + (cols-1)*o.Pad
	h := rows*m.FrameH + (rows-1)*o.Pad
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	for _, c := range cells {
		img := scaled(d, c.Frame, o.Scale)
		for y := 0; y < c.H; y++ {
			copy(sheet.Pix[(c.Y+y)*sheet.Stride+c.X*4:], img.Pix[y*img.Stride:y*img.Stride+c.W*4])
		}
	}
	data, err := encodePNG(sheet)
	if err != nil {
		return err
	}
	m.ImageW, m.ImageH, m.Columns, m.Rows, m.Padding, m.Cells = w, h, cols, rows, o.Pad, cells
	r.Data, r.Ext = data, ".png"
	r.What = fmt.Sprintf("sheet of %d frames", n)
	if o.Scale > 1 {
		r.What += fmt.Sprintf(" at x%d", o.Scale)
	}
	return nil
}

func renderAnimated(d *vimg.Doc, o Options, r *Result) error {
	m := &r.Meta
	steps, name, err := StepsFor(d, o.Anim)
	if err != nil {
		return err
	}
	m.ImageW, m.ImageH = m.FrameW, m.FrameH
	m.Loop, m.Played = "infinite", name
	r.What = fmt.Sprintf("%s of %d steps", o.Format.Label(), len(steps))
	if name != "" {
		r.What += fmt.Sprintf(" (animation %q)", name)
	} else {
		r.What += " (all frames)"
	}
	if o.Scale > 1 {
		r.What += fmt.Sprintf(" at x%d", o.Scale)
	}
	if o.Format == GIF {
		data, written, note, err := encodeGIF(d, steps, o.Scale)
		if err != nil {
			return err
		}
		r.Data, r.Ext, r.Note, m.Steps = data, ".gif", note, written
		return nil
	}
	data, written, err := encodeAPNG(d, steps, o.Scale)
	if err != nil {
		return err
	}
	r.Data, r.Ext, m.Steps = data, ".png", written
	return nil
}
