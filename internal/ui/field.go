package ui

import (
	"image"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vimg/internal/softkb"
)

const fieldPad = 6

// Focused reports whether a text field currently captures the keyboard.
func (c *Context) Focused() bool { return c.focus != "" || c.External }

// FocusedField returns the id of the focused text field, or "".
func (c *Context) FocusedField() string { return c.focus }

// FocusField gives keyboard focus to the text field with the given id on the
// next frame, starting with value in its edit buffer.
func (c *Context) FocusField(id, value string) { c.nextFocus, c.nextBuf = id, value }

// KeyRepeat reports a key press with auto-repeat (in ticks).
func KeyRepeat(k ebiten.Key) bool { return repeat(k) }

// repeat reports a key press with auto-repeat (in ticks).
func repeat(k ebiten.Key) bool {
	d := inpututil.KeyPressDuration(k)
	return d == 1 || (d > 30 && d%3 == 0)
}

// Field draws an editable single-line text field and returns the edited text
// plus whether the edit was committed this frame (Enter, or click elsewhere).
// Escape cancels. When numeric is true only digits and a leading '-' are accepted.
// id must be stable and unique; if a focused field is not drawn for a frame it
// loses focus and its pending edit is dropped.
func (c *Context) Field(id string, r image.Rectangle, value string, numeric bool) (string, bool) {
	hover := c.Hover(r)
	focused := c.focus == id
	committed := false
	out := value

	if focused {
		c.focusSeen = true
		if c.Pressed {
			if hover {
				c.caret = c.caretAt(r, c.MX)
			} else {
				out, committed = string(c.buf), true
				c.focus, focused = "", false
			}
		}
	} else if hover && c.Pressed {
		c.nextFocus, c.nextBuf = id, value
	}

	if focused {
		// Hardware characters and keys first, then what the on-screen keyboard
		// sent; both go through the same editing code.
		for _, ch := range ebiten.AppendInputChars(nil) {
			c.insertRune(ch, numeric)
		}
		if k := hardwareKey(); k != 0 {
			commit, cancel := c.applyKey(k)
			out, committed, focused = c.finish(out, commit, cancel, committed, focused)
		}
		for _, e := range softkb.Default.Drain() {
			if !focused {
				break
			}
			if e.Key == 0 {
				for _, ch := range e.Text {
					c.insertRune(ch, numeric)
				}
				continue
			}
			commit, cancel := c.applyKey(e.Key)
			out, committed, focused = c.finish(out, commit, cancel, committed, focused)
		}
	}
	if focused {
		c.kbWants, c.kbNumeric, c.kbHint, c.kbRect = true, numeric, id, r
		if c.Pressed && hover {
			softkb.Default.Reshow()
		}
	}

	shown := value
	caret := 0
	if focused {
		shown, caret = string(c.buf), c.caret
	}
	off := 0.0
	if focused {
		off = c.scrollOff(r, caret)
	}
	blink := focused && (c.frame/30)%2 == 0
	c.Emit(func(d *ebiten.Image) {
		bg, border := c.Theme.Bg, c.Theme.Border
		if focused {
			border = c.Theme.Accent
		} else if hover {
			bg = c.Theme.PanelHead
		}
		FillRect(d, r, bg)
		StrokeRect(d, r, border)
		sub := d.SubImage(r.Inset(1)).(*ebiten.Image)
		x := float64(r.Min.X+fieldPad) - off
		c.DrawText(sub, shown, x, float64(r.Min.Y+(r.Dy()-FontSize)/2-1), c.Theme.Text)
		if blink {
			cx := int(x + c.TextWidth(string([]rune(shown)[:caret])))
			FillRect(sub, image.Rect(cx, r.Min.Y+4, cx+1, r.Max.Y-4), c.Theme.Text)
		}
	})
	return out, committed
}

func hasMinus(b []rune) bool { return strings.ContainsRune(string(b), '-') }

// scrollOff returns the horizontal scroll that keeps the caret visible.
func (c *Context) scrollOff(r image.Rectangle, caret int) float64 {
	cx := c.TextWidth(string(c.buf[:caret]))
	if vis := float64(r.Dx() - 2*fieldPad); cx > vis {
		return cx - vis
	}
	return 0
}

// caretAt maps a mouse x position to a rune index in the focused buffer.
func (c *Context) caretAt(r image.Rectangle, mx int) int {
	target := float64(mx-r.Min.X-fieldPad) + c.scrollOff(r, c.caret)
	best, bestD := 0, 1e18
	for i := 0; i <= len(c.buf); i++ {
		d := c.TextWidth(string(c.buf[:i])) - target
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// FieldBuffer returns the text being edited in the focused field id as it is
// right now (before it is committed), and whether that field has the focus.
// Call it before Field in the same frame: a click elsewhere commits and
// unfocuses the field inside Field.
func (c *Context) FieldBuffer(id string) (string, bool) {
	if c.focus != id {
		return "", false
	}
	return string(c.buf), true
}

// hardwareKey returns the editing key pressed on a hardware keyboard this
// frame (with auto-repeat for the repeating ones), or 0.
func hardwareKey() softkb.Key {
	switch {
	case repeat(ebiten.KeyBackspace):
		return softkb.KeyBackspace
	case repeat(ebiten.KeyDelete):
		return softkb.KeyDelete
	case repeat(ebiten.KeyArrowLeft):
		return softkb.KeyLeft
	case repeat(ebiten.KeyArrowRight):
		return softkb.KeyRight
	case inpututil.IsKeyJustPressed(ebiten.KeyHome):
		return softkb.KeyHome
	case inpututil.IsKeyJustPressed(ebiten.KeyEnd):
		return softkb.KeyEnd
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		return softkb.KeyEnter
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		return softkb.KeyEscape
	}
	return 0
}

// finish ends the edit after a key: Enter commits, Escape cancels.
func (c *Context) finish(out string, commit, cancel, committed, focused bool) (string, bool, bool) {
	switch {
	case commit:
		out, committed = string(c.buf), true
		c.focus, focused = "", false
	case cancel:
		c.focus, focused = "", false
	}
	return out, committed, focused
}

// insertRune inserts ch at the caret. Unprintable runes are ignored; a numeric
// field takes only digits and a single leading '-'.
func (c *Context) insertRune(ch rune, numeric bool) {
	if !unicode.IsPrint(ch) || (numeric && !(unicode.IsDigit(ch) || (ch == '-' && c.caret == 0 && !hasMinus(c.buf)))) {
		return
	}
	c.buf = append(c.buf[:c.caret], append([]rune{ch}, c.buf[c.caret:]...)...)
	c.caret++
}

// applyKey edits the buffer for one key and reports whether the key ends the
// edit by committing (Enter) or cancelling (Escape).
func (c *Context) applyKey(k softkb.Key) (commit, cancel bool) {
	switch k {
	case softkb.KeyBackspace:
		if c.caret > 0 {
			c.buf = append(c.buf[:c.caret-1], c.buf[c.caret:]...)
			c.caret--
		}
	case softkb.KeyDelete:
		if c.caret < len(c.buf) {
			c.buf = append(c.buf[:c.caret], c.buf[c.caret+1:]...)
		}
	case softkb.KeyLeft:
		if c.caret > 0 {
			c.caret--
		}
	case softkb.KeyRight:
		if c.caret < len(c.buf) {
			c.caret++
		}
	case softkb.KeyHome:
		c.caret = 0
	case softkb.KeyEnd:
		c.caret = len(c.buf)
	case softkb.KeyEnter:
		return true, false
	case softkb.KeyEscape:
		return false, true
	}
	return false, false
}

// PublishKeyboard tells the soft keyboard bridge whether a field has the focus
// and returns the screen rectangle of that field (zero when none). Call it
// once per frame after the widgets.
func (c *Context) PublishKeyboard() image.Rectangle {
	softkb.Default.SetState(c.kbWants, c.kbNumeric, c.kbHint)
	r := c.kbRect
	if !c.kbWants {
		r = image.Rectangle{}
	}
	c.kbWants = false
	return r
}
