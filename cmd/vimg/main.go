// Command vimg is the Vimg pixel-art editor (desktop).
//
//	vimg [-layout auto|horizontal|vertical|combined] [-touch] [-scale N] [-window WxH] [file.vimg | file.png]
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"runtime/debug"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vimg/internal/app"
	"github.com/mefoxdev/vimg/internal/layout"
)

// version is set by the build scripts (-X main.version=...).
var version = "dev"

func main() {
	pref := flag.String("layout", "", "layout: auto, horizontal, vertical or combined (default: by window size)")
	touch := flag.Bool("touch", false, "use the bigger controls made for fingers")
	win := flag.String("window", "1280x760", "initial window size, WIDTHxHEIGHT")
	scale := flag.Int("scale", 0, "force the UI scale (device pixels per logical pixel), for checking a high-density screen; 0 = from the screen")
	ver := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: vimg [flags] [file.vimg | file.png]\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *ver {
		fmt.Println("vimg", version)
		return
	}
	lp, ok := layout.ParsePref(*pref)
	if !ok {
		log.Fatalf("unknown layout %q", *pref)
	}
	// A soft limit: the collector works harder near it instead of growing the
	// heap until the system kills the process.
	debug.SetMemoryLimit(1024 << 20)
	opts := app.Options{Layout: lp, Touch: *touch, Scale: *scale, PrefsFile: app.PrefsPath()}
	if flag.NArg() > 0 {
		opts.Path = flag.Arg(0)
	}
	ebiten.SetWindowTitle("Vimg")
	ww, wh := 1280, 760
	if _, err := fmt.Sscanf(*win, "%dx%d", &ww, &wh); err != nil || ww < layout.MinW || wh < layout.MinH {
		log.Fatalf("bad -window %q: want WIDTHxHEIGHT of at least %dx%d", *win, layout.MinW, layout.MinH)
	}
	ebiten.SetWindowSize(ww, wh)
	ebiten.SetWindowSizeLimits(layout.MinW, layout.MinH, -1, -1)
	ebiten.SetWindowClosingHandled(true) // Vimg asks before it drops unsaved changes
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(app.New(opts).Attach()); err != nil {
		log.Fatal(err)
	}
}
