package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mefoxdev/vide-formats/vimg"
)

func recoveryApp(t *testing.T) (*App, Options) {
	t.Helper()
	dir := t.TempDir()
	o := Options{Dir: dir, PrefsFile: filepath.Join(dir, "prefs.json")}
	return New(o), o
}

func TestAutosaveRecoverUnsavedAndDiscard(t *testing.T) {
	s, o := recoveryApp(t)
	openNew(t, s, 2, 2)
	// A new unsaved image is recoverable even before the first edit.
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	next := New(o)
	if next.recovery == nil || next.vimg.open() {
		t.Fatal("missing explicit choice")
	}
	next.answerRecovery(true)
	if next.vimg.path != "" || next.vimg.uri != "" || next.vimg.ed.Doc.W != 2 {
		t.Fatal("unsaved identity or pixels lost")
	}
	if next.vimg.dirty() {
		t.Fatal("clean untitled document should stay clean")
	}
	if next.recovery != nil {
		t.Fatal("prompt still open")
	}
	third := New(o)
	if third.recovery == nil {
		t.Fatal("recovered image should remain protected until saved/discarded")
	}
	third.answerRecovery(false)
	if New(o).recovery != nil {
		t.Fatal("discard did not clear snapshot")
	}
}

func TestAutosaveFileIdentityAndExternalChange(t *testing.T) {
	s, o := recoveryApp(t)
	openNew(t, s, 2, 2)
	if !saveIn(t, s, "image.vimg") {
		t.Fatal("save")
	}
	s.vimg.ed.Hist.Clear() // simulate a document edit
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	next := New(o)
	next.answerRecovery(true)
	if next.vimg.path != s.vimg.path || !next.vimg.dirty() {
		t.Fatal("path/dirty state not recovered")
	}
	if !next.saveVimg() {
		t.Fatal("save recovered document")
	}
	if New(o).recovery != nil {
		t.Fatal("successful save left stale snapshot")
	}

	s.vimg.ed.Hist.Clear()
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	d, _ := vimg.New(3, 3)
	b, _ := vimg.Marshal(d)
	if err := os.WriteFile(s.vimg.path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	next = New(o)
	next.answerRecovery(true)
	if next.vimg.path != "" || next.vimg.ed.Doc.W != 2 || !next.vimg.dirty() {
		t.Fatal("newer source must stay untouched and recovered content detached")
	}
}

func TestAutosaveURIAndImportedPNG(t *testing.T) {
	s, o := recoveryApp(t)
	openNew(t, s, 2, 2)
	s.vimg.uri, s.vimg.uriName = "content://provider/42", "source.vimg"
	s.vimg.ed.Hist.Clear()
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	next := New(o)
	next.answerRecovery(true)
	if next.vimg.uri != "" || next.vimg.name() != "source.vimg" {
		t.Fatal("URI recovery should preserve name but require Save As")
	}
	next.clearAutosave()
	s.vimg = newVimgState("", "import.vimg", s.vimg.ed.Doc, &s.vimg)
	s.vimg.suggest = filepath.Join(o.Dir, "import.vimg")
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	next = New(o)
	next.answerRecovery(true)
	if next.vimg.name() != "import.vimg" || next.vimg.suggest != s.vimg.suggest {
		t.Fatal("PNG import name/suggest lost")
	}
}

func TestAutosaveFailuresAndInterval(t *testing.T) {
	s, _ := recoveryApp(t)
	openNew(t, s, 2, 2)
	now := time.Now()
	s.autosaveTick(now)
	path := s.recoveryFile
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s.autosaveTick(now.Add(time.Second))
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("saved before interval")
	}
	// An unwritable recovery target must not alter the previous snapshot.
	s.recoveryFile = filepath.Join(filepath.Dir(path), "missing", "nope")
	if err := os.MkdirAll(s.recoveryFile, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.writeAutosave(); err == nil {
		t.Fatal("expected write error")
	}
	after, _ = os.ReadFile(path)
	if string(after) != string(before) {
		t.Fatal("failed write destroyed previous snapshot")
	}
}

func TestRecoveryBlocksOtherOpensAndClose(t *testing.T) {
	s, o := recoveryApp(t)
	openNew(t, s, 2, 2)
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	d, _ := vimg.New(3, 3)
	b, _ := vimg.Marshal(d)
	file := filepath.Join(o.Dir, "other.vimg")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	o.Path = file
	next := New(o)
	if next.vimg.open() || next.openFile(file) {
		t.Fatal("startup path replaced recovery before explicit choice")
	}
	next.requestClose()
	if next.quit {
		t.Fatal("close dismissed recovery without choice")
	}
	next.answerRecovery(false)
	if !next.vimg.open() || next.vimg.ed.Doc.W != 3 {
		t.Fatal("discard did not open requested startup file")
	}
}

func TestAutosaveActiveStrokeDoesNotCommitHistory(t *testing.T) {
	p := newPad(t, 16, 16)
	p.s.prefsFile = filepath.Join(p.s.dir, "prefs.json")
	p.s.initRecovery()
	if !p.s.saveTo(filepath.Join(p.s.dir, "stroke.vimg")) {
		t.Fatal("save")
	}
	p.v().color = pxRed
	p.v().assignTool(0, toolLine)
	p.frame(p.at(0, 0), []int{0}, nil)
	p.frame(p.at(5, 0), nil, nil)
	if p.v().drag == nil || p.v().drag.stroke == nil {
		t.Fatal("expected active stroke")
	}
	if err := p.s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	if p.v().drag == nil || p.v().drag.stroke == nil || p.v().dirty() {
		t.Fatal("autosave committed the stroke or changed the saved flag")
	}
	next := New(Options{Dir: p.s.dir, PrefsFile: p.s.prefsFile})
	if next.recovery == nil || !next.recovery.Dirty {
		t.Fatal("active stroke was not captured as unsaved")
	}
}
