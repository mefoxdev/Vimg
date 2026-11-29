package app

import "strings"

// Exporter is implemented by the host app (Android) to publish an exported PNG
// where the user can find it (the shared gallery), instead of next to the
// .vimg file, which on Android is in an app folder that file managers cannot
// reach.
//
// ExportPNG returns:
//   - the human-readable place the file was published to ("Pictures/Vimg/sprite.png"),
//   - "permission:" when the host has asked the user for the storage
//     permission and nothing was written yet; the host later reports the answer
//     with ExportPermission,
//   - "error:<message>" when the export failed.
type Exporter interface {
	ExportPNG(name string, data []byte) string
}

const (
	exportPermissionPrefix = "permission:"
	exportErrorPrefix      = "error:"
)

// SetExporter makes exports go through the host app. nil restores writing next
// to the document. It may be called from any goroutine.
func (s *App) SetExporter(e Exporter) {
	s.hostMu.Lock()
	s.host = e
	s.hostMu.Unlock()
}

func (s *App) exporter() Exporter {
	s.hostMu.Lock()
	defer s.hostMu.Unlock()
	return s.host
}

// ExportPermission reports the user's answer to the storage permission request
// of the host. It may be called from any goroutine; the export is repeated
// (or the refusal shown) on the next frame.
func (s *App) ExportPermission(granted bool) {
	s.hostMu.Lock()
	s.permResult = -1
	if granted {
		s.permResult = 1
	}
	s.hostMu.Unlock()
}

// exportViaHost hands the PNG to the host and shows where it went.
func (s *App) exportViaHost(h Exporter, name, what string, data []byte) bool {
	res := h.ExportPNG(name, data)
	switch {
	case strings.HasPrefix(res, exportPermissionPrefix):
		s.exportWait = true
		s.Logf("Storage permission is needed to export: allow it (the export repeats by itself).")
		return false
	case strings.HasPrefix(res, exportErrorPrefix):
		s.Logf("Export failed: %s", strings.TrimSpace(strings.TrimPrefix(res, exportErrorPrefix)))
		return false
	case res == "":
		s.Logf("Export failed: the host returned nothing.")
		return false
	}
	s.exportWait = false
	s.Logf("Exported %s (%s) to %s", s.vimg.name(), what, res)
	return true
}

// pollExportPermission applies the answer of a permission request: the export
// that waited is repeated after a grant; a refusal is reported.
func (s *App) pollExportPermission() {
	s.hostMu.Lock()
	r := s.permResult
	s.permResult = 0
	s.hostMu.Unlock()
	if r == 0 || !s.exportWait {
		return
	}
	s.exportWait = false
	if r < 0 {
		s.Logf("No storage permission: the PNG was not exported. Allow it in the system settings and press Export again.")
		return
	}
	if s.vimg.open() {
		s.exportVimgPNG()
	}
}
