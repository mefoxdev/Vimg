package ui

import (
	"image"
	"testing"

	"github.com/mefoxdev/vimg/internal/softkb"
)

func edit(c *Context, evs ...softkb.Event) (commit, cancel bool) {
	for _, e := range evs {
		if e.Key == 0 {
			for _, ch := range e.Text {
				c.insertRune(ch, false)
			}
			continue
		}
		commit, cancel = c.applyKey(e.Key)
	}
	return
}

func TestSoftKeyboardEditing(t *testing.T) {
	c := &Context{}
	edit(c, softkb.Event{Text: "héllo"}, softkb.Event{Key: softkb.KeyBackspace}, softkb.Event{Key: softkb.KeyLeft},
		softkb.Event{Key: softkb.KeyDelete}, softkb.Event{Text: "L!"})
	if string(c.buf) != "hélL!" || c.caret != 5 {
		t.Fatalf("%q %d", string(c.buf), c.caret)
	}
	edit(c, softkb.Event{Key: softkb.KeyHome}, softkb.Event{Key: softkb.KeyBackspace}, softkb.Event{Key: softkb.KeyLeft}, softkb.Event{Text: ">"})
	if string(c.buf) != ">hélL!" || c.caret != 1 {
		t.Fatalf("%q %d", string(c.buf), c.caret)
	}
	edit(c, softkb.Event{Key: softkb.KeyEnd}, softkb.Event{Key: softkb.KeyRight}, softkb.Event{Key: softkb.KeyDelete})
	if c.caret != len(c.buf) {
		t.Fatal("caret must stay inside the text")
	}
	if commit, cancel := edit(c, softkb.Event{Key: softkb.KeyEnter}); !commit || cancel {
		t.Fatal("enter commits")
	}
	if commit, cancel := edit(c, softkb.Event{Key: softkb.KeyEscape}); commit || !cancel {
		t.Fatal("escape cancels")
	}
}

func TestNumericFieldFiltersSoftText(t *testing.T) {
	c := &Context{}
	for _, ch := range "-1a2-3.\t" {
		c.insertRune(ch, true)
	}
	if string(c.buf) != "-123" {
		t.Fatalf("%q", string(c.buf))
	}
	c.applyKey(softkb.KeyHome)
	c.insertRune('-', true) // a second minus is refused
	if string(c.buf) != "-123" {
		t.Fatalf("%q", string(c.buf))
	}
}

func TestFinish(t *testing.T) {
	c := &Context{focus: "f", buf: []rune("ab")}
	out, committed, focused := c.finish("old", true, false, false, true)
	if out != "ab" || !committed || focused || c.focus != "" {
		t.Fatal("commit")
	}
	c.focus = "f"
	out, committed, focused = c.finish("old", false, true, false, true)
	if out != "old" || committed || focused || c.focus != "" {
		t.Fatal("cancel")
	}
}

func TestPublishKeyboard(t *testing.T) {
	softkb.Default.SetState(false, false, "")
	c := &Context{kbWants: true, kbNumeric: true, kbHint: "w"}
	c.kbRect = image.Rect(0, 0, 5, 5)
	if r := c.PublishKeyboard(); r.Empty() {
		t.Fatal("rect")
	}
	if s := softkb.Default.State(); !s.Wants || !s.Numeric || s.Hint != "w" {
		t.Fatalf("%+v", s)
	}
	if r := c.PublishKeyboard(); !r.Empty() || softkb.Default.State().Wants {
		t.Fatal("a field that was not drawn must release the keyboard")
	}
}
