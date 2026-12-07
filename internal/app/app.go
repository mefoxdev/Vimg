// Package app is the Vimg application: the Ebitengine game that draws the
// editor, reads mouse, keyboard and touch input and owns the open document.
package app

import (
	"fmt"
	"image"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/softkb"
	"github.com/mefoxdev/vimg/internal/ui"
)

// Options configure a new App.
type Options struct {
	// Path is a .vimg or .png file to open at the start; may be empty.
	Path string
	// Dir is the folder the file dialogs start in (on Android the app's own
	// folder); empty means the current folder.
	Dir string
	// Layout forces a layout; the zero value picks it by the window size.
	Layout layout.Pref
	// Touch starts with the sizes made for fingers (always on mobile).
	Touch bool
	// PrefsFile is the settings file; empty means no settings are read or saved.
	PrefsFile string
	// Scale, when above 0, forces the UI scale (device pixels per logical
	// pixel) instead of the one from the screen density; for checking a
	// high-density look on an ordinary screen.
	Scale int
}

// App is the whole editor. It implements ebiten.Game.
type App struct {
	ui           *ui.Context
	vimg         vimgState
	vimgPrefs    vimgPrefs
	vimgOut      map[string]string // .vimg -> PNG its Export PNG wrote this session
	prefsFile    string
	recoveryFile string
	recovery     *recoverySnapshot
	startPath    string
	lastAutosave time.Time

	hostMu     sync.Mutex // guards host, permResult (set from the host app's threads)
	host       Exporter
	permResult int  // 1 granted, -1 denied: the host's answer to a permission request
	exportWait bool // an export waits for the storage permission
	picker     FilePicker
	pickQueue  []pickResult // answers of the host, applied by Update
	pickSeq    int
	pickWait   *pickWait // the request the host is working on

	dir     string  // folder the dialogs start in
	w, h    int     // logical window size
	k       int     // device pixels per logical pixel (0 until the first LayoutF)
	density float64 // device pixels per dp (0 until the first LayoutF)
	forceK  int     // Options.Scale
	pref    layout.Pref
	lay     layout.Layout

	touchMode bool
	tl        layout.TouchLayout // the touch layout of the last frame
	targets   []touchTarget      // interactive elements of the last touch frame
	toastArea image.Rectangle
	swallow   string  // touch: the strip whose coasting the current touch stopped (its tap selects nothing)
	tclock    float64 // touch: running time in seconds, for fling speeds
	dt        float64 // length of the last frame in seconds (0: 1/60)
	lastUpd   time.Time
	dragAreas []image.Rectangle // touch: widgets that follow a dragging finger like the canvas
	touch     input.Tracker
	tout      input.Output
	pinchBase float64
	pinchOK   bool

	dlg *dialog

	recent    []recentItem // recent files shown on the touch start page
	recentAge int
	quit      bool

	lastTitle string
	verbose   bool // log messages to stderr (the real app, not tests)

	msg      string
	msgUntil time.Time
	history  []string
}

// New creates the app. It does not need a window, so tests build it directly.
func New(o Options) *App {
	s := &App{forceK: o.Scale, dir: o.Dir, pref: o.Layout, prefsFile: o.PrefsFile, touchMode: o.Touch}
	if s.dir == "" {
		s.dir = "."
	}
	s.vimgPrefs = loadVimgPrefs(o.PrefsFile)
	if p, ok := layout.ParsePref(s.vimgPrefs.Layout); ok && s.pref == layout.Auto {
		s.pref = p
	}
	s.vimg = vimgState{newW: "32", newH: "32", animFormFor: -2, zoom: 8}
	setMetrics(s.touchMode)
	s.initRecovery()
	s.dropStaleRecovery(o.Path)
	if s.recovery != nil {
		s.startPath = o.Path
	} else if o.Path != "" {
		s.openFile(o.Path)
	}
	return s
}

// Attach creates the UI context; it needs the graphics library to be ready.
func (s *App) Attach() *App {
	s.ui = ui.New()
	s.verbose = true
	return s
}

// Logf shows a message in the status area and keeps it in the history.
func (s *App) Logf(format string, args ...any) {
	s.msg = fmt.Sprintf(format, args...)
	s.msgUntil = time.Now().Add(6 * time.Second)
	if len(s.history) >= 100 {
		s.history = s.history[1:]
	}
	s.history = append(s.history, s.msg)
	if s.verbose {
		log.Println(s.msg)
	}
}

// Layout implements ebiten.Game (the fallback; LayoutF is used). The UI is
// laid out in logical pixels.
func (s *App) Layout(outW, outH int) (int, int) {
	s.w, s.h = outW, outH
	return outW, outH
}

// LayoutF implements ebiten.LayoutFer. The screen is the window in DEVICE
// pixels, so Ebitengine does not stretch it: text and UI lines are drawn at the
// device resolution and stay sharp. The layout and the input work in logical
// pixels, k device pixels each (a whole number, so the pixel-art canvas, drawn
// at logical resolution and magnified by k with nearest, is never scaled by a
// fraction); the font keeps its size in logical pixels.
func (s *App) LayoutF(outW, outH float64) (float64, float64) {
	scale := 1.0
	if s.ui != nil {
		scale = ebiten.Monitor().DeviceScaleFactor()
	}
	k := UIScale(scale)
	density := scale
	if s.forceK > 0 {
		k, density = s.forceK, float64(s.forceK)
	}
	s.k, s.density = k, density
	dw, dh := int(outW*scale+0.5), int(outH*scale+0.5)
	s.w, s.h = dw/k, dh/k
	if s.ui != nil {
		s.ui.Scale = k
	}
	return float64(dw), float64(dh)
}

// UIScale is the whole number of device pixels per logical pixel for a
// display of the given density: 1 on ordinary screens, 2 at 2x and so on. A
// fractional density rounds to the nearest whole number, at least 1.
func UIScale(density float64) int {
	return max(int(density+0.5), 1)
}

// Draw replays the UI built in Update. A panic while drawing is logged and
// skipped: the frame stays as it was.
func (s *App) Draw(dst *ebiten.Image) {
	defer s.survive("draw")
	s.ui.Render(dst)
}

// Update builds the UI for this frame and handles interaction. A panic inside
// is not allowed to end the program silently: it is written to the crash log
// next to the settings, shown as a toast, and the editor state is put back in
// order so the next frame can run.
func (s *App) Update() (err error) {
	defer s.survive("update")
	return s.update()
}

func (s *App) update() error {
	u := s.ui
	now := time.Now()
	if !s.lastUpd.IsZero() {
		s.dt = min(max(now.Sub(s.lastUpd).Seconds(), 1.0/240), 0.05)
	}
	s.lastUpd = now
	u.Begin()
	s.pollTouch()
	s.pollDropped()
	if ebiten.IsWindowBeingClosed() {
		s.requestClose()
	}
	if s.quit {
		s.clearAutosave()
		return ebiten.Termination
	}
	s.pollExportPermission()
	s.pollPicker()
	if s.recovery != nil {
		s.drawRecovery(image.Rect(0, 0, s.w, s.h))
	} else {
		s.frame()
		s.autosaveTick(now)
	}
	s.liftForKeyboard(u.PublishKeyboard())
	if s.vimg.open() {
		if t := s.title(); t != s.lastTitle {
			s.lastTitle = t
			ebiten.SetWindowTitle(t)
		}
	}
	return nil
}

// kbMargin is the gap kept between a lifted text field and the keyboard.
const kbMargin = 8

// liftForKeyboard moves the UI up, from the next frame on, when the on-screen
// keyboard would cover the focused text field (field is its rectangle in UI
// coordinates, empty when no field has the focus).
func (s *App) liftForKeyboard(field image.Rectangle) {
	if field.Empty() {
		s.ui.Lift = 0
		return
	}
	s.ui.Lift = softkb.Lift(field.Min.Y, field.Max.Y, s.h, insetLogical(softkb.Default.Inset(), s.k), kbMargin)
}

// insetLogical converts a height in device pixels to logical pixels, rounding
// up so the keyboard is never under-counted.
func insetLogical(px, k int) int {
	if px <= 0 {
		return 0
	}
	return (px + max(k, 1) - 1) / max(k, 1)
}

func (s *App) title() string {
	t := s.vimg.name()
	if s.vimg.dirty() {
		t += " *"
	}
	return t + " - Vimg"
}

// requestClose ends the program, asking first if the image has unsaved changes.
func (s *App) requestClose() {
	if s.recovery != nil {
		s.Logf("Choose Recover or Discard before closing.")
		return
	}
	if !s.vimg.open() {
		s.quit = true
		return
	}
	if s.vimgGuard("closing", func() { s.quit = true }) {
		return
	}
}

// ---- touch ----

// pollTouch feeds the touches to the tracker and, while a finger is down,
// makes the pointer follow it.
func (s *App) pollTouch() {
	ids := ebiten.AppendTouchIDs(nil)
	ts := make([]input.Touch, 0, len(ids))
	for _, id := range ids {
		x, y := s.ui.ToLogical(ebiten.TouchPosition(id))
		ts = append(ts, input.Touch{ID: int(id), Pos: image.Pt(x, y+s.ui.Lift)})
	}
	s.handleTouches(ts)
}

// handleTouches is pollTouch without the hardware, for tests.
func (s *App) handleTouches(ts []input.Touch) {
	if len(ts) > 0 && !s.touchMode {
		s.touchMode = true
		setMetrics(true)
	}
	canvas := func(p image.Point) bool {
		if s.dlg != nil || !s.vimg.open() {
			return false
		}
		if p.In(s.lay.Canvas) {
			return true
		}
		// sliders and the color wheel follow a finger that drags on them
		for _, r := range s.dragAreas {
			if p.In(r) {
				return true
			}
		}
		return false
	}
	o := s.touch.Update(ts, canvas)
	s.tout = o
	if !o.Active {
		s.swallow = ""
	}
	if !o.Active && !o.Multi && len(ts) == 0 {
		return
	}
	v := &s.vimg
	if o.Multi {
		if o.Cancel && v.open() {
			v.cancelDrag()
		}
		if o.Start {
			s.pinchOK = s.dlg == nil && v.open() && o.Center.In(s.lay.Canvas)
			s.pinchBase = v.zoom
		}
		if s.pinchOK && v.open() {
			v.panX += float64(o.Pan.X)
			v.panY += float64(o.Pan.Y)
			// continuous: the zoom follows the finger distance without
			// rounding, around the point between the fingers
			if z := input.ZoomFor(s.pinchBase, o.Scale(), vimgMinZoom, vimgMaxZoom); z != v.zoom {
				v.zoomAt(z, o.Center, s.lay.Canvas)
			}
		}
	}
	p := ui.Pointer{X: o.Pos.X, Y: o.Pos.Y, Down: o.Down, Pressed: o.Pressed, Released: o.Released,
		ScrollX: o.Scroll.X, ScrollY: o.Scroll.Y}
	if o.Multi {
		p.X, p.Y = o.Center.X, o.Center.Y
	}
	s.ui.SetPointer(p)
}

// ---- dropped files ----

// pollDropped opens files dropped on the window (desktop). The window system
// gives only the contents, not the path, so a dropped file becomes an image
// that has no file yet: Save asks where to put it.
func (s *App) pollDropped() {
	root := ebiten.DroppedFiles()
	if root == nil {
		return
	}
	entries, err := fs.ReadDir(root, ".")
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		data, err := fs.ReadFile(root, e.Name())
		if err != nil {
			s.Logf("Cannot read the dropped file %s: %v", e.Name(), err)
			continue
		}
		s.openData(e.Name(), data)
		break // one image at a time
	}
}

// openData opens the contents of a dropped file.
func (s *App) openData(name string, data []byte) {
	if s.recovery != nil {
		s.Logf("Choose Recover or Discard before opening another image.")
		return
	}
	var d *vimg.Doc
	var err error
	switch {
	case isVimgFile(name):
		d, err = vimg.Unmarshal(data)
	case isPNGFile(name):
		d, err = docFromPNG(data)
	default:
		err = fmt.Errorf("only %s and .png files can be opened", vimg.Ext)
	}
	if err != nil {
		s.Logf("Cannot open %s: %v", name, err)
		return
	}
	title := name
	if isPNGFile(name) {
		title = name[:len(name)-len(filepath.Ext(name))] + vimg.Ext
	}
	s.vimgGuard("opening "+name, func() {
		s.clearAutosave()
		old := s.vimg
		s.vimg = newVimgState("", title, d, &old)
		s.vimg.focus = true
		s.vimg.suggest = filepath.Join(s.dir, title)
		s.Logf("Opened %s (Save asks where to put it)", name)
	})
}

// ---- keys ----

// globalKeys handles the shortcuts that work in every state.
func (s *App) globalKeys() {
	u := s.ui
	if u.Focused() || s.dlg != nil {
		return
	}
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	just := inpututil.IsKeyJustPressed
	open := s.vimg.open()
	switch {
	case ctrl && !alt && just(ebiten.KeyO):
		s.askOpen()
	case ctrl && !alt && just(ebiten.KeyN):
		s.askNew()
	case ctrl && !alt && shift && just(ebiten.KeyS) && open:
		s.askSaveAs(nil)
	case ctrl && !alt && just(ebiten.KeyS) && open:
		s.saveVimg()
	case ctrl && !alt && just(ebiten.KeyE) && open:
		s.exportVimgPNG()
	case just(ebiten.KeyF9):
		s.cycleLayout()
	}
}

// cycleLayout moves to the next layout preference and remembers it.
func (s *App) cycleLayout() {
	s.pref = s.pref.Next()
	s.vimgPrefs.Layout = s.pref.String()
	s.saveVimgPrefs()
	s.Logf("Layout: %s", s.pref)
}

// iconStyle is the chosen look of the tool icons.
func (s *App) iconStyle() iconStyle { return parseIconStyle(s.vimgPrefs.IconStyle) }

// setLayout chooses the layout preference and remembers it.
func (s *App) setLayout(p layout.Pref) {
	s.pref = p
	s.vimgPrefs.Layout = p.String()
	s.saveVimgPrefs()
}

// setIconStyle chooses the look of the tool icons and remembers it.
func (s *App) setIconStyle(st iconStyle) {
	s.vimgPrefs.IconStyle = iconStyleKeys[st]
	s.saveVimgPrefs()
}

// SetDir sets the folder the file dialogs start in.
func (s *App) SetDir(dir string) {
	if dir == "" {
		return
	}
	s.dir = dir
	if s.prefsFile == "" {
		// no user config folder on some systems (Android): keep the settings
		// next to the images, in a hidden file the dialogs do not list
		s.prefsFile = filepath.Join(dir, ".vimg-settings.json")
		s.vimgPrefs = loadVimgPrefs(s.prefsFile)
		if p, ok := layout.ParsePref(s.vimgPrefs.Layout); ok && s.pref == layout.Auto {
			s.pref = p
		}
	}
	s.initRecovery()
}

// OpenFile opens a .vimg or .png file (asking first if the open image has
// unsaved changes). It reports whether it was opened at once.
func (s *App) OpenFile(file string) bool { return s.openFile(file) }

// IssuesURL is where users report bugs; the crash toast points there.
const IssuesURL = "github.com/mefoxdev/vimg/issues"

// crashLogPath is the file the panics are written to: next to the settings (or
// the images when there is no settings folder).
func (s *App) crashLogPath() string {
	switch {
	case s.prefsFile != "":
		return filepath.Join(filepath.Dir(s.prefsFile), "vimg-crash.log")
	case s.dir != "":
		return filepath.Join(s.dir, ".vimg-crash.log")
	}
	return ""
}

// survive is deferred around a frame. It recovers a panic, logs it with the
// stack, tells the user and repairs the panel state.
func (s *App) survive(where string) {
	p := recover()
	if p == nil {
		return
	}
	s.reportPanic(where, p, debug.Stack())
}

func (s *App) reportPanic(where string, p any, stack []byte) {
	text := fmt.Sprintf("%s panic in %s: %v\n%s\n", time.Now().Format(time.RFC3339), where, p, stack)
	if f := s.crashLogPath(); f != "" {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err == nil {
			if fh, err := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				if st, err := fh.Stat(); err == nil && st.Size() > 256<<10 {
					fh.Truncate(0) // keep the log small
				}
				fh.WriteString(text)
				fh.Close()
			}
		}
	}
	log.Print(text)
	s.Logf("Internal error (%v). It was logged in vimg-crash.log; please report it at %s", p, IssuesURL)
	// Put the panel back in order: drop the gesture in progress, then re-clamp
	// the selections. The repair itself must not panic again.
	func() {
		defer func() { recover() }()
		v := &s.vimg
		if v.open() {
			v.cancelDrag()
			v.gesture = gestBlocked
			v.sel = nil
			v.clamp()
		}
		if s.ui != nil {
			s.ui.Clear()
		}
	}()
}
