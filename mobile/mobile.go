// Package mobile is the entry point for ebitenmobile (Android, iOS).
//
// ebitenmobile requires an exported function in the bound package and the game
// to be registered from init. The host app calls SetFilesDir before the
// Ebitengine view starts, with a folder inside its storage; the file dialogs
// start there. SetOpenPath may name a file to open at the start.
package mobile

import (
	"github.com/hajimehoshi/ebiten/v2/mobile"

	"github.com/mefoxdev/vimg/internal/app"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/softkb"
)

var game *app.App

func init() {
	// The app is created on first use so that SetFilesDir can run first; the
	// game object itself is registered at once because ebitenmobile needs it.
	game = app.New(app.Options{Dir: ".", Touch: true, Layout: layout.Auto}).Attach()
	mobile.SetGame(game)
}

// SetFilesDir tells Vimg which folder holds the user's images (on Android:
// getExternalFilesDir or getFilesDir()).
func SetFilesDir(dir string) {
	game.SetDir(dir)
}

// OpenFile opens a .vimg or .png file by path (for example one the host app
// copied from a content URI into its own folder).
func OpenFile(path string) {
	game.OpenFile(path)
}

// On-screen keyboard bridge. The host polls WantsText (a text field has the
// focus), shows its keyboard and forwards what is typed with PushText and
// PushKey; SetKeyboardInset tells how much of the bottom of the window the
// keyboard covers so that the editor lifts the field above it.

// WantsText reports whether a text field has the focus and needs a keyboard.
func WantsText() bool { return softkb.Default.State().Wants }

// TextNumeric reports whether the focused field takes only numbers.
func TextNumeric() bool { return softkb.Default.State().Numeric }

// TextHint is the id of the focused field (for the host's use, e.g. the IME
// action label); empty when no field has the focus.
func TextHint() string { return softkb.Default.State().Hint }

// ShowSeq changes each time the editor wants the keyboard (re)shown, for
// instance when the focused field is tapped after the keyboard was closed
// with the Back button.
func ShowSeq() int { return int(softkb.Default.State().ShowSeq) }

// PushText types text into the focused field.
func PushText(s string) { softkb.Default.PushText(s) }

// PushKey sends an editing key: 1 Backspace, 2 Delete, 3 Enter, 4 Left,
// 5 Right, 6 Home, 7 End, 8 Escape. It reports false for an unknown key or
// when no field has the focus.
func PushKey(code int) bool { return softkb.Default.PushKey(softkb.Key(code)) }

// SetKeyboardInset reports the height in device pixels that the keyboard
// covers at the bottom of the window; 0 when it is hidden.
func SetKeyboardInset(px int) { softkb.Default.SetInset(px) }

// Export bridge. On Android the exported PNG is published to the shared
// gallery (Pictures/Vimg) by the host app; the app folder with the .vimg files
// is not reachable from file managers.

// Exporter is implemented by the host app. ExportPNG stores the PNG and returns
// the place to show to the user ("Pictures/Vimg/sprite.png"); "permission:" if
// it asked for the storage permission and wrote nothing yet (the answer comes
// with ExportPermission); "error:<message>" on failure.
type Exporter interface {
	ExportPNG(name string, data []byte) string
}

// SetExporter installs the host's exporter (before the view starts).
func SetExporter(e Exporter) {
	if e == nil {
		game.SetExporter(nil)
		return
	}
	game.SetExporter(e)
}

// ExportPermission reports the user's answer to the storage permission the
// host requested for an export (Android 7-9). A grant repeats the export.
func ExportPermission(granted bool) { game.ExportPermission(granted) }

// Dummy forces the package to be linked; ebitenmobile needs an exported function.
func Dummy() {}
