package app

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

var (
	uiFuzzSeeds = flag.Int("uiseeds", 20, "number of random UI sessions")
	uiFuzzSeed0 = flag.Int64("uiseed0", 1, "first seed of the random UI sessions")
	uiFuzzSteps = flag.Int("uisteps", 400, "frames per UI session")
)

func nrgba8(r, g, b, a uint8) color.NRGBA { return color.NRGBA{r, g, b, a} }

// checkApp verifies what the UI relies on after every frame.
func checkApp(s *App) error {
	v := &s.vimg
	if !v.open() {
		return nil
	}
	d := v.ed.Doc
	if err := d.Validate(); err != nil {
		return err
	}
	if v.frame < 0 || v.frame >= len(d.Frames) {
		return fmt.Errorf("frame %d of %d", v.frame, len(d.Frames))
	}
	if v.layer < 0 || v.layer >= len(d.Frames[v.frame].Layers) {
		return fmt.Errorf("layer %d of %d", v.layer, len(d.Frames[v.frame].Layers))
	}
	if v.color < 0 || v.color >= len(d.Palette) {
		return fmt.Errorf("color %d of %d", v.color, len(d.Palette))
	}
	if v.sel != nil && !v.sel.Matches(d, v.frame, v.layer) {
		return fmt.Errorf("selection does not match the layer")
	}
	if v.animSel >= len(d.Anims) {
		return fmt.Errorf("animation %d of %d", v.animSel, len(d.Anims))
	}
	return nil
}

// runUISession drives the whole app headlessly with random pointer, touch and
// undo/redo events in random layouts, and checks the invariants every frame.
func runUISession(t *testing.T, seed int64, steps int) {
	r := rand.New(rand.NewSource(seed))
	sizes := []image.Point{{360, 800}, {800, 360}, {800, 1280}, {1280, 800}, {400, 400}, {320, 320}, {1920, 1080}}
	sz := sizes[r.Intn(len(sizes))]
	touch := r.Intn(2) == 0
	s := newUIApp(t, sz)
	// Random clicks reach the file dialogs. They must never be able to browse
	// to, or write into, the real file system: the dialog is closed right after
	// the frame that opened it, the folder is reset, and HOME is a temp folder.
	root := s.dir
	t.Setenv("HOME", root)
	s.touchMode = touch
	s.pref = []layout.Pref{layout.Auto, layout.ForceHorizontal, layout.ForceVertical, layout.ForceCombined}[r.Intn(4)]
	setMetrics(touch)
	t.Cleanup(func() { setMetrics(false) })
	w := 1 + r.Intn(40)
	if err := s.newImage(w, 1+r.Intn(40)); err != nil {
		t.Fatal(err)
	}
	var log []string
	note := func(f string, a ...any) {
		log = append(log, fmt.Sprintf(f, a...))
		if len(log) > 30 {
			log = log[1:]
		}
	}
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("seed %d: panic: %v\n%s\nlast events:\n  %s", seed, p, debug.Stack(), strings.Join(log, "\n  "))
		}
	}()
	pt := func() image.Point {
		if r.Intn(3) == 0 && !s.lay.Canvas.Empty() {
			c := s.lay.Canvas
			return image.Pt(c.Min.X+r.Intn(c.Dx()), c.Min.Y+r.Intn(c.Dy()))
		}
		return image.Pt(r.Intn(sz.X), r.Intn(sz.Y))
	}
	var fingers []input.Touch
	nextID := 1
	mouseDown := false
	for i := 0; i < steps; i++ {
		s.ui.Clear()
		switch k := r.Intn(26); {
		case k >= 20: // touch: tap a random interactive element of the interface
			if s.touchMode && len(s.targets) > 0 {
				tg := s.targets[r.Intn(len(s.targets))]
				p := tg.r.Min.Add(tg.r.Size().Div(2))
				note("tap %q at %v", tg.name, p)
				s.handleTouches([]input.Touch{{ID: 99, Pos: p}})
				for j := 0; j < 3; j++ {
					s.ui.Clear()
					s.frame()
					if s.dlg != nil {
						s.closeDialog()
					}
					s.dir = root
					s.handleTouches(nil)
				}
			}
		case k < 6: // mouse
			p := pt()
			s.ui.MX, s.ui.MY = p.X, p.Y
			switch {
			case !mouseDown && r.Intn(2) == 0:
				s.ui.Pressed, s.ui.Down, mouseDown = true, true, true
				note("mouse press %v", p)
			case mouseDown && r.Intn(3) == 0:
				s.ui.Released, mouseDown = true, false
				note("mouse release %v", p)
			case mouseDown:
				s.ui.Down = true
				note("mouse drag %v", p)
			}
			if r.Intn(10) == 0 {
				s.ui.Wheel = float64(r.Intn(5) - 2)
			}
		case k < 10: // touch
			switch {
			case len(fingers) < 2 && r.Intn(3) == 0:
				fingers = append(fingers, input.Touch{ID: nextID, Pos: pt()})
				nextID++
			case len(fingers) > 0 && r.Intn(4) == 0:
				j := r.Intn(len(fingers))
				fingers = append(fingers[:j], fingers[j+1:]...)
			default:
				for j := range fingers {
					fingers[j].Pos = pt()
				}
			}
			note("touches %v", fingers)
			s.handleTouches(append([]input.Touch(nil), fingers...))
		case k < 12:
			note("undo")
			s.vimgUndo()
		case k < 13:
			note("redo")
			s.vimgRedo()
		case k < 14:
			sz = sizes[r.Intn(len(sizes))]
			s.w, s.h = sz.X, sz.Y
			note("resize %v", sz)
		case k < 15:
			s.pref = []layout.Pref{layout.Auto, layout.ForceHorizontal, layout.ForceVertical, layout.ForceCombined}[r.Intn(4)]
			note("layout %v", s.pref)
		case k < 16 && r.Intn(6) == 0:
			note("new image")
			s.newImage(1+r.Intn(30), 1+r.Intn(30))
		case k < 17 && r.Intn(4) == 0:
			note("save")
			s.saveVimg()
		case k < 19 && s.vimg.open():
			// the structure buttons and the model operations behind the panels
			v := &s.vimg
			d := v.ed.Doc
			switch r.Intn(22) {
			case 6:
				v.ed.AddColor(nrgba8(uint8(r.Intn(256)), uint8(r.Intn(4)*85), 0, uint8(r.Intn(2)*255)))
			case 7:
				v.ed.RemoveColor(v.color)
				v.clamp()
				v.cancelPicker()
			case 8:
				v.ed.SetColor(r.Intn(len(d.Palette)), nrgba8(uint8(r.Intn(256)), 9, 9, 255))
			case 9:
				v.picker.SetSV(r.Float64(), r.Float64())
				v.picker.SetHue(r.Float64())
				v.syncHex()
				s.vimgFail(v.commitPicker())
			case 10:
				v.selectFrame(r.Intn(len(d.Frames)))
			case 11:
				v.selectLayer(r.Intn(len(v.layers())))
			case 12:
				v.assignTool(0, vimgTool(r.Intn(int(numVimgTools))))
			case 13:
				s.vimgFail(v.ed.AddAnim(vimg.Anim{Name: fmt.Sprint("a", r.Intn(4)), DurationMs: 100, Frames: []int{r.Intn(len(d.Frames)), 0}}))
			case 14:
				if len(d.Anims) > 0 {
					i := r.Intn(len(d.Anims))
					v.selectAnim(i)
					if r.Intn(2) == 0 {
						v.ed.RemoveAnim(i)
					}
				}
			case 15:
				s.vimgTogglePlay()
			case 16:
				s.vimgFail(v.ed.MoveLayer(v.frame, v.layer, r.Intn(len(v.layers()))))
			case 17:
				if !s.saveTo(filepath.Join(root, "f.vimg")) {
					t.Fatal("save failed")
				}
			case 18:
				s.vimg.force = true
				s.openFile(filepath.Join(root, "f.vimg"))
				s.vimg.force = false
			case 19:
				v.ed.FlipH(v.frame, v.layer)
			case 20:
				v.cycleZoom(s.lay.Canvas)
			case 21:
				v.ed.Rotate90(v.frame, v.layer, r.Intn(2) == 0)
			}
			switch r.Intn(6) {
			case 0:
				s.addLayer()
			case 1:
				s.deleteLayer()
			case 2:
				s.addFrame()
			case 3:
				s.deleteFrame()
			case 4:
				s.dupFrame()
			case 5:
				s.cropToSelection()
			}
			note("structure edit")
		}
		s.frame()
		if s.dlg != nil {
			s.closeDialog()
		}
		s.dir = root
		if err := checkApp(s); err != nil {
			t.Fatalf("seed %d frame %d: %v\nlast events:\n  %s", seed, i, err, strings.Join(log, "\n  "))
		}
	}
	_ = ui.LineHeight
}

func TestUIRandomSessions(t *testing.T) {
	n := *uiFuzzSeeds
	if testing.Short() {
		n = min(n, 15)
	}
	for i := 0; i < n; i++ {
		seed := *uiFuzzSeed0 + int64(i)
		t.Run(fmt.Sprint(seed), func(t *testing.T) { runUISession(t, seed, *uiFuzzSteps) })
	}
}

func TestPanicIsLoggedAndSurvived(t *testing.T) {
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)
	s := newUIApp(t, image.Pt(400, 800))
	s.prefsFile = filepath.Join(t.TempDir(), "vimg", "vimg.json")
	openNew(t, s, 8, 8)
	func() {
		defer s.survive("test")
		var a []int
		_ = a[3]
	}()
	data, err := os.ReadFile(filepath.Join(filepath.Dir(s.prefsFile), "vimg-crash.log"))
	if err != nil || !strings.Contains(string(data), "index out of range") || !strings.Contains(string(data), "goroutine") {
		t.Fatalf("crash log: %v %q", err, data)
	}
	if !strings.Contains(s.msg, "Internal error") {
		t.Fatalf("no toast: %q", s.msg)
	}
	if err := checkApp(s); err != nil {
		t.Fatal(err)
	}
	s.frame() // still runs
}
