package softkb

import (
	"reflect"
	"testing"
)

func TestIgnoredWhenNoFieldWantsInput(t *testing.T) {
	b := New()
	b.PushText("abc")
	if b.PushKey(KeyEnter) || len(b.Drain()) != 0 {
		t.Fatal("input must be dropped without a focused field")
	}
}

func TestQueueKeepsOrderAndDrains(t *testing.T) {
	b := New()
	b.SetState(true, false, "name")
	b.PushText("ab")
	b.PushKey(KeyBackspace)
	b.PushText("é")
	want := []Event{{Text: "ab"}, {Key: KeyBackspace}, {Text: "é"}}
	if got := b.Drain(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	if len(b.Drain()) != 0 {
		t.Fatal("drain must empty the queue")
	}
}

func TestNewlineIsEnter(t *testing.T) {
	b := New()
	b.SetState(true, false, "")
	b.PushText("a\nb\r\nc\r")
	want := []Event{{Text: "a"}, {Key: KeyEnter}, {Text: "b"}, {Key: KeyEnter}, {Text: "c"}, {Key: KeyEnter}}
	if got := b.Drain(); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestUnknownKeyRejected(t *testing.T) {
	b := New()
	b.SetState(true, false, "")
	for _, k := range []Key{0, -1, keyEnd, 99} {
		if b.PushKey(k) {
			t.Fatalf("key %d accepted", k)
		}
	}
	if !b.PushKey(KeyEscape) {
		t.Fatal("escape rejected")
	}
}

func TestLosingFocusDropsQueueAndState(t *testing.T) {
	b := New()
	b.SetState(true, true, "w")
	b.PushText("12")
	if s := b.State(); !s.Wants || !s.Numeric || s.Hint != "w" {
		t.Fatalf("%+v", s)
	}
	b.SetState(false, true, "w")
	if s := b.State(); s.Wants || s.Numeric || s.Hint != "" || len(b.Drain()) != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestQueueIsBounded(t *testing.T) {
	b := New()
	b.SetState(true, false, "")
	for i := 0; i < MaxQueue*2; i++ {
		b.PushKey(KeyLeft)
	}
	if n := len(b.Drain()); n != MaxQueue {
		t.Fatalf("%d", n)
	}
}

func TestReshowAndInset(t *testing.T) {
	b := New()
	b.Reshow()
	b.Reshow()
	if b.State().ShowSeq != 2 {
		t.Fatal("seq")
	}
	b.SetInset(-5)
	if b.Inset() != 0 {
		t.Fatal("negative inset")
	}
	b.SetInset(300)
	if b.Inset() != 300 {
		t.Fatal("inset")
	}
}

func TestLift(t *testing.T) {
	cases := []struct{ top, bottom, h, inset, margin, want int }{
		{100, 120, 800, 0, 8, 0},     // no keyboard
		{100, 120, 800, 300, 8, 0},   // field above the keyboard
		{600, 620, 800, 300, 8, 128}, // 628-500
		{50, 70, 300, 280, 8, 50},    // never push the top off the screen
		{700, 720, 800, 100, 8, 28},  // limited by what is needed
		{700, 790, 800, 50, 8, 48},   // limited by the inset
	}
	for _, c := range cases {
		if got := Lift(c.top, c.bottom, c.h, c.inset, c.margin); got != c.want {
			t.Errorf("%+v: got %d", c, got)
		}
	}
}
