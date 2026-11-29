// Package softkb is the bridge between the on-screen keyboard of the host
// (the Android app) and the text fields of the editor. It has no
// dependencies, so everything is covered by plain tests.
//
// The editor publishes whether a text field has the focus (SetState); the host
// shows or hides its keyboard accordingly and pushes what the user types
// (PushText, PushKey). The editor drains the queue once per frame and feeds
// the events to the focused field exactly like hardware keys and characters.
// The host also reports how much of the bottom of the screen the keyboard
// covers (SetInset) so the editor can lift the field above it.
package softkb

import "sync"

// Key is an editing key a soft keyboard can send. The values are part of the
// host interface (mobile.PushKey) and must not change.
type Key int

const (
	KeyBackspace Key = iota + 1
	KeyDelete
	KeyEnter
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyEscape
	keyEnd // first invalid value
)

// Valid reports whether k is a known key.
func (k Key) Valid() bool { return k > 0 && k < keyEnd }

// Event is typed text or one key; exactly one of Text and Key is set.
type Event struct {
	Text string
	Key  Key
}

// MaxQueue bounds the queue: a host that pushes faster than the editor drains
// (the editor is paused, say) cannot grow it without limit.
const MaxQueue = 512

// State is what the editor asks of the keyboard.
type State struct {
	Wants   bool   // a text field has the focus
	Numeric bool   // the field takes only digits and a minus sign
	Hint    string // short description of the field (its id), for the host
	// ShowSeq grows each time the editor wants the keyboard shown again, for
	// instance when the focused field is tapped after the keyboard was closed.
	ShowSeq uint64
}

// Bridge is a thread-safe queue plus the shared state. The host calls it from
// its UI thread, the editor from the game loop.
type Bridge struct {
	mu    sync.Mutex
	q     []Event
	st    State
	inset int
}

// New returns an empty bridge.
func New() *Bridge { return &Bridge{} }

// Default is the bridge used by the editor and by package mobile.
var Default = New()

// PushText queues typed text. It is dropped while no field wants text, so late
// events cannot land in the next field. A newline is an Enter key.
func (b *Bridge) PushText(s string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.st.Wants {
		return
	}
	start := 0
	flush := func(end int) {
		if end > start {
			b.add(Event{Text: s[start:end]})
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' || s[i] == '\r' {
			flush(i)
			b.add(Event{Key: KeyEnter})
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	flush(len(s))
}

// PushKey queues a key; it reports false for an unknown key or when no field
// wants input.
func (b *Bridge) PushKey(k Key) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !k.Valid() || !b.st.Wants {
		return false
	}
	b.add(Event{Key: k})
	return true
}

// add appends an event; the caller holds the lock.
func (b *Bridge) add(e Event) {
	if len(b.q) < MaxQueue {
		b.q = append(b.q, e)
	}
}

// Drain returns the queued events in order and empties the queue.
func (b *Bridge) Drain() []Event {
	b.mu.Lock()
	defer b.mu.Unlock()
	q := b.q
	b.q = nil
	return q
}

// SetState publishes what the editor wants. Losing the focus drops whatever
// is still queued.
func (b *Bridge) SetState(wants, numeric bool, hint string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.st.Wants, b.st.Numeric, b.st.Hint = wants, numeric, hint
	if !wants {
		b.q = nil
		b.st.Numeric, b.st.Hint = false, ""
	}
}

// Reshow asks the host to show the keyboard again.
func (b *Bridge) Reshow() {
	b.mu.Lock()
	b.st.ShowSeq++
	b.mu.Unlock()
}

// State returns the current state.
func (b *Bridge) State() State {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.st
}

// SetInset records the height in device pixels that the keyboard covers at
// the bottom of the window (0 when hidden).
func (b *Bridge) SetInset(px int) {
	b.mu.Lock()
	b.inset = max(px, 0)
	b.mu.Unlock()
}

// Inset is the covered height in device pixels.
func (b *Bridge) Inset() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.inset
}

// Lift returns how far (in the units of the arguments) a screen of height
// screenH must move up so that a field spanning top..bottom stays visible
// above a keyboard covering inset at the bottom, leaving margin below the
// field. It never moves the field's top off the screen, and it is 0 when the
// field is already visible.
func Lift(top, bottom, screenH, inset, margin int) int {
	if inset <= 0 {
		return 0
	}
	over := bottom + margin - (screenH - inset)
	if over <= 0 {
		return 0
	}
	return max(min(over, top, inset), 0)
}
