package app

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/mefoxdev/vide-formats/projfs"
	"github.com/mefoxdev/vimg/internal/editor"
)

// PrefsPath is the settings file in the user's config folder ("" if there is none).
func PrefsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "vimg", "vimg.json")
}

// loadVimgPrefs reads the Vimg settings; a missing or broken file means the
// defaults.
func loadVimgPrefs(path string) vimgPrefs {
	p := vimgPrefs{Brush: editor.Brush{Size: 1}}
	if path == "" {
		return p
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 64<<10 || json.Unmarshal(data, &p) != nil {
		return vimgPrefs{}
	}
	p.Export = p.Export.normalized() // loaded values are validated
	p.Brush = p.Brush.Normalized()
	p.GridSize = min(max(p.GridSize, 1), maxGrid)
	p.GridMajor = min(max(p.GridMajor, 0), maxGrid)
	return p
}

func saveVimgPrefsTo(path string, p vimgPrefs) error {
	if path == "" {
		return os.ErrNotExist
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return projfs.WriteFile(dir, filepath.Base(path), data)
}

func (s *App) saveVimgPrefs() {
	if s.prefsFile == "" { // tests do not touch the user's settings
		return
	}
	if err := saveVimgPrefsTo(s.prefsFile, s.vimgPrefs); err != nil {
		s.Logf("Settings not saved: %v", err)
	}
}
