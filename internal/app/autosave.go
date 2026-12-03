package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/ui"
)

const autosaveInterval = 60 * time.Second
const autosaveName = "vimg-recovery.json"
const maxSnapshotBytes = vimg.MaxFileBytes*2 + 4096

// The snapshot is deliberately separate from both the original .vimg and the
// settings. A single atomic replacement means an interrupted write leaves the
// previous complete snapshot available.
type recoverySnapshot struct {
	Version    int    `json:"version"`
	Path       string `json:"path,omitempty"`
	URI        string `json:"uri,omitempty"`
	Name       string `json:"name,omitempty"`
	Title      string `json:"title,omitempty"`
	Suggest    string `json:"suggest,omitempty"`
	SourceHash string `json:"source_hash,omitempty"`
	Dirty      bool   `json:"dirty"`
	Data       []byte `json:"data"`
}

func hashBytes(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func hashSource(path string) string {
	dir, name := split(path)
	b, err := projfs.ReadFile(dir, name, vimg.MaxFileBytes)
	if err != nil {
		return ""
	}
	return hashBytes(b)
}

func (s *App) initRecovery() {
	if s.prefsFile == "" {
		return
	}
	path := filepath.Join(filepath.Dir(s.prefsFile), autosaveName)
	if path == s.recoveryFile {
		return
	}
	s.recoveryFile = path
	dir, name := split(path)
	b, err := projfs.ReadFile(dir, name, maxSnapshotBytes)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.Logf("Cannot read recovery snapshot: %v", err)
		return
	}
	snap, err := decodeSnapshot(b)
	if err != nil { // a damaged copy is of no use and must never block the start
		s.clearAutosave()
		s.Logf("The recovery copy was damaged and was discarded: %v", err)
		return
	}
	s.recovery = snap
}

// decodeSnapshot parses a recovery file strictly: known fields only, nothing
// after the document, version 1 and a valid .vimg inside.
func decodeSnapshot(b []byte) (*recoverySnapshot, error) {
	var snap recoverySnapshot
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&snap); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("data after the document")
	}
	if snap.Version != 1 || len(snap.Data) > vimg.MaxFileBytes {
		return nil, errors.New("unsupported version or size")
	}
	if _, err := vimg.Unmarshal(snap.Data); err != nil {
		return nil, err
	}
	return &snap, nil
}

// dropStaleRecovery forgets the offered recovery copy of file when the file is
// newer than the copy (it was changed elsewhere after the copy was made): the
// copy would only overwrite newer work. A copy of another or an unsaved image
// is always offered.
func (s *App) dropStaleRecovery(file string) {
	if s.recovery == nil || file == "" || s.recoveryFile == "" {
		return
	}
	if abs, err := filepath.Abs(file); err != nil || abs != s.recovery.Path {
		return // a copy of another image is still offered
	}
	fi, err1 := os.Stat(file)
	ri, err2 := os.Stat(s.recoveryFile)
	if err1 != nil || err2 != nil || !fi.ModTime().After(ri.ModTime()) {
		return
	}
	s.recovery = nil
	s.clearAutosave()
	s.Logf("The recovery copy is older than %s and was discarded.", filepath.Base(file))
}

func (s *App) clearAutosave() {
	if s.recoveryFile != "" {
		err := os.Remove(s.recoveryFile)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			s.Logf("Cannot remove recovery snapshot: %v", err)
		}
	}
}

// autosaveTick runs on the game thread, so marshaling cannot race an edit or
// capture half an in-progress stroke. The stroke remains open for its undo
// command; saving a copy never calls MarkSaved.
func (s *App) autosaveTick(now time.Time) {
	if !s.lastAutosave.IsZero() && now.Sub(s.lastAutosave) < autosaveInterval {
		return
	}
	s.lastAutosave = now
	if err := s.writeAutosave(); err != nil {
		s.Logf("Recovery snapshot not saved: %v", err)
	}
}

func (s *App) writeAutosave() error {
	v := &s.vimg
	if s.recoveryFile == "" || !v.open() || v.pending != nil {
		return nil
	}
	activeStroke := v.drag != nil && v.drag.stroke != nil
	if !v.dirty() && !activeStroke && (v.path != "" || v.uri != "") {
		s.clearAutosave()
		return nil
	}
	data, err := vimg.Marshal(v.ed.Doc)
	if err != nil {
		return err
	}
	if len(data) > vimg.MaxFileBytes {
		return fmt.Errorf("document exceeds recovery size limit")
	}
	snap := recoverySnapshot{Version: 1, Path: v.path, URI: v.uri, Name: v.uriName,
		Title: v.title, Suggest: v.suggest, SourceHash: v.sourceHash, Dirty: v.dirty() || activeStroke, Data: data}
	b, err := json.Marshal(snap)
	if err != nil {
		return err
	}
	if len(b) > maxSnapshotBytes {
		return fmt.Errorf("recovery snapshot exceeds size limit")
	}
	dir, name := split(s.recoveryFile)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return projfs.WriteFile(dir, name, b)
}

func (s *App) answerRecovery(recoverDoc bool) {
	snap := s.recovery
	if snap == nil {
		return
	}
	s.recovery = nil
	if recoverDoc {
		d, err := vimg.Unmarshal(snap.Data)
		if err != nil {
			s.Logf("Cannot recover document: %v", err)
			s.recovery = snap
			return
		}
		old := s.vimg
		s.vimg = newVimgState(snap.Path, snap.Title, d, &old)
		v := &s.vimg
		v.uri, v.uriName, v.suggest, v.sourceHash = snap.URI, snap.Name, snap.Suggest, snap.SourceHash
		// SAF has no synchronous read/version check. Keep its display name but
		// require Save As rather than risking an overwrite of a newer URI.
		if v.uri != "" {
			v.title, v.uri, v.suggest = v.uriName, "", ""
			s.Logf("Recovered %s. Use Save As to avoid overwriting the original document.", v.name())
		} else if v.path != "" && (v.sourceHash == "" || hashSource(v.path) != v.sourceHash) {
			v.title, v.path = filepath.Base(v.path), ""
			s.Logf("Original changed or is unavailable. Recovered a separate image; use Save As.")
		} else {
			s.Logf("Recovered %s. Save to keep the recovered changes.", v.name())
		}
		if snap.Dirty {
			v.ed.Hist.Clear()
		}
		s.lastAutosave = time.Time{}
		return
	}
	s.clearAutosave()
	if s.startPath != "" && !s.vimg.open() {
		s.openFile(s.startPath)
	}
	s.startPath = ""
}

// drawRecovery is a standalone modal drawn instead of the editor. No canvas,
// picker, or shortcuts receive input until an explicit choice is made.
func (s *App) drawRecovery(win image.Rectangle) {
	u := s.ui
	body, _ := s.pageHead(win, "Recover unsaved image?", "")
	pad, y := 16, body.Min.Y+20
	snap := s.recovery
	name := snap.Name
	if name == "" {
		name = filepath.Base(snap.Path)
	}
	if name == "." || name == "" {
		name = snap.Title
	}
	if name == "" {
		name = "untitled"
	}
	u.Text(image.Rect(pad, y, body.Max.X-pad, y+ui.LineHeight),
		u.FitText("A recovery snapshot of "+name+" was found.", float64(body.Dx()-2*pad)), u.Theme.Text)
	y += ui.LineHeight + 12
	u.Text(image.Rect(pad, y, body.Max.X-pad, y+ui.LineHeight),
		u.FitText("Recover it, or discard the snapshot?", float64(body.Dx()-2*pad)), u.Theme.TextDim)
	y += ui.LineHeight + 20
	h := dlgBtnH()
	discard, recover := confirmButtons(image.Rect(pad, y, body.Max.X-pad, y+h))
	if u.Button(recover, "Recover", true) {
		s.answerRecovery(true)
		return
	}
	if u.Button(discard, "Discard", true) {
		s.answerRecovery(false)
	}
}
