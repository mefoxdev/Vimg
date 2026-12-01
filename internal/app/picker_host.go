package app

import (
	"path/filepath"
	"strings"

	"github.com/mefoxdev/vide-formats/vimg"
)

// FilePicker is implemented by the host app (Android) to open and save
// documents through the system file picker (Storage Access Framework). The
// documents have no local path: they are identified by an opaque URI string.
//
// PickOpen, PickRead and PickCreate only start a request and return at once;
// the answer arrives later from any thread through App.PickerResult with the
// same request ID, and Update applies it, so the game thread never waits for
// the user. Write is synchronous (like Exporter.ExportPNG).
type FilePicker interface {
	// PickOpen shows the system "open document" screen; the host reads the
	// chosen file (at most maxBytes) and reports its URI, name and contents.
	PickOpen(requestID int, maxBytes int)
	// PickRead reads the document of a URI chosen earlier (a recent file).
	PickRead(requestID int, uri string, maxBytes int)
	// PickCreate shows the system "create document" screen with a default
	// name; the answer carries the URI and name, no data.
	PickCreate(requestID int, name string)
	// Write replaces the contents of the document. It returns "" on success
	// or "error:<message>".
	Write(uri string, data []byte) string
	// CanRead reports whether the app still has access to the document.
	CanRead(uri string) bool
}

type pickKind int

const (
	pickOpenKind pickKind = iota
	pickReadKind
	pickCreateKind
)

// pickWait is the one request that is waiting for the host.
type pickWait struct {
	id    int
	kind  pickKind
	uri   string // for a read: the recent file
	after func() // for a create: runs once the image is saved
}

type pickResult struct {
	id        int
	uri, name string
	data      []byte
	err       string
}

// SetFilePicker makes Open and Save As go through the system picker. nil
// restores the built-in file browser. It may be called from any goroutine.
func (s *App) SetFilePicker(p FilePicker) {
	s.hostMu.Lock()
	s.picker = p
	s.hostMu.Unlock()
}

func (s *App) filePicker() FilePicker {
	s.hostMu.Lock()
	defer s.hostMu.Unlock()
	return s.picker
}

// PickerResult is the host's answer to a request. An empty uri with an empty
// errMsg means the user cancelled. It may be called from any goroutine.
func (s *App) PickerResult(requestID int, uri, name string, data []byte, errMsg string) {
	s.hostMu.Lock()
	s.pickQueue = append(s.pickQueue, pickResult{requestID, uri, name, data, errMsg})
	s.hostMu.Unlock()
}

// startPick registers a request; false if another one is still open.
func (s *App) startPick(kind pickKind, uri string, after func()) (int, bool) {
	if s.pickWait != nil {
		s.Logf("The file picker is already open.")
		return 0, false
	}
	s.pickSeq++
	s.pickWait = &pickWait{id: s.pickSeq, kind: kind, uri: uri, after: after}
	return s.pickSeq, true
}

func (s *App) pickOpenDoc(p FilePicker) {
	if id, ok := s.startPick(pickOpenKind, "", nil); ok {
		p.PickOpen(id, max(vimg.MaxFileBytes, maxPNGBytes))
	}
}

func (s *App) pickReadDoc(p FilePicker, uri string) {
	if id, ok := s.startPick(pickReadKind, uri, nil); ok {
		p.PickRead(id, uri, max(vimg.MaxFileBytes, maxPNGBytes))
	}
}

// saveAsName is the name Save As offers.
func (s *App) saveAsName() string {
	name := s.vimg.name()
	if sg := s.vimg.suggest; sg != "" {
		name = filepath.Base(sg)
	}
	if !isVimgFile(name) {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + vimg.Ext
	}
	if name == "untitled"+vimg.Ext {
		name = "sprite" + vimg.Ext
	}
	return name
}

func (s *App) pickCreateDoc(p FilePicker, after func()) {
	if id, ok := s.startPick(pickCreateKind, "", after); ok {
		p.PickCreate(id, s.saveAsName())
	}
}

// pollPicker applies the answers of the host (called from Update).
func (s *App) pollPicker() {
	s.hostMu.Lock()
	q := s.pickQueue
	s.pickQueue = nil
	s.hostMu.Unlock()
	for _, r := range q {
		w := s.pickWait
		if w == nil || w.id != r.id {
			continue // stale
		}
		s.pickWait = nil
		s.applyPick(w, r)
	}
}

func (s *App) applyPick(w *pickWait, r pickResult) {
	if r.err != "" {
		what := "open"
		if w.kind == pickCreateKind {
			what = "save"
		}
		s.Logf("Cannot %s the document: %s", what, strings.TrimPrefix(r.err, unavailablePrefix))
		if w.kind == pickReadKind && strings.HasPrefix(r.err, unavailablePrefix) {
			s.forgetRecentDoc(w.uri)
		}
		return
	}
	if r.uri == "" {
		if w.kind == pickCreateKind {
			s.Logf("Save cancelled.")
		}
		return
	}
	if w.kind == pickCreateKind {
		s.finishCreate(w, r)
		return
	}
	s.openDoc(r.uri, r.name, r.data)
}

// unavailablePrefix marks a read error that means "the access is gone".
const unavailablePrefix = "unavailable: "

// openDoc opens the contents of a document of the system picker.
func (s *App) openDoc(uri, name string, data []byte) {
	if s.recovery != nil {
		s.Logf("Choose Recover or Discard before opening another image.")
		return
	}
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	limit := vimg.MaxFileBytes
	switch {
	case isVimgFile(name):
	case isPNGFile(name):
		limit = maxPNGBytes
	default:
		s.Logf("Cannot open %s: only %s files and PNG images can be opened.", name, vimg.Ext)
		return
	}
	if len(data) > limit {
		s.Logf("Cannot open %s: the file is too big (%d MB, at most %d MB).", name, len(data)>>20, limit>>20)
		return
	}
	var d *vimg.Doc
	var err error
	if isPNGFile(name) {
		d, err = docFromPNG(data)
	} else {
		d, err = vimg.Unmarshal(data)
	}
	if err != nil {
		s.Logf("Cannot open %s: %v", name, err)
		return
	}
	s.vimgGuard("opening "+name, func() {
		s.clearAutosave()
		old := s.vimg
		if isPNGFile(name) {
			s.vimg = newVimgState("", strings.TrimSuffix(name, filepath.Ext(name))+vimg.Ext, d, &old)
			s.Logf("Imported %s (the PNG is not modified; Save asks for the .vimg name)", name)
		} else {
			s.vimg = newVimgState("", "", d, &old)
			s.vimg.uri, s.vimg.uriName = uri, name
			s.noteRecentDoc(uri, name)
			s.Logf("Opened %s", name)
		}
		s.vimg.focus = true
	})
}

// finishCreate writes the image into the document the user just created.
func (s *App) finishCreate(w *pickWait, r pickResult) {
	v := &s.vimg
	if !v.open() {
		return
	}
	name := r.name
	if name == "" {
		name = s.saveAsName()
	}
	if !s.writeDoc(r.uri, name) {
		return
	}
	if w.after != nil {
		w.after()
	}
}

// writeDoc writes the open image into the document uri and makes that
// document its source.
func (s *App) writeDoc(uri, name string) bool {
	p := s.filePicker()
	v := &s.vimg
	if p == nil {
		return false
	}
	data, err := vimg.Marshal(v.ed.Doc)
	if err != nil {
		s.Logf("Cannot save %s: %v", name, err)
		return false
	}
	if res := p.Write(uri, data); res != "" {
		s.Logf("Save failed: %s", strings.TrimSpace(strings.TrimPrefix(res, exportErrorPrefix)))
		return false
	}
	v.uri, v.uriName, v.path, v.suggest = uri, name, "", ""
	v.ed.Hist.MarkSaved()
	s.clearAutosave()
	s.noteRecentDoc(uri, name)
	s.Logf("Saved %s (%d KB)", name, (len(data)+1023)/1024)
	return true
}

// saveDoc saves the image to where it came from. asking is true when a Save
// As started instead (no file yet, or the document cannot be written); after
// runs when that Save As succeeds.
func (s *App) saveDoc(after func()) (saved, asking bool) {
	v := &s.vimg
	if !v.open() {
		return false, false
	}
	v.finishStroke()
	switch {
	case v.uri != "":
		if s.writeDoc(v.uri, v.uriName) {
			return true, false
		}
		s.Logf("Cannot write %s: choose where to save it.", v.uriName)
		s.askSaveAs(after)
		return false, s.dlg != nil || s.pickWait != nil
	case v.path == "":
		s.askSaveAs(after)
		return false, s.dlg != nil || s.pickWait != nil
	}
	if v.sourceHash != "" && hashSource(v.path) != v.sourceHash {
		s.Logf("Original changed or is unavailable; use Save As to avoid overwriting it.")
		s.askSaveAs(after)
		return false, s.dlg != nil || s.pickWait != nil
	}
	return s.saveTo(v.path), false
}

// ---- recent documents ----

// recentDoc is a document of the system picker kept in the recent list.
type recentDoc struct {
	URI  string `json:"uri"`
	Name string `json:"name"`
}

func (s *App) noteRecentDoc(uri, name string) {
	if uri == "" || len(uri) > 1000 {
		return
	}
	list := []recentDoc{{uri, name}}
	for _, d := range s.vimgPrefs.RecentDocs {
		if d.URI != uri && len(list) < maxRecent {
			list = append(list, d)
		}
	}
	s.vimgPrefs.RecentDocs = list
	s.recent = nil
	s.saveVimgPrefs()
}

func (s *App) forgetRecentDoc(uri string) {
	var list []recentDoc
	for _, d := range s.vimgPrefs.RecentDocs {
		if d.URI != uri {
			list = append(list, d)
		}
	}
	s.vimgPrefs.RecentDocs = list
	s.recent = nil
	s.saveVimgPrefs()
}

// recentItem is a row of the start page: a file or a document.
type recentItem struct {
	label string
	path  string
	uri   string
}

func (s *App) recentItems() []recentItem {
	var out []recentItem
	if p := s.filePicker(); p != nil {
		for _, d := range append([]recentDoc(nil), s.vimgPrefs.RecentDocs...) {
			if p.CanRead(d.URI) {
				out = append(out, recentItem{label: d.Name, uri: d.URI})
			} else {
				s.forgetRecentDoc(d.URI) // the access was lost
			}
		}
	}
	for _, f := range s.recentFiles() {
		out = append(out, recentItem{label: filepath.Base(f), path: f})
	}
	return out
}

// openRecent opens a row of the start page.
func (s *App) openRecent(it recentItem) {
	if it.uri == "" {
		s.openFile(it.path)
		return
	}
	if p := s.filePicker(); p != nil {
		if !p.CanRead(it.uri) {
			s.forgetRecentDoc(it.uri)
			s.Logf("No access to %s any more: open it again with Open.", it.label)
			return
		}
		s.pickReadDoc(p, it.uri)
	}
}
