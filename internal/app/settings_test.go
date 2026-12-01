package app

import (
	"path/filepath"
	"testing"

	"github.com/mefoxdev/vimg/internal/layout"
)

// The icon style and the layout chosen in Settings survive a restart; an
// unknown style falls back to the classic icons.
func TestSettingsArePersisted(t *testing.T) {
	file := filepath.Join(t.TempDir(), "vimg.json")
	s := New(Options{PrefsFile: file})
	if s.iconStyle() != iconClassic {
		t.Fatal("default icon style is classic")
	}
	s.setIconStyle(iconPixel32)
	s.setLayout(layout.ForceVertical)
	r := New(Options{PrefsFile: file})
	if r.iconStyle() != iconPixel32 || r.pref != layout.ForceVertical {
		t.Fatalf("after restart: %v, %v", r.iconStyle(), r.pref)
	}
	if parseIconStyle("nope") != iconClassic {
		t.Fatal("unknown style")
	}
}

// Every icon of every style decodes and has the size of its set.
func TestIconSetsAreComplete(t *testing.T) {
	for st, want := range map[iconStyle]int{iconClassic: 16, iconPixel16: 16, iconPixel32: 32} {
		for i := vimgIcon(0); i < numVimgIcons; i++ {
			m := iconBitmap(st, i)
			if m == nil {
				t.Fatalf("style %d icon %d", st, i)
			}
			if b := m.Bounds(); b.Dx() != want || b.Dy() != want {
				t.Fatalf("style %d icon %d is %v, want %d", st, i, b.Size(), want)
			}
		}
	}
}
