// Package ui is a tiny immediate-mode UI layer on top of Ebitengine.
//
// Widgets are evaluated in Update (they return interaction results) and
// record draw commands that are replayed in Draw.
package ui

import (
	"bytes"
	"image"
	"image/color"
	"log"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
)

// Theme holds the editor colors.
type Theme struct {
	Bg, Panel, PanelHead, Border, Text, TextDim, Accent, Button, ButtonHover, Grid color.RGBA
}

// DarkTheme is the default theme.
func DarkTheme() Theme {
	return Theme{
		Bg:          color.RGBA{0x1b, 0x1d, 0x23, 0xff},
		Panel:       color.RGBA{0x25, 0x28, 0x30, 0xff},
		PanelHead:   color.RGBA{0x2e, 0x32, 0x3c, 0xff},
		Border:      color.RGBA{0x12, 0x13, 0x17, 0xff},
		Text:        color.RGBA{0xe2, 0xe5, 0xec, 0xff},
		TextDim:     color.RGBA{0x8b, 0x92, 0xa3, 0xff},
		Accent:      color.RGBA{0x4f, 0x9d, 0xff, 0xff},
		Button:      color.RGBA{0x37, 0x3c, 0x48, 0xff},
		ButtonHover: color.RGBA{0x46, 0x4c, 0x5b, 0xff},
		Grid:        color.RGBA{0x2a, 0x2d, 0x35, 0xff},
	}
}

const (
	FontSize   = 14
	MonoSize   = 13
	LineHeight = 22
)

// Context carries input state, the theme and the recorded draw commands.
type Context struct {
	Theme Theme
	src   *text.GoTextFaceSource
	msrc  *text.GoTextFaceSource
	sized map[float64]*text.GoTextFace // regular faces by size in device pixels
	monos map[float64]*text.GoTextFace // monospace faces by size in device pixels

	// MonoAdv is the advance width of the monospace font, in logical pixels.
	MonoAdv float64
	// Scale is the number of device pixels per logical pixel (0 means 1). The
	// UI is laid out in logical pixels, but Render draws in device pixels:
	// rectangles, lines and text are scaled by Scale and the text is rasterised
	// at the device size, so it stays sharp on a high-density screen. The
	// pointer is given in logical pixels (Begin and SetPointer divide by Scale).
	Scale int
	// External is set by code that handles the keyboard itself (e.g. the code
	// editor); it makes Focused report true.
	External bool

	MX, MY, DX, DY            int
	Down, Pressed             bool // left button
	Released                  bool
	MiddleDown, MiddlePressed bool
	// Right button.
	RightDown, RightPressed, RightReleased bool
	MiddleReleased                         bool
	Wheel                                  float64
	// WheelX is the horizontal scroll (touchpads, tilt wheels).
	WheelX       float64
	Shift, Space bool

	cmds []func(dst *ebiten.Image)

	// text field state
	focus, nextFocus, nextBuf string
	focusSeen                 bool
	buf                       []rune
	caret, frame              int

	// Soft keyboard: set by the focused field during the frame, published by
	// PublishKeyboard.
	kbWants, kbNumeric bool
	kbHint             string
	kbRect             image.Rectangle

	// Lift is how far the UI is lifted (pixels) to stay above an on-screen
	// keyboard. The pointer is mapped into the lifted UI and Render draws it
	// moved up.
	Lift int
	lift *ebiten.Image
	lo   *ebiten.Image // logical-resolution scratch for EmitLogical
}

// ds is the scale the drawing helpers apply to logical coordinates while
// Render replays commands (1 otherwise, and inside EmitLogical commands).
var ds = 1.0

func (c *Context) scale() int { return max(c.Scale, 1) }

// ToLogical converts a position in device pixels (what Ebitengine reports when
// the screen is the size of the window in device pixels) to logical pixels.
func (c *Context) ToLogical(x, y int) (int, int) {
	k := c.scale()
	return floorDiv(x, k), floorDiv(y, k)
}

func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// New creates a Context with the built-in font.
func New() *Context {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		log.Fatal(err)
	}
	msrc, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	if err != nil {
		log.Fatal(err)
	}
	c := &Context{Theme: DarkTheme(), src: src, msrc: msrc, sized: map[float64]*text.GoTextFace{}, monos: map[float64]*text.GoTextFace{}}
	c.MonoAdv = c.measure(c.monoFace(MonoSize), "M")
	return c
}

// face returns the regular face at size device pixels.
func (c *Context) face(size float64) *text.GoTextFace {
	f, ok := c.sized[size]
	if !ok {
		f = &text.GoTextFace{Source: c.src, Size: size}
		c.sized[size] = f
	}
	return f
}

func (c *Context) monoFace(size float64) *text.GoTextFace {
	f, ok := c.monos[size]
	if !ok {
		f = &text.GoTextFace{Source: c.msrc, Size: size}
		c.monos[size] = f
	}
	return f
}

func (c *Context) measure(f *text.GoTextFace, s string) float64 {
	w, _ := text.Measure(s, f, 0)
	return w
}

// Begin polls input and clears the command list. Call at the start of Update.
func (c *Context) Begin() {
	x, y := ebiten.CursorPosition()
	x, y = c.ToLogical(x, y)
	y += c.Lift
	c.DX, c.DY = x-c.MX, y-c.MY
	c.MX, c.MY = x, y
	c.Down = ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft)
	c.Pressed = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	c.Released = inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
	c.MiddleDown = ebiten.IsMouseButtonPressed(ebiten.MouseButtonMiddle)
	c.MiddlePressed = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle)
	c.RightDown = ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight)
	c.RightPressed = inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)
	c.RightReleased = inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonRight)
	c.MiddleReleased = inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonMiddle)
	c.WheelX, c.Wheel = ebiten.Wheel()
	c.Shift = ebiten.IsKeyPressed(ebiten.KeyShift)
	c.frame++
	if c.focus != "" && !c.focusSeen {
		c.focus = "" // focused field was not drawn: drop the edit
	}
	c.focusSeen = false
	if c.nextFocus != "" {
		c.focus, c.buf = c.nextFocus, []rune(c.nextBuf)
		c.caret, c.frame, c.nextFocus = len(c.buf), 0, ""
		c.focusSeen = true
	}
	c.Space = !c.Focused() && ebiten.IsKeyPressed(ebiten.KeySpace)
	c.cmds = c.cmds[:0]
}

// Clear starts a frame without polling the devices: the pointer state is reset
// and the command list emptied. Tests that drive the UI by hand use it instead
// of Begin.
func (c *Context) Clear() {
	c.DX, c.DY = 0, 0
	c.Down, c.Pressed, c.Released = false, false, false
	c.MiddleDown, c.MiddlePressed, c.MiddleReleased = false, false, false
	c.RightDown, c.RightPressed, c.RightReleased = false, false, false
	c.Wheel, c.WheelX = 0, 0
	c.frame++
	c.cmds = c.cmds[:0]
}

// Render replays recorded commands onto dst, which is the screen in device
// pixels. Call from Draw.
func (c *Context) Render(dst *ebiten.Image) {
	k := c.scale()
	ds = float64(k)
	defer func() { ds = 1 }()
	if c.Lift <= 0 {
		dst.Fill(c.Theme.Bg)
		for _, f := range c.cmds {
			f(dst)
		}
		return
	}
	// Lifted above the keyboard: draw whole, then move up by whole pixels
	// (nearest, no interpolation).
	b := dst.Bounds()
	if c.lift == nil || c.lift.Bounds().Dx() != b.Dx() || c.lift.Bounds().Dy() != b.Dy() {
		c.lift = ebiten.NewImage(b.Dx(), b.Dy())
	}
	c.lift.Fill(c.Theme.Bg)
	for _, f := range c.cmds {
		f(c.lift)
	}
	dst.Fill(c.Theme.Bg)
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	op.GeoM.Translate(0, float64(-c.Lift*k))
	dst.DrawImage(c.lift, op)
}

// EmitLogical records a command that draws in logical pixels, one logical
// pixel being Scale device pixels (nearest, no smoothing): the pixel-art
// canvas, whose pixel boundaries must match the hit-testing exactly. f draws
// only inside r; the helpers of this package (FillRect, StrokeRect, Sub, Geo)
// work in logical pixels inside f.
func (c *Context) EmitLogical(r image.Rectangle, f func(dst *ebiten.Image)) {
	c.Emit(func(dst *ebiten.Image) {
		k := c.scale()
		if k == 1 {
			f(dst)
			return
		}
		b := dst.Bounds()
		lw, lh := (b.Dx()+k-1)/k, (b.Dy()+k-1)/k
		if c.lo == nil || c.lo.Bounds().Dx() != lw || c.lo.Bounds().Dy() != lh {
			c.lo = ebiten.NewImage(lw, lh)
		}
		r := r.Intersect(c.lo.Bounds())
		if r.Empty() {
			return
		}
		sub := c.lo.SubImage(r).(*ebiten.Image)
		sub.Clear()
		ds = 1
		f(c.lo)
		ds = float64(k)
		op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
		op.GeoM.Scale(float64(k), float64(k))
		op.GeoM.Translate(float64(r.Min.X*k), float64(r.Min.Y*k))
		dst.DrawImage(sub, op)
	})
}

// Sub is dst.SubImage(r) for a rectangle in logical pixels.
func Sub(dst *ebiten.Image, r image.Rectangle) *ebiten.Image {
	k := int(ds)
	return dst.SubImage(image.Rect(r.Min.X*k, r.Min.Y*k, r.Max.X*k, r.Max.Y*k)).(*ebiten.Image)
}

// Geo finishes the geometry of an image drawn at logical coordinates: it
// scales what op already holds (scale, translate) to device pixels.
func Geo(op *ebiten.DrawImageOptions) { op.GeoM.Scale(ds, ds) }

// Emit records a custom draw command.
func (c *Context) Emit(f func(dst *ebiten.Image)) { c.cmds = append(c.cmds, f) }

// Hover reports whether the cursor is inside r.
func (c *Context) Hover(r image.Rectangle) bool { return image.Pt(c.MX, c.MY).In(r) }

// Fill draws a filled rectangle.
func (c *Context) Fill(r image.Rectangle, col color.RGBA) {
	c.Emit(func(d *ebiten.Image) { FillRect(d, r, col) })
}

// FillRect draws a filled rectangle (in logical pixels) onto dst.
func FillRect(dst *ebiten.Image, r image.Rectangle, col color.RGBA) {
	k := float32(ds)
	vector.FillRect(dst, float32(r.Min.X)*k, float32(r.Min.Y)*k, float32(r.Dx())*k, float32(r.Dy())*k, col, false)
}

// StrokeRect draws a 1 logical pixel rectangle outline onto dst.
func StrokeRect(dst *ebiten.Image, r image.Rectangle, col color.RGBA) {
	k := float32(ds)
	vector.StrokeRect(dst, (float32(r.Min.X)+.5)*k, (float32(r.Min.Y)+.5)*k, (float32(r.Dx())-1)*k, (float32(r.Dy())-1)*k, k, col, false)
}

// drawText draws s with its top-left at (x, y) logical pixels on whole device
// pixels, with linear filtering; f is already at the device size.
func drawText(dst *ebiten.Image, f *text.GoTextFace, s string, x, y float64, col color.RGBA) {
	op := &text.DrawOptions{}
	op.Filter = ebiten.FilterLinear
	op.GeoM.Translate(math.Round(x*ds), math.Round(y*ds))
	op.ColorScale.ScaleWithColor(col)
	text.Draw(dst, s, f, op)
}

// DrawText draws s with its top-left corner at (x, y).
func (c *Context) DrawText(dst *ebiten.Image, s string, x, y float64, col color.RGBA) {
	drawText(dst, c.face(FontSize*ds), s, x, y, col)
}

// DrawTextSize draws s at the given font size (logical pixels) with its
// top-left at (x, y).
func (c *Context) DrawTextSize(dst *ebiten.Image, s string, x, y, size float64, col color.RGBA) {
	if size < 1 {
		return
	}
	size = min(size, 512)
	drawText(dst, c.face(min(size*ds, 2048)), s, x, y, col)
}

// DrawMono draws s in the monospace font with its top-left at (x, y).
func (c *Context) DrawMono(dst *ebiten.Image, s string, x, y float64, col color.RGBA) {
	drawText(dst, c.monoFace(MonoSize*ds), s, x, y, col)
}

// TextWidth returns the width of s in logical pixels, measured at the size it
// is drawn at (the device size), so fitting and clipping agree with the pixels.
func (c *Context) TextWidth(s string) float64 {
	k := float64(c.scale())
	return c.measure(c.face(FontSize*k), s) / k
}

// Text records a text label inside a line of LineHeight at r.
func (c *Context) Text(r image.Rectangle, s string, col color.RGBA) {
	c.Emit(func(d *ebiten.Image) {
		c.DrawText(d, s, float64(r.Min.X), float64(r.Min.Y+(r.Dy()-FontSize)/2-1), col)
	})
}

// Panel draws a titled panel and returns its content rectangle.
func (c *Context) Panel(r image.Rectangle, title string) image.Rectangle {
	head := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+LineHeight+2)
	c.Emit(func(d *ebiten.Image) {
		FillRect(d, r, c.Theme.Panel)
		FillRect(d, head, c.Theme.PanelHead)
		StrokeRect(d, r, c.Theme.Border)
	})
	c.Text(head.Inset(8).Intersect(head), title, c.Theme.TextDim)
	return image.Rect(r.Min.X+1, head.Max.Y, r.Max.X-1, r.Max.Y-1)
}

// Button draws a button and reports whether it was clicked this frame.
func (c *Context) Button(r image.Rectangle, label string, enabled bool) bool {
	return c.button(r, label, enabled, false)
}

// Toggle draws a button that is highlighted while active; it reports clicks.
func (c *Context) Toggle(r image.Rectangle, label string, active bool) bool {
	return c.button(r, label, true, active)
}

// FitText shortens s with an ellipsis so it is at most maxW pixels wide.
// It returns "" if not even one character fits.
func (c *Context) FitText(s string, maxW float64) string {
	if c.TextWidth(s) <= maxW {
		return s
	}
	rs := []rune(s)
	for n := len(rs) - 1; n > 0; n-- {
		if t := string(rs[:n]) + "…"; c.TextWidth(t) <= maxW {
			return t
		}
	}
	return ""
}

func (c *Context) button(r image.Rectangle, label string, enabled, active bool) bool {
	hover := enabled && c.Hover(r)
	col, tcol := c.Theme.Button, c.Theme.Text
	if hover {
		col = c.Theme.ButtonHover
	}
	if active {
		col = color.RGBA{0x2f, 0x5f, 0x9e, 0xff}
	}
	if !enabled {
		tcol = c.Theme.TextDim
	}
	c.Emit(func(d *ebiten.Image) {
		FillRect(d, r, col)
		StrokeRect(d, r, c.Theme.Border)
		c.DrawText(d, label, float64(r.Min.X)+(float64(r.Dx())-c.TextWidth(label))/2, float64(r.Min.Y+(r.Dy()-FontSize)/2-1), tcol)
	})
	return hover && c.Pressed
}

// Pointer is what a touch screen says instead of the mouse.
type Pointer struct {
	X, Y                    int
	Down, Pressed, Released bool
	// Scroll is a drag-scroll in pixels (positive follows the finger); it is
	// delivered as wheel steps of 40 pixels.
	ScrollX, ScrollY int
}

// SetPointer replaces the left mouse button and the cursor with a touch
// pointer for this frame. Call it after Begin.
func (c *Context) SetPointer(p Pointer) {
	c.DX, c.DY = p.X-c.MX, p.Y-c.MY
	c.MX, c.MY = p.X, p.Y
	c.Down, c.Pressed, c.Released = p.Down, p.Pressed, p.Released
	c.RightDown, c.RightPressed, c.RightReleased = false, false, false
	c.MiddleDown, c.MiddlePressed, c.MiddleReleased = false, false, false
	// one dominant axis: lists scroll with the vertical wheel, strips too
	sx, sy := p.ScrollX, p.ScrollY
	if abs(sx) > abs(sy) {
		sy = sx
	}
	c.Wheel, c.WheelX = float64(sy)/40, 0
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// Mute hides the mouse buttons and the wheel from the widgets that follow
// (while a dialog is open); the returned function restores them.
func (c *Context) Mute() (restore func()) {
	pr, rp, mp, md, mr, wh, dn, rd, rl, rr := c.Pressed, c.RightPressed, c.MiddlePressed, c.MiddleDown, c.MiddleReleased, c.Wheel, c.Down, c.RightDown, c.Released, c.RightReleased
	mx, my := c.MX, c.MY
	c.MX, c.MY = -1<<20, -1<<20 // nothing is hovered
	c.Pressed, c.RightPressed, c.MiddlePressed, c.MiddleDown, c.MiddleReleased, c.Wheel, c.Down, c.RightDown, c.Released, c.RightReleased = false, false, false, false, false, 0, false, false, false, false
	return func() {
		c.MX, c.MY = mx, my
		c.Pressed, c.RightPressed, c.MiddlePressed, c.MiddleDown, c.MiddleReleased, c.Wheel, c.Down, c.RightDown, c.Released, c.RightReleased = pr, rp, mp, md, mr, wh, dn, rd, rl, rr
	}
}
