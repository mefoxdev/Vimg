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

// Dummy forces the package to be linked; ebitenmobile needs an exported function.
func Dummy() {}
