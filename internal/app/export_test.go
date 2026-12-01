package app

import (
	"bytes"
	"image"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/export"
	"github.com/mefoxdev/vimg/internal/layout"
)

// exportDoc makes and saves hero.vimg: 4×4, three frames, the animation "walk".
func exportDoc(t *testing.T, s *App) *vimgState {
	t.Helper()
	v := openNew(t, s, 4, 4)
	v.ed.AddFrame(1)
	v.ed.AddFrame(2)
	v.ed.Doc.Anims = []vimg.Anim{{Name: "walk", DurationMs: 80, Frames: []int{2, 1, 0}}}
	if err := v.ed.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if !saveIn(t, s, "hero.vimg") {
		t.Fatal("save")
	}
	return v
}

func readFile(t *testing.T, s *App, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestExportGIFWithSidecarNames(t *testing.T) {
	s := newTestApp(t)
	exportDoc(t, s)
	s.vimgPrefs.Export = exportPrefs{Format: "gif", Scale: 3, Anim: "walk", Sidecar: true}
	if !s.exportVimgPNG() {
		t.Fatalf("export: %q", s.msg)
	}
	g, err := gif.DecodeAll(bytes.NewReader(readFile(t, s, "hero.gif")))
	if err != nil || len(g.Image) != 3 || g.Delay[0] != 8 || g.Config.Width != 12 {
		t.Fatalf("gif: %v", err)
	}
	js := readFile(t, s, "hero.json")
	if !strings.Contains(string(js), `"image": "hero.gif"`) || !strings.Contains(string(js), `"walk"`) {
		t.Fatalf("sidecar %s", js)
	}
	if !strings.Contains(s.msg, "hero.gif and hero.json") {
		t.Fatalf("status %q", s.msg)
	}
	// a second export in the session replaces only its own files
	if !s.exportVimgPNG() {
		t.Fatal("again")
	}
	if _, err := os.Stat(filepath.Join(s.dir, "hero2.gif")); err == nil {
		t.Fatal("own file must be replaced, not duplicated")
	}
	// APNG is a .png: a foreign hero.png stays, the export goes to hero2.png
	if err := os.WriteFile(filepath.Join(s.dir, "hero.png"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.vimgPrefs.Export.Format = "apng"
	if !s.exportVimgPNG() {
		t.Fatal(s.msg)
	}
	if string(readFile(t, s, "hero.png")) != "mine" {
		t.Fatal("a foreign file was overwritten")
	}
	frames, plays, err := export.DecodeAPNG(readFile(t, s, "hero2.png"))
	if err != nil || len(frames) != 3 || plays != 0 || frames[0].Delay != 80 || frames[0].Image.Bounds().Dx() != 12 {
		t.Fatalf("apng: %v", err)
	}
}

func TestExportForeignSidecarKept(t *testing.T) {
	s := newTestApp(t)
	openNew(t, s, 2, 2)
	if !saveIn(t, s, "pic.vimg") {
		t.Fatal("save")
	}
	if err := os.WriteFile(filepath.Join(s.dir, "pic.json"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.vimgPrefs.Export = exportPrefs{Format: "sheet", Sidecar: true}
	if !s.exportVimgPNG() {
		t.Fatal(s.msg)
	}
	if string(readFile(t, s, "pic.json")) != "mine" {
		t.Fatal("foreign json overwritten")
	}
	if js := readFile(t, s, "pic2.json"); !strings.Contains(string(js), `"image": "pic.png"`) {
		t.Fatalf("%s", js)
	}
}

func TestExportGridSheetAndLimitError(t *testing.T) {
	s := newTestApp(t)
	exportDoc(t, s)
	s.vimgPrefs.Export = exportPrefs{Format: "sheet", Scale: 2, Cols: 2, Pad: 3}
	if !s.exportVimgPNG() {
		t.Fatal(s.msg)
	}
	img, err := png.Decode(bytes.NewReader(readFile(t, s, "hero.png")))
	if err != nil || img.Bounds() != image.Rect(0, 0, 19, 19) { // 2 cells of 8 and 3 px between, 2 rows
		t.Fatalf("%v %v", err, img.Bounds())
	}
	// over the limits: a clear error, nothing is written
	s2 := newTestApp(t)
	openNew(t, s2, 1024, 1024)
	saveIn(t, s2, "big.vimg")
	s2.vimgPrefs.Export = exportPrefs{Format: "png", Scale: 16}
	if s2.exportVimgPNG() || !strings.Contains(s2.msg, "Export failed") || !strings.Contains(s2.msg, "8192") {
		t.Fatalf("status %q", s2.msg)
	}
	if _, err := os.Stat(filepath.Join(s2.dir, "big.png")); err == nil {
		t.Fatal("nothing must be written")
	}
}

func TestExportPrefsValidatedAndPersisted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "vimg.json")
	bad := `{"export":{"format":"bmp","scale":99,"columns":-3,"padding":500,"animation":"x","sidecar":true}}`
	if err := os.WriteFile(file, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(Options{PrefsFile: file})
	e := s.vimgPrefs.Export
	if e.Format != "png" || e.Scale != 1 || e.Cols != 0 || e.Pad != 0 || !e.Sidecar || e.Anim != "x" {
		t.Fatalf("loaded %+v", e)
	}
	// valid values survive a restart
	s.vimgPrefs.Export = exportPrefs{Format: "apng", Scale: 4, Cols: 3, Pad: 2, Anim: "walk"}
	s.saveVimgPrefs()
	r := New(Options{PrefsFile: file})
	if r.vimgPrefs.Export != s.vimgPrefs.Export {
		t.Fatalf("after restart %+v", r.vimgPrefs.Export)
	}
	// an unknown animation falls back to all frames, with a note
	d, _ := vimg.New(2, 2)
	o, note := exportPrefs{Format: "gif", Anim: "gone"}.options(d)
	if o.Anim != -1 || !strings.Contains(note, "gone") {
		t.Fatalf("%v %q", o, note)
	}
	// the default is PNG x1
	o, _ = exportPrefs{}.options(d)
	if o.Format != export.PNG || o.Scale != 1 || o.Anim != -1 {
		t.Fatalf("default %+v", o)
	}
}

// The dialog changes the options, Export remembers them and writes the file;
// Ctrl+E (exportVimgPNG) then repeats them.
func TestExportDialogCommit(t *testing.T) {
	s := newTestApp(t)
	exportDoc(t, s)
	s.askExport()
	if s.dlg == nil || s.dlg.kind != dlgExport {
		t.Fatal("dialog not open")
	}
	s.dlg.exp = exportPrefs{Format: "gif", Scale: 2, Anim: "walk", Sidecar: true}
	s.commitExport()
	if s.dlg != nil {
		t.Fatal("dialog must close")
	}
	if s.vimgPrefs.Export.Format != "gif" || s.vimgPrefs.Export.Scale != 2 {
		t.Fatalf("not remembered: %+v", s.vimgPrefs.Export)
	}
	if len(readFile(t, s, "hero.gif")) == 0 || len(readFile(t, s, "hero.json")) == 0 {
		t.Fatal("files")
	}
	// an impossible choice keeps the dialog open and writes nothing
	big := newTestApp(t)
	openNew(t, big, 1024, 1024)
	saveIn(t, big, "big.vimg")
	big.askExport()
	big.dlg.exp = exportPrefs{Format: "png", Scale: 16}
	big.commitExport()
	if big.dlg == nil || !strings.Contains(big.msg, "Export failed") {
		t.Fatalf("dialog %v, status %q", big.dlg, big.msg)
	}
	if big.vimgPrefs.Export.Scale != 0 {
		t.Fatal("an impossible choice must not be remembered")
	}
}

func TestExportDialogDrawsEverywhere(t *testing.T) {
	for _, sz := range []image.Point{{360, 800}, {800, 360}, {1280, 800}, {320, 320}} {
		for _, touch := range []bool{false, true} {
			s := newUIApp(t, sz)
			s.pref, s.touchMode = layout.Auto, touch
			setMetrics(touch)
			openNew(t, s, 16, 16)
			s.vimg.ed.Doc.Anims = []vimg.Anim{{Name: "a", DurationMs: 50, Frames: []int{0}}}
			for _, f := range []string{"png", "sheet", "gif", "apng"} {
				s.dlg = nil
				s.askExport()
				s.dlg.exp.Format = f
				s.dlg.exp.Scale = 16
				idleFrames(s, 2)
				if s.dlg == nil {
					t.Fatalf("%v %v %s: closed by itself", sz, touch, f)
				}
			}
			setMetrics(false)
		}
	}
}
