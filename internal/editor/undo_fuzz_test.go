package editor

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

var (
	fuzzSeeds = flag.Int("undoseeds", 30, "number of random sessions of TestUndoRandom")
	fuzzSeed0 = flag.Int64("undoseed0", 1, "first seed of TestUndoRandom")
	fuzzSteps = flag.Int("undosteps", 120, "operations per session")
)

// snap is the full observable state of a document.
func snap(t testing.TB, d *vimg.Doc) []byte {
	t.Helper()
	b, err := vimg.Marshal(d)
	if err != nil {
		t.Fatalf("document does not marshal: %v", err)
	}
	return b
}

// session runs one random sequence of editor operations with Undo and Redo and
// checks the invariants after each step.
type session struct {
	t     testing.TB
	r     *rand.Rand
	e     *Editor
	snaps [][]byte // snaps[i]: state after i recorded steps (index 0 = initial)
	cur   int
	log   []string
	sel   *Selection
	// hostile: Undo/Redo are also called while a stroke is open (the UI never
	// does; the editor must still not corrupt the document).
	hostile bool
	stroke  *Stroke
}

func (s *session) fail(format string, args ...any) {
	s.t.Helper()
	n := len(s.log)
	from := max(0, n-25)
	s.t.Fatalf("%s\nlast operations:\n  %s", fmt.Sprintf(format, args...), joinLines(s.log[from:]))
}

func joinLines(l []string) string {
	var b bytes.Buffer
	for i, x := range l {
		if i > 0 {
			b.WriteString("\n  ")
		}
		b.WriteString(x)
	}
	return b.String()
}

func (s *session) check(what string) {
	s.t.Helper()
	if err := s.e.Doc.Validate(); err != nil {
		s.fail("%s: invalid document: %v", what, err)
	}
}

// pushed reports whether the history recorded a step since n.
func (s *session) record(before uint64) {
	s.t.Helper()
	if s.hostile {
		return
	}
	if s.e.Hist.next != before {
		s.snaps = append(s.snaps[:s.cur+1], snap(s.t, s.e.Doc))
		s.cur++
	} else if !bytes.Equal(snap(s.t, s.e.Doc), s.snaps[s.cur]) && s.stroke == nil {
		s.fail("an operation changed the document without a history step")
	}
}

func (s *session) f(n int) int { return s.r.Intn(n) }

func (s *session) frameIdx() int { return s.f(len(s.e.Doc.Frames)+1) - 0 } // may be out of range on purpose
func (s *session) layerIdx(fr int) int {
	n := 1
	if fr >= 0 && fr < len(s.e.Doc.Frames) {
		n = len(s.e.Doc.Frames[fr].Layers)
	}
	return s.f(n + 1)
}
func (s *session) palIdx() int { return s.f(len(s.e.Doc.Palette) + 1) }

func (s *session) randColor() (c [4]uint8) {
	for i := range c {
		c[i] = uint8(s.f(4) * 85)
	}
	return
}

var nameSet = []string{"a", "b", "c", "Layer 1", "x y"}

func (s *session) step() {
	t, e := s.t, s.e
	t.Helper()
	d := e.Doc
	fr := s.f(len(d.Frames) + 1)
	if s.r.Intn(8) != 0 {
		fr = s.f(len(d.Frames))
	}
	ly := s.f(len(d.Frames[min(fr, len(d.Frames)-1)].Layers) + 1)
	if s.r.Intn(8) != 0 && fr < len(d.Frames) {
		ly = s.f(len(d.Frames[fr].Layers))
	}
	op := s.f(34)
	before := e.Hist.next
	desc := fmt.Sprintf("op %d fr=%d ly=%d", op, fr, ly)
	if s.stroke != nil && op < 26 {
		// finish the open stroke first (unless hostile mode wants it open)
		if !s.hostile || s.r.Intn(3) == 0 {
			if s.r.Intn(2) == 0 {
				s.stroke.Commit()
				s.log = append(s.log, "stroke.Commit")
			} else {
				s.stroke.Cancel()
				s.log = append(s.log, "stroke.Cancel")
			}
			s.stroke = nil
			s.record(before)
			s.check("stroke end")
			before = e.Hist.next
		} else {
			return
		}
	}
	switch op {
	case 0:
		e.AddLayer(fr, s.f(len(d.Frames[min(fr, len(d.Frames)-1)].Layers)+2)-0, nameSet[s.f(len(nameSet))])
	case 1:
		e.DeleteLayer(fr, ly)
	case 2:
		e.RenameLayer(fr, ly, nameSet[s.f(len(nameSet))])
	case 3:
		e.SetLayerVisible(fr, ly, s.f(2) == 0)
	case 4:
		e.SetLayerOpacity(fr, ly, s.f(300)-20)
	case 5:
		e.MoveLayer(fr, ly, s.f(5))
	case 6:
		e.AddFrame(s.f(len(d.Frames) + 2))
	case 7:
		e.DuplicateFrame(fr)
	case 8, 9:
		e.DeleteFrame(fr)
	case 10:
		e.RenameFrame(fr, nameSet[s.f(len(nameSet))])
	case 11:
		c := s.randColor()
		e.AddColor(nrgba(c[0], c[1], c[2], c[3]))
	case 12:
		c := s.randColor()
		e.SetColor(s.palIdx(), nrgba(c[0], c[1], c[2], c[3]))
	case 13, 14:
		e.RemoveColor(s.palIdx())
	case 15:
		fs := make([]int, 1+s.f(4))
		for i := range fs {
			fs[i] = s.f(len(d.Frames) + 1)
		}
		e.AddAnim(vimg.Anim{Name: nameSet[s.f(len(nameSet))], DurationMs: 100, Frames: fs})
	case 16:
		fs := make([]int, 1+s.f(4))
		for i := range fs {
			fs[i] = s.f(len(d.Frames))
		}
		e.UpdateAnim(s.f(len(d.Anims)+1), vimg.Anim{Name: nameSet[s.f(len(nameSet))], DurationMs: 50 + s.f(100), Frames: fs})
	case 17:
		e.RemoveAnim(s.f(len(d.Anims) + 1))
	case 18:
		e.Clear(fr, ly)
	case 19:
		e.FlipH(fr, ly)
	case 20:
		e.FlipV(fr, ly)
	case 21:
		e.Rotate90(fr, ly, s.f(2) == 0)
	case 22:
		e.Shift(fr, ly, s.f(7)-3, s.f(7)-3)
	case 23:
		s.selectRandom(fr, ly)
	case 24:
		if s.sel != nil {
			dx, dy := s.f(7)-3, s.f(7)-3
			m, _ := e.MoveSelection(s.sel, dx, dy)
			s.sel = m
		}
	case 25:
		if s.sel != nil && s.f(3) == 0 {
			e.Crop(s.sel)
			s.sel = nil
		}
	case 26, 27, 28:
		s.strokeOps(fr, ly)
	case 29, 30, 31:
		if s.stroke != nil && !s.hostile {
			s.fail("internal: stroke open")
		}
		s.log = append(s.log, "Undo")
		e.Undo()
		s.moveCur(-1)
		s.sel = nil
		desc = "undo"
		before = e.Hist.next
	case 32, 33:
		s.log = append(s.log, "Redo")
		e.Redo()
		s.moveCur(+1)
		s.sel = nil
		desc = "redo"
	}
	if op < 26 || op >= 26 {
		s.log = append(s.log, desc)
	}
	if s.stroke == nil {
		s.record(before)
	}
	s.check(desc)
}

// moveCur follows Undo/Redo in the expected-state list and checks the result.
func (s *session) moveCur(dir int) {
	s.t.Helper()
	h := s.e.Hist
	// the history may have forgotten steps (limits); figure out what happened
	// from the document: it must equal the expected neighbor state, or stay.
	if s.hostile {
		return // an open stroke makes the state unpredictable: only Validate
	}
	want := s.cur
	if dir < 0 && s.cur > 0 && h.Len() >= 0 {
		want = s.cur - 1
	} else if dir > 0 && s.cur+1 < len(s.snaps) {
		want = s.cur + 1
	}
	got := snap(s.t, s.e.Doc)
	if bytes.Equal(got, s.snaps[want]) {
		s.cur = want
		return
	}
	if bytes.Equal(got, s.snaps[s.cur]) { // nothing to undo/redo (limits)
		return
	}
	s.fail("after %v the document differs from the expected state %d (was %d)", map[int]string{-1: "undo", 1: "redo"}[dir], want, s.cur)
}

func (s *session) selectRandom(fr, ly int) {
	d := s.e.Doc
	x0, y0, x1, y1 := s.f(d.W), s.f(d.H), s.f(d.W), s.f(d.H)
	switch s.f(4) {
	case 0:
		s.sel = SelectRegion(d, SelectKind(s.f(2)), fr, ly, x0, y0, x1, y1)
	case 1:
		s.sel = SelectWand(d, fr, ly, x0, y0)
	case 2:
		s.sel = SelectColor(d, fr, ly, x0, y0)
	case 3:
		s.sel = nil
	}
}

func (s *session) strokeOps(fr, ly int) {
	if s.stroke != nil {
		return
	}
	e := s.e
	d := e.Doc
	var sel *Selection
	if s.f(3) == 0 {
		sel = s.sel
	}
	st, err := e.BeginStroke(fr, ly, sel)
	if err != nil {
		return
	}
	c := s.f(len(d.Palette) + 1)
	n := 1 + s.f(4)
	for i := 0; i < n; i++ {
		x0, y0, x1, y1 := s.f(d.W+2)-1, s.f(d.H+2)-1, s.f(d.W+2)-1, s.f(d.H+2)-1
		switch s.f(7) {
		case 0:
			st.Set(x0, y0, c)
		case 1:
			st.Line(x0, y0, x1, y1, c)
		case 2:
			st.Shape(ShapeRect, s.f(2) == 0, x0, y0, x1, y1, c)
		case 3:
			st.Shape(ShapeEllipse, s.f(2) == 0, x0, y0, x1, y1, c)
		case 4:
			st.Fill(x0, y0, c)
		case 5:
			if i, err := st.EraseIndex(); err == nil {
				st.Set(x0, y0, i)
			}
		case 6:
			st.Reset()
		}
	}
	s.log = append(s.log, fmt.Sprintf("stroke fr=%d ly=%d changed=%d", fr, ly, st.Changed()))
	if s.hostile && s.f(2) == 0 {
		s.stroke = st
		return
	}
	if s.f(4) == 0 {
		st.Cancel()
		if !s.hostile && !bytes.Equal(snap(s.t, d), s.snaps[s.cur]) {
			s.fail("Cancel did not restore the document")
		}
		return
	}
	st.Commit()
}

func (s *session) finish() {
	t, e := s.t, s.e
	t.Helper()
	if s.stroke != nil {
		s.stroke.Cancel()
		s.stroke = nil
	}
	if s.hostile {
		for e.Hist.CanUndo() {
			e.Undo()
			s.check("final undo")
		}
		return
	}
	// undo everything: the document must go through the recorded states
	for e.Hist.CanUndo() {
		e.Undo()
		s.check("final undo")
		if s.cur > 0 {
			s.cur--
		}
		if !bytes.Equal(snap(t, e.Doc), s.snaps[s.cur]) {
			// the history may have been trimmed or had redo; resync by search
			found := false
			for i, sn := range s.snaps {
				if bytes.Equal(sn, snap(t, e.Doc)) {
					s.cur, found = i, true
					break
				}
			}
			if !found {
				s.fail("undo reached a state that was never recorded")
			}
		}
	}
	for e.Hist.CanRedo() {
		e.Redo()
		s.check("final redo")
	}
}

func runSession(t testing.TB, seed int64, steps int, hostile bool, limits bool) {
	t.Helper()
	r := rand.New(rand.NewSource(seed))
	w, h := 1+r.Intn(6), 1+r.Intn(6)
	d, err := vimg.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	e := NewEditor(d)
	if limits {
		e.Hist.Steps = 2 + r.Intn(10)
		e.Hist.Cap = 100 + r.Intn(2000)
	}
	s := &session{t: t, r: r, e: e, hostile: hostile}
	s.snaps = [][]byte{snap(t, d)}
	s.log = append(s.log, fmt.Sprintf("seed=%d %dx%d", seed, w, h))
	for i := 0; i < steps; i++ {
		s.step()
	}
	s.finish()
}

// TestUndoRandom runs random editor operations with Undo/Redo and checks the
// document invariants after every step. -undoseeds N / -undosteps N scale it.
func TestUndoRandom(t *testing.T) {
	n := *fuzzSeeds
	if testing.Short() {
		n = min(n, 40)
	}
	for i := 0; i < n; i++ {
		seed := *fuzzSeed0 + int64(i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) { runSession(t, seed, *fuzzSteps, false, false) })
	}
}

// TestUndoRandomLimits is the same with a tiny history, so steps are forgotten.
func TestUndoRandomLimits(t *testing.T) {
	n := *fuzzSeeds
	if testing.Short() {
		n = min(n, 40)
	}
	for i := 0; i < n; i++ {
		seed := *fuzzSeed0 + int64(i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) { runSession(t, seed, *fuzzSteps, false, true) })
	}
}

// TestUndoRandomOpenStroke calls Undo and Redo while a stroke is open (the UI
// cancels the stroke first, but the editor must stay consistent anyway).
func TestUndoRandomOpenStroke(t *testing.T) {
	n := min(*fuzzSeeds, 200)
	for i := 0; i < n; i++ {
		seed := *fuzzSeed0 + int64(i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) { runSession(t, seed, *fuzzSteps, true, false) })
	}
}
