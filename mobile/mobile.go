// Package mobile is the entry point for ebitenmobile (Android, iOS).
//
// ebitenmobile requires an exported function in the bound package and the game
// to be registered from init. The host app calls SetFilesDir before the
// Ebitengine view starts, with a folder inside its storage; the file dialogs
// start there. SetFilePicker installs the system file picker (Open, Save As).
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
// is not reachable from file managers. (.vimg documents use the file picker below.)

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

// FilePicker is implemented by the host app: Open and Save As go through the
// system file picker (Storage Access Framework). The PickOpen, PickRead and
// PickCreate calls only start a request; the answer is reported later, from
// any thread, with PickerResult. Write replaces a document's contents and
// returns "" or "error:<message>". CanRead tells whether the app still has
// access to a document.
type FilePicker interface {
	PickOpen(requestID int, maxBytes int)
	PickRead(requestID int, uri string, maxBytes int)
	PickCreate(requestID int, name string)
	Write(uri string, data []byte) string
	CanRead(uri string) bool
}

// SetFilePicker installs the host's file picker (before the view starts).
func SetFilePicker(p FilePicker) {
	if p == nil {
		game.SetFilePicker(nil)
		return
	}
	game.SetFilePicker(p)
}

// PickerResult reports the answer to a picker request. Open and read: the
// document's uri, display name and contents. Create: uri and name, no data.
// A user who cancelled gives an empty uri and an empty errMsg; a failure
// gives errMsg (a message starting with "unavailable: " means that the access
// to a recent document is gone).
func PickerResult(requestID int, uri, name string, data []byte, errMsg string) {
	game.PickerResult(requestID, uri, name, data, errMsg)
}

// Dummy forces the package to be linked; ebitenmobile needs an exported function.
func Dummy() {}
