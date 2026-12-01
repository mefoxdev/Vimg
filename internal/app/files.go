package app

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vide-formats/vimg"
)

// This file: opening, saving, exporting, creating and importing documents on
// the file system (through projfs: atomic writes, no symbolic links), and the
// Save / Discard / Cancel question that guards every switch away from a
// modified image.

// maxPNGBytes limits the PNG files that are imported.
const maxPNGBytes = 16 << 20

// split turns a file path into the folder and the name that projfs wants.
func split(file string) (dir, name string) {
	file = filepath.Clean(file)
	return filepath.Dir(file), filepath.Base(file)
}

// isVimgFile reports whether the file name has the .vimg extension.
func isVimgFile(name string) bool { return strings.EqualFold(filepath.Ext(name), vimg.Ext) }

func isPNGFile(name string) bool { return strings.EqualFold(filepath.Ext(name), ".png") }

// readVimg loads a document.
func readVimg(file string) (*vimg.Doc, error) {
	d, _, err := readVimgWithHash(file)
	return d, err
}

func readVimgWithHash(file string) (*vimg.Doc, string, error) {
	if !isVimgFile(file) {
		return nil, "", fmt.Errorf("%q is not a %s file", file, vimg.Ext)
	}
	dir, name := split(file)
	data, err := projfs.ReadFile(dir, name, vimg.MaxFileBytes)
	if err != nil {
		return nil, "", err
	}
	d, err := vimg.Unmarshal(data)
	return d, hashBytes(data), err
}

// readPNG decodes a PNG file into a document (one frame, one layer).
func readPNG(file string) (*vimg.Doc, error) {
	dir, name := split(file)
	data, err := projfs.ReadFile(dir, name, maxPNGBytes)
	if err != nil {
		return nil, err
	}
	return docFromPNG(data)
}

// docFromPNG decodes PNG data into a document. The size is checked before the
// pixels are decoded.
func docFromPNG(data []byte) (*vimg.Doc, error) {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > vimg.MaxSide || cfg.Height > vimg.MaxSide || cfg.Width*cfg.Height > vimg.MaxPixels {
		return nil, fmt.Errorf("the PNG is %d×%d: at most %d per side and %d pixels are supported", cfg.Width, cfg.Height, vimg.MaxSide, vimg.MaxPixels)
	}
	if len(data) > maxPNGBytes {
		return nil, fmt.Errorf("the PNG is too big (%d MB)", len(data)>>20)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return vimg.FromImage(img)
}

// vimgGuard runs a switch that would replace the open image. If the image has
// unsaved changes nothing is saved or dropped silently: the app asks (Save /
// Discard / Cancel) and runs the action after the answer. It reports whether
// the action ran at once.
func (s *App) vimgGuard(what string, run func()) bool {
	v := &s.vimg
	v.finishStroke() // an open stroke is part of the image
	if !v.dirty() || v.force {
		run()
		return true
	}
	v.pending = &vimgPending{what: what, run: run}
	s.Logf("%s has unsaved changes: choose Save, Discard or Cancel before %s.", v.name(), what)
	return false
}

// vimgAnswer resolves the pending question: 's' save, 'd' discard, anything
// else cancel.
func (s *App) vimgAnswer(choice rune) {
	v := &s.vimg
	p := v.pending
	if p == nil {
		return
	}
	v.pending = nil
	switch choice {
	case 's':
		saved, asking := s.saveDoc(func() {
			s.vimg.force = true
			p.run()
			s.vimg.force = false
		})
		if asking {
			return // an untitled image needs a name first; the switch follows the Save As
		}
		if !saved {
			s.Logf("Not %s: the open image could not be saved.", p.what)
			return
		}
	case 'd':
	default:
		return
	}
	v.force = true
	p.run()
	s.vimg.force = false
}

// name is what the title shows for the open image.
func (v *vimgState) name() string {
	switch {
	case v.uri != "":
		return v.uriName
	case v.path != "":
		return filepath.Base(v.path)
	case v.title != "":
		return v.title
	}
	return "untitled"
}

// openFile opens a .vimg document (or imports a PNG as a new image). If the
// open image has unsaved changes the user is asked first. It reports whether
// the file was opened at once.
func (s *App) openFile(file string) bool {
	if s.recovery != nil {
		s.Logf("Choose Recover or Discard before opening another image.")
		return false
	}
	if isPNGFile(file) {
		err := s.importPNG(file)
		if err != nil {
			s.Logf("Cannot import %s: %v", file, err)
		}
		return err == nil
	}
	return s.openVimg(file)
}

func (s *App) openVimg(file string) bool {
	v := &s.vimg
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	if v.open() && v.path == file {
		return true
	}
	d, sourceHash, err := readVimgWithHash(file)
	if err != nil {
		s.Logf("Cannot open %s: %v", file, err)
		return false
	}
	return s.vimgGuard("opening "+filepath.Base(file), func() {
		s.clearAutosave()
		old := s.vimg
		s.vimg = newVimgState(file, "", d, &old)
		s.vimg.sourceHash = sourceHash
		s.vimg.focus = true
		s.dir = filepath.Dir(file)
		s.noteRecent(file)
	})
}

// newImage makes a new, empty image of w×h pixels. It is not written until the
// user saves it.
func (s *App) newImage(w, h int) error {
	if w < 1 || h < 1 || w > vimg.MaxSide || h > vimg.MaxSide || w*h > vimg.MaxPixels {
		return fmt.Errorf("the size must be 1..%d per side and at most %d pixels in all", vimg.MaxSide, vimg.MaxPixels)
	}
	d, err := vimg.New(w, h)
	if err != nil {
		return err
	}
	if s.vimg.dirty() && !s.vimg.force {
		s.vimgGuard("creating a new image", func() {
			if err := s.newImage(w, h); err != nil {
				s.Logf("Cannot create the image: %v", err)
			}
		})
		return nil
	}
	old := s.vimg
	s.clearAutosave()
	s.vimg = newVimgState("", "untitled", d, &old)
	s.vimg.focus = true
	s.Logf("New image %d×%d (not saved yet)", w, h)
	return nil
}

// importPNG makes a new image (one layer, one frame) from a PNG file. The PNG
// itself is never modified; the image gets the name of the PNG with .vimg when
// it is saved.
func (s *App) importPNG(file string) error {
	if s.vimg.dirty() && !s.vimg.force {
		s.vimgGuard("importing "+filepath.Base(file), func() {
			if err := s.importPNG(file); err != nil {
				s.Logf("Cannot import %s: %v", file, err)
			}
		})
		return nil
	}
	d, err := readPNG(file)
	if err != nil {
		return err
	}
	old := s.vimg
	s.clearAutosave()
	s.vimg = newVimgState("", strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))+vimg.Ext, d, &old)
	s.vimg.focus = true
	s.vimg.suggest = strings.TrimSuffix(file, filepath.Ext(file)) + vimg.Ext
	s.dir = filepath.Dir(file)
	s.Logf("Imported %s (the PNG is not modified; Save asks for the .vimg name)", filepath.Base(file))
	return nil
}

// saveVimg writes the document atomically. An image that has no file yet asks
// for a name first (the Save As dialog) and reports false: the caller must not
// treat it as saved.
func (s *App) saveVimg() bool {
	v := &s.vimg
	if !v.open() {
		return false
	}
	v.finishStroke() // what is on the canvas is what gets saved
	saved, _ := s.saveDoc(nil)
	return saved
}

// saveTo writes the document to file and makes it the image's file.
func (s *App) saveTo(file string) bool {
	v := &s.vimg
	if !isVimgFile(file) {
		file += vimg.Ext
	}
	data, err := vimg.Marshal(v.ed.Doc)
	if err != nil {
		s.Logf("Cannot save %s: %v", filepath.Base(file), err)
		return false
	}
	dir, name := split(file)
	if err := projfs.WriteFile(dir, name, data); err != nil {
		s.Logf("Save failed: %v", err)
		return false
	}
	if abs, err := filepath.Abs(file); err == nil {
		file = abs
	}
	v.path, v.suggest, v.uri, v.uriName = file, "", "", ""
	v.sourceHash = hashBytes(data)
	s.dir = filepath.Dir(file)
	v.ed.Hist.MarkSaved()
	s.clearAutosave()
	s.noteRecent(file)
	s.Logf("Saved %s (%d KB)", name, (len(data)+1023)/1024)
	return true
}

// writeExportExt writes an export next to the document (".png", ".gif",
// ".json", ".gpl"). A file the user already has is never overwritten: the
// first export goes to <name><ext> if that name is free, otherwise to
// <name>2<ext>, <name>3<ext>, ... (exclusive create). Later exports of the
// same document in this session overwrite the file that export made, and only
// that one (remembered per document and extension).
func (s *App) writeExportExt(file, ext string, data []byte) (string, error) {
	if s.vimgOut == nil {
		s.vimgOut = map[string]string{}
	}
	key := file
	if ext != ".png" {
		key = file + "\x00" + ext
	}
	dir, name := split(file)
	if out, ok := s.vimgOut[key]; ok {
		return out, projfs.WriteFile(dir, filepath.Base(out), data)
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	for i := 1; i < 1000; i++ {
		out := stem + ext
		if i > 1 {
			out = fmt.Sprintf("%s%d%s", stem, i, ext)
		}
		err := projfs.CreateNew(dir, out, data)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		s.vimgOut[key] = filepath.Join(dir, out)
		return s.vimgOut[key], nil
	}
	return "", fmt.Errorf("too many %s files with this name", ext)
}
