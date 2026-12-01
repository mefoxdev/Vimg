package app

import (
	"path/filepath"
	"strings"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vimg/internal/editor"
)

// GIMP palette (.gpl) import and export. Export writes <name>.gpl next to the
// .vimg file and never overwrites a file that is not its own (writeExportExt).
// Import appends the colors that the palette lacks.

func isGPLFile(name string) bool { return strings.EqualFold(filepath.Ext(name), ".gpl") }

// exportPaletteGPL writes the palette next to the document.
func (s *App) exportPaletteGPL() bool {
	v := &s.vimg
	if !v.open() {
		return false
	}
	v.finishStroke()
	if v.path == "" {
		s.Logf("Save the image to a file first: the palette is written next to the .vimg file.")
		return false
	}
	stem := strings.TrimSuffix(filepath.Base(v.path), filepath.Ext(v.path))
	data := editor.FormatGPL(v.ed.Doc, stem)
	out, err := s.writeExportExt(v.path, ".gpl", data)
	if err != nil {
		s.Logf("Palette export failed: %v", err)
		return false
	}
	s.Logf("Exported the palette (%d colors) to %s", len(v.ed.Doc.Palette), filepath.Base(out))
	return true
}

// askImportPalette opens the file browser for a .gpl file.
func (s *App) askImportPalette() {
	if s.dlg != nil || !s.vimg.open() {
		return
	}
	if s.filePicker() != nil {
		s.Logf("Palette import is not available with the system file picker.")
		return
	}
	s.dlg = &dialog{kind: dlgImportPalette}
	s.dlg.setDir(s.startDir())
}

// importPaletteGPL reads a .gpl file and appends its new colors to the
// palette (one undo step), up to 256 colors in all.
func (s *App) importPaletteGPL(file string) bool {
	v := &s.vimg
	if !v.open() {
		return false
	}
	v.finishStroke()
	dir, name := split(file)
	data, err := projfs.ReadFile(dir, name, editor.MaxGPLBytes)
	if err != nil {
		s.Logf("Cannot import %s: %v", name, err)
		return false
	}
	g, err := editor.ParseGPL(data)
	if err != nil {
		s.Logf("Cannot import %s: %v", name, err)
		return false
	}
	added, dup, over := v.ed.AppendColors(g.Colors)
	s.dir = dir
	msg := "Imported %s: %d colors added"
	args := []any{name, added}
	if dup > 0 {
		msg += ", %d already in the palette"
		args = append(args, dup)
	}
	if over > 0 {
		msg += ", %d skipped (the palette holds 256 colors)"
		args = append(args, over)
	}
	s.Logf(msg+".", args...)
	return true
}
