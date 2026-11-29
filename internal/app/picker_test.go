package app

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

// fakePicker is a host-side file picker for the tests. Requests are recorded;
// the test answers them with App.PickerResult.
type fakePicker struct {
	opens, reads, creates []int
	readURIs              []string
	createNames           []string
	maxBytes              int
	written               map[string][]byte
	writeErr              string
	denied                map[string]bool
}

func newFakePicker() *fakePicker {
	return &fakePicker{written: map[string][]byte{}, denied: map[string]bool{}}
}

func (f *fakePicker) PickOpen(id, max int) { f.opens = append(f.opens, id); f.maxBytes = max }
func (f *fakePicker) PickRead(id int, uri string, max int) {
	f.reads = append(f.reads, id)
	f.readURIs = append(f.readURIs, uri)
}
func (f *fakePicker) PickCreate(id int, name string) {
	f.creates = append(f.creates, id)
	f.createNames = append(f.createNames, name)
}
func (f *fakePicker) Write(uri string, data []byte) string {
	if f.writeErr != "" {
		return f.writeErr
	}
	f.written[uri] = append([]byte(nil), data...)
	return ""
}
func (f *fakePicker) CanRead(uri string) bool { return !f.denied[uri] }

func pickerApp(t *testing.T) (*App, *fakePicker) {
	t.Helper()
	s := newTestApp(t)
	f := newFakePicker()
	s.SetFilePicker(f)
	return s, f
}

func vimgBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	d, err := vimg.New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	b, err := vimg.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// answerOpen runs Open and the host's answer.
func answerOpen(s *App, f *fakePicker, uri, name string, data []byte, errMsg string) {
	s.askOpen()
	s.PickerResult(f.opens[len(f.opens)-1], uri, name, data, errMsg)
	s.pollPicker()
}

func TestPickerOpenVimgFromURI(t *testing.T) {
	s, f := pickerApp(t)
	s.askOpen()
	if s.dlg != nil || len(f.opens) != 1 || f.maxBytes < vimg.MaxFileBytes {
		t.Fatalf("Open must call the picker, not the browser: dlg %v opens %v max %d", s.dlg, f.opens, f.maxBytes)
	}
	s.askOpen() // a second request while one is open is refused
	if len(f.opens) != 1 {
		t.Fatal("second request")
	}
	s.PickerResult(f.opens[0], "content://x/1", "hero.vimg", vimgBytes(t, 5, 6), "")
	if s.vimg.open() {
		t.Fatal("the answer must be applied by Update, not by the host thread")
	}
	s.pollPicker()
	v := &s.vimg
	if !v.open() || v.uri != "content://x/1" || v.path != "" || v.name() != "hero.vimg" || v.ed.Doc.W != 5 || v.dirty() {
		t.Fatalf("opened: %+v", v.uri)
	}
	if got := s.vimgPrefs.RecentDocs; len(got) != 1 || got[0].URI != "content://x/1" || got[0].Name != "hero.vimg" {
		t.Fatalf("recent %v", got)
	}
}

func TestPickerSaveGoesToSameURI(t *testing.T) {
	s, f := pickerApp(t)
	answerOpen(s, f, "content://x/1", "hero.vimg", vimgBytes(t, 4, 4), "")
	if s.vimg.uri == "" {
		t.Fatal("not opened")
	}
	s2 := dirtyPad(t)
	s2.s.SetFilePicker(f)
	s2.v().uri, s2.v().uriName = "content://x/2", "a.vimg"
	if !s2.s.saveVimg() || s2.v().dirty() {
		t.Fatal("save to uri")
	}
	b, ok := f.written["content://x/2"]
	if !ok || len(f.creates) != 0 || s2.v().path != "" {
		t.Fatalf("written %v creates %v", ok, f.creates)
	}
	if _, err := vimg.Unmarshal(b); err != nil {
		t.Fatal(err)
	}
}

func TestPickerSaveFailureFallsBackToSaveAs(t *testing.T) {
	f := newFakePicker()
	p := dirtyPad(t)
	s := p.s
	s.SetFilePicker(f)
	p.v().uri, p.v().uriName = "content://ro/1", "ro.vimg"
	f.writeErr = "error:read-only provider"
	if s.saveVimg() {
		t.Fatal("must fail")
	}
	if len(f.creates) != 1 || f.createNames[0] != "ro.vimg" || !p.v().dirty() {
		t.Fatalf("Save As expected: %v %v", f.creates, f.createNames)
	}
	f.writeErr = ""
	s.PickerResult(f.creates[0], "content://new/1", "copy.vimg", nil, "")
	s.pollPicker()
	if p.v().uri != "content://new/1" || p.v().name() != "copy.vimg" || p.v().dirty() || f.written["content://new/1"] == nil {
		t.Fatalf("Save As: %q dirty %v", p.v().uri, p.v().dirty())
	}
}

func TestPickerFirstSaveAndSaveAs(t *testing.T) {
	s, f := pickerApp(t)
	openNew(t, s, 4, 4)
	if s.saveVimg() || s.dlg != nil || len(f.creates) != 1 || f.createNames[0] != "sprite.vimg" {
		t.Fatalf("first save must use the create screen: %v %v", f.creates, f.createNames)
	}
	// cancelled: nothing written, still no source
	s.PickerResult(f.creates[0], "", "", nil, "")
	s.pollPicker()
	if s.vimg.uri != "" || len(f.written) != 0 || s.pickWait != nil {
		t.Fatal("cancel")
	}
	s.askSaveAs(nil)
	s.PickerResult(f.creates[1], "content://n/1", "mine.vimg", nil, "")
	s.pollPicker()
	if s.vimg.uri != "content://n/1" || f.written["content://n/1"] == nil {
		t.Fatal("create")
	}
	// Save As again: the same flow, new uri
	s.askSaveAs(nil)
	if f.createNames[2] != "mine.vimg" {
		t.Fatalf("default name %q", f.createNames[2])
	}
	// a stale answer is ignored
	s.PickerResult(999, "content://zzz", "z.vimg", nil, "")
	s.pollPicker()
	if s.vimg.uri != "content://n/1" {
		t.Fatal("stale answer applied")
	}
}

func TestPickerOpenCancelAndErrors(t *testing.T) {
	s, f := pickerApp(t)
	answerOpen(s, f, "", "", nil, "")
	if s.vimg.open() || s.pickWait != nil {
		t.Fatal("cancel opened something")
	}
	answerOpen(s, f, "", "", nil, "cannot read: boom")
	if s.vimg.open() || !strings.Contains(s.msg, "boom") {
		t.Fatalf("read error: %q", s.msg)
	}
	answerOpen(s, f, "content://x/9", "notes.txt", []byte("hi"), "")
	if s.vimg.open() || !strings.Contains(s.msg, "notes.txt") || !strings.Contains(s.msg, ".vimg") {
		t.Fatalf("wrong extension: %q", s.msg)
	}
	answerOpen(s, f, "content://x/8", "big.vimg", make([]byte, vimg.MaxFileBytes+1), "")
	if s.vimg.open() || !strings.Contains(s.msg, "too big") {
		t.Fatalf("too big: %q", s.msg)
	}
	answerOpen(s, f, "content://x/7", "bad.vimg", []byte("garbage"), "")
	if s.vimg.open() || !strings.Contains(s.msg, "bad.vimg") {
		t.Fatalf("bad data: %q", s.msg)
	}
	if len(s.vimgPrefs.RecentDocs) != 0 {
		t.Fatal("failed opens must not be remembered")
	}
}

func TestPickerImportPNG(t *testing.T) {
	s, f := pickerApp(t)
	var buf bytes.Buffer
	png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 3, 2)))
	answerOpen(s, f, "content://x/p", "pic.png", buf.Bytes(), "")
	v := &s.vimg
	if !v.open() || v.uri != "" || v.name() != "pic.vimg" || v.ed.Doc.W != 3 {
		t.Fatalf("png import: %q", v.name())
	}
	s.saveVimg()
	if len(f.creates) != 1 || f.createNames[0] != "pic.vimg" {
		t.Fatalf("Save of an import must ask for a name: %v", f.createNames)
	}
}

func TestPickerDirtyQuestion(t *testing.T) {
	f := newFakePicker()
	p := dirtyPad(t)
	s := p.s
	s.SetFilePicker(f)
	oldDoc := p.v().ed.Doc
	answerOpen(s, f, "content://x/1", "other.vimg", vimgBytes(t, 3, 3), "")
	if s.vimg.pending == nil || s.vimg.ed.Doc != oldDoc {
		t.Fatal("must ask before replacing a modified image")
	}
	s.vimgAnswer('c')
	if s.vimg.ed.Doc != oldDoc || !s.vimg.dirty() {
		t.Fatal("cancel")
	}
	answerOpen(s, f, "content://x/1", "other.vimg", vimgBytes(t, 3, 3), "")
	s.vimgAnswer('d')
	if s.vimg.ed.Doc.W != 3 || s.vimg.uri != "content://x/1" {
		t.Fatal("discard")
	}
	// Save in the question for an untitled image goes through the create
	// screen and the switch follows
	p2 := dirtyPad(t)
	s = p2.s
	s.SetFilePicker(f)
	answerOpen(s, f, "content://x/5", "o.vimg", vimgBytes(t, 2, 2), "")
	s.vimgAnswer('s')
	if len(f.creates) == 0 || s.vimg.ed.Doc.W == 2 {
		t.Fatal("the switch must wait for the Save As")
	}
	s.PickerResult(f.creates[len(f.creates)-1], "content://n/5", "saved.vimg", nil, "")
	s.pollPicker()
	if f.written["content://n/5"] == nil || s.vimg.uri != "content://x/5" || s.vimg.ed.Doc.W != 2 {
		t.Fatalf("after Save As the switch must run: %q", s.vimg.uri)
	}
}

func TestPickerRecentDocs(t *testing.T) {
	s, f := pickerApp(t)
	s.noteRecentDoc("content://a", "a.vimg")
	s.noteRecentDoc("content://b", "b.vimg")
	items := s.recentItems()
	if len(items) != 2 || items[0].uri != "content://b" {
		t.Fatalf("items %v", items)
	}
	// access lost: removed from the list and from the settings
	f.denied["content://b"] = true
	if items = s.recentItems(); len(items) != 1 || len(s.vimgPrefs.RecentDocs) != 1 {
		t.Fatalf("lost access: %v", items)
	}
	s.openRecent(items[0])
	if len(f.reads) != 1 || f.readURIs[0] != "content://a" {
		t.Fatalf("reads %v", f.readURIs)
	}
	// the host finds the access gone while reading
	s.PickerResult(f.reads[0], "", "", nil, "unavailable: permission denied")
	s.pollPicker()
	if len(s.vimgPrefs.RecentDocs) != 0 {
		t.Fatal("must forget the document")
	}
	// a good read opens it
	s.noteRecentDoc("content://c", "c.vimg")
	s.openRecent(recentItem{label: "c.vimg", uri: "content://c"})
	s.PickerResult(f.reads[1], "content://c", "c.vimg", vimgBytes(t, 2, 3), "")
	s.pollPicker()
	if s.vimg.uri != "content://c" || s.vimg.ed.Doc.H != 3 {
		t.Fatal("recent open")
	}
}

func TestNoPickerKeepsBrowser(t *testing.T) {
	s := newTestApp(t)
	s.askOpen()
	if s.dlg == nil || s.dlg.kind != dlgOpen {
		t.Fatal("desktop must keep the built-in browser")
	}
}
