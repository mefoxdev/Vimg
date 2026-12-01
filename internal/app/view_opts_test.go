package app

import (
	"image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mefoxdev/vimg/internal/editor"
)

func TestViewOptionsArePersistedAndValidated(t *testing.T) {
	file := filepath.Join(t.TempDir(), "vimg.json")
	s := New(Options{PrefsFile: file})
	if s.gridSize() != 1 || s.gridMajor() != 0 || s.tileOn() || s.wrapOn() {
		t.Fatal("defaults")
	}
	s.toggleTile()
	s.toggleWrap()
	s.setGrid(8, 4)
	r := New(Options{PrefsFile: file})
	if !r.tileOn() || !r.wrapOn() || r.gridSize() != 8 || r.gridMajor() != 4 {
		t.Fatalf("after restart: %+v", r.vimgPrefs)
	}
	s.vimgPrefs.GridSize, s.vimgPrefs.GridMajor = 500, -3
	s.saveVimgPrefs()
	if r := New(Options{PrefsFile: file}); r.gridSize() != maxGrid || r.gridMajor() != 0 {
		t.Fatalf("invalid values not normalized: %+v", r.vimgPrefs)
	}
	// wrapping needs tile mode
	s.vimgPrefs.Tile = false
	if s.wrapOn() {
		t.Fatal("wrap draw without tile mode")
	}
}

func TestGridLines(t *testing.T) {
	var lines, majors []int
	for i := 0; i <= 16; i++ {
		if on, maj := gridLine(i, 16, 4, 2); on {
			lines = append(lines, i)
			if maj {
				majors = append(majors, i)
			}
		}
	}
	if len(lines) != 5 || lines[1] != 4 || len(majors) != 3 || majors[1] != 8 {
		t.Fatalf("lines %v majors %v", lines, majors)
	}
	// the outer edge is a line even if the cell does not divide the size
	if on, _ := gridLine(10, 10, 4, 0); !on {
		t.Fatal("edge")
	}
	if on, _ := gridLine(3, 10, 4, 0); on {
		t.Fatal("inside a cell")
	}
	// default cell 1, no majors: every line
	if on, maj := gridLine(3, 10, 1, 0); !on || maj {
		t.Fatal("default grid")
	}
}

func TestGridDialogApplyAndRefuse(t *testing.T) {
	s := newTestApp(t)
	openNew(t, s, 16, 16)
	s.askGrid()
	if s.dlg == nil || s.dlg.kind != dlgGrid || s.dlg.w != "1" || s.dlg.h != "0" {
		t.Fatal("dialog")
	}
	s.dlg.w, s.dlg.h = "65", "0"
	if s.applyGrid() || s.dlg == nil || s.dlg.err == "" {
		t.Fatal("cell 65 must be refused and stay open")
	}
	s.dlg.w, s.dlg.h = "x", "2"
	if s.applyGrid() {
		t.Fatal("not a number")
	}
	s.dlg.w, s.dlg.h = "16", "2"
	if !s.applyGrid() || s.dlg != nil || s.gridSize() != 16 || s.gridMajor() != 2 || !s.vimg.grid {
		t.Fatal("apply")
	}
}

func TestTileWrapDrawAcrossEdges(t *testing.T) {
	p := newPad(t, 16, 16)
	v := p.v()
	v.color = pxRed
	// without tile mode a press next to the image does nothing
	p.drag(0, [2]int{18, 5}, [2]int{19, 5})
	if p.count(pxRed) != 0 {
		t.Fatal("drew outside the image")
	}
	p.s.toggleTile()
	p.drag(0, [2]int{18, 5}, [2]int{19, 5})
	if p.count(pxRed) != 0 {
		t.Fatal("tile alone must not draw on the neighbours")
	}
	p.s.toggleWrap()
	p.drag(0, [2]int{14, 5}, [2]int{18, 5})
	for _, x := range []int{14, 15, 0, 1, 2} {
		if p.px(x, 5) != pxRed {
			t.Fatalf("pixel %d not drawn", x)
		}
	}
	if p.count(pxRed) != 5 || v.ed.Hist.Len() != 1 {
		t.Fatalf("%d pixels, %d steps", p.count(pxRed), v.ed.Hist.Len())
	}
	v.ed.Undo()
	if p.count(pxRed) != 0 {
		t.Fatal("undo")
	}
	// press on the tile to the upper left: wraps to the lower right corner
	p.drag(0, [2]int{-1, -1})
	if p.px(15, 15) != pxRed || p.count(pxRed) != 1 {
		t.Fatalf("corner wrap: %d", p.count(pxRed))
	}
	// the line tool runs into the neighbour too
	v.ed.Undo()
	v.assignTool(0, toolLine)
	p.drag(0, [2]int{13, 2}, [2]int{17, 2})
	if p.px(15, 2) != pxRed || p.px(0, 2) != pxRed || p.px(1, 2) != pxRed || p.count(pxRed) != 5 {
		t.Fatalf("line: %d", p.count(pxRed))
	}
	// the selection mask still applies; shapes are not wrapped
	v.ed.Undo()
	v.sel = editor.SelectRegion(v.ed.Doc, editor.SelectRect, v.frame, v.layer, 0, 0, 3, 3)
	v.assignTool(0, toolPencil)
	p.drag(0, [2]int{1, 1}, [2]int{-2, 1})
	if p.px(14, 1) != pxClear || p.px(0, 1) != pxRed {
		t.Fatal("selection mask ignored")
	}
}

func TestTileSmokeAllLayouts(t *testing.T) {
	s := newTouchApp(t, image.Pt(360, 800), "")
	openNew(t, s, 8, 8)
	s.toggleTile()
	s.setGrid(2, 2)
	s.vimg.grid = true
	idleFrames(s, 3)
	s.askGrid()
	idleFrames(s, 2)
	if s.dlg == nil || s.dlg.kind != dlgGrid {
		t.Fatal("grid dialog")
	}
	s.closeDialog()
	s.askOpen()
	idleFrames(s, 2)
	s.closeDialog()
}

func TestOpenDialogShowsRecentFilesFirst(t *testing.T) {
	prefs := filepath.Join(t.TempDir(), "p.json")
	s := New(Options{Dir: t.TempDir(), PrefsFile: prefs})
	openNew(t, s, 8, 8)
	for _, n := range []string{"a.vimg", "b.vimg"} {
		if !saveIn(t, s, n) {
			t.Fatal("save")
		}
	}
	a, b := filepath.Join(s.dir, "a.vimg"), filepath.Join(s.dir, "b.vimg")
	s.noteRecent(filepath.Join(s.dir, "gone.vimg")) // missing: skipped
	s.askOpen()
	if got := s.dlg.recent; len(got) != 2 || got[0] != b || got[1] != a {
		t.Fatalf("recent in the dialog: %v", got)
	}
	// the list is capped at 8 and survives a restart
	for i := 0; i < 12; i++ {
		s.noteRecent(filepath.Join(s.dir, "x"+string(rune('a'+i))))
	}
	if n := len(New(Options{PrefsFile: prefs}).vimgPrefs.Recent); n != maxRecent {
		t.Fatalf("kept %d", n)
	}
}

func TestRecoveryCorruptIsDiscardedWithoutCrash(t *testing.T) {
	for name, content := range map[string]string{
		"garbage":    "{not json",
		"unknown":    `{"version":1,"dirty":true,"data":"","extra":1}`,
		"trailing":   `{"version":1,"data":""} {}`,
		"bad vimg":   `{"version":1,"dirty":true,"data":"AAAA"}`,
		"bad ver":    `{"version":9,"data":""}`,
		"empty file": ``,
	} {
		dir := t.TempDir()
		o := Options{Dir: dir, PrefsFile: filepath.Join(dir, "prefs.json")}
		file := filepath.Join(dir, autosaveName)
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		s := New(o)
		if s.recovery != nil {
			t.Fatalf("%s: offered", name)
		}
		if _, err := os.Stat(file); err == nil {
			t.Fatalf("%s: damaged copy kept", name)
		}
		if s.msg == "" {
			t.Fatalf("%s: no message", name)
		}
	}
}

func TestRecoveryOlderThanFileIsDropped(t *testing.T) {
	s, o := recoveryApp(t)
	openNew(t, s, 2, 2)
	if !saveIn(t, s, "pic.vimg") {
		t.Fatal("save")
	}
	file := filepath.Join(o.Dir, "pic.vimg")
	s.vimg.ed.Hist.Clear() // an unsaved edit
	if err := s.writeAutosave(); err != nil {
		t.Fatal(err)
	}
	// the file is older than the copy: offered
	old := time.Now().Add(-time.Hour)
	os.Chtimes(file, old, old)
	o.Path = file
	if r := New(o); r.recovery == nil {
		t.Fatal("a newer copy must be offered")
	}
	// the file is newer than the copy: dropped with a message, copy deleted
	fresh := time.Now().Add(time.Hour)
	os.Chtimes(file, fresh, fresh)
	r := New(o)
	if r.recovery != nil || !r.vimg.open() || r.vimg.path != file {
		t.Fatal("a stale copy must be dropped and the file opened")
	}
	if _, err := os.Stat(s.recoveryFile); err == nil {
		t.Fatal("stale copy kept")
	}
}

func TestAutosaveEveryMinuteAndNotBesideTheFile(t *testing.T) {
	s, o := recoveryApp(t)
	openNew(t, s, 2, 2)
	now := time.Now()
	s.autosaveTick(now)
	before, err := os.ReadFile(s.recoveryFile)
	if err != nil {
		t.Fatal(err)
	}
	s.vimg.ed.Hist.Clear()
	s.autosaveTick(now.Add(30 * time.Second))
	if mid, _ := os.ReadFile(s.recoveryFile); string(mid) != string(before) {
		t.Fatal("written before 60 s")
	}
	if filepath.Dir(s.recoveryFile) != filepath.Dir(o.PrefsFile) {
		t.Fatal("the copy belongs next to the settings")
	}
	// saving removes it, and the user's file is never the recovery target
	if !saveIn(t, s, "x.vimg") {
		t.Fatal("save")
	}
	if _, err := os.Stat(s.recoveryFile); err == nil {
		t.Fatal("copy kept after Save")
	}
}
