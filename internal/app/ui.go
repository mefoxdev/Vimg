package app

import (
	"fmt"
	"github.com/mefoxdev/vide-formats/vimg"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/ui"
)

const (
	vimgCell      = 52
	vimgPreviewH  = 76
	vimgAnimRows  = 2
	vimgCheckTile = 16
	vimgScrollPx  = 40 // pixels per wheel notch
)

// Sizes that grow for touch input (see setMetrics): a finger needs bigger
// targets than a mouse pointer.
var (
	vimgSwatch   = 16
	vimgRowH     = 24
	vimgAnimRowH = 20
	vimgFieldH   = 22
	vimgBtnH     = 24
	vimgIconBtn  = 32
)

// setMetrics picks the widget sizes for mouse or touch use.
func setMetrics(touch bool) {
	if touch {
		vimgSwatch, vimgRowH, vimgAnimRowH, vimgFieldH, vimgBtnH, vimgIconBtn = 26, 34, 30, 32, 36, 44
	} else {
		vimgSwatch, vimgRowH, vimgAnimRowH, vimgFieldH, vimgBtnH, vimgIconBtn = 16, 24, 20, 22, 24, 32
	}
}

var (
	vimgCheckA = color.RGBA{0x2a, 0x2d, 0x35, 0xff}
	vimgCheckB = color.RGBA{0x34, 0x38, 0x42, 0xff}
	colLeft    = color.RGBA{40, 190, 255, 255}
	colRight   = color.RGBA{255, 170, 40, 255}
)

// ---- GPU images of the document ----

type vimgImg struct {
	img   *ebiten.Image
	doc   *vimg.Doc
	rev   uint64
	frame int
	w, h  int
	ok    bool
	buf   []byte
	flat  *image.NRGBA // reused CPU buffer of the flattened frame
}

// get returns the flattened frame as an image, re-rendering it only when the
// document changed.
func (t *vimgImg) get(d *vimg.Doc, frame int) *ebiten.Image {
	if t.img == nil || t.w != d.W || t.h != d.H {
		if t.img != nil {
			t.img.Deallocate()
		}
		t.img, t.w, t.h, t.ok = ebiten.NewImage(d.W, d.H), d.W, d.H, false
	}
	if !t.ok || t.doc != d || t.rev != d.Rev() || t.frame != frame {
		if t.flat == nil || !d.FlattenInto(t.flat, frame) {
			t.flat = d.Flatten(frame)
		}
		src := t.flat
		if len(t.buf) != len(src.Pix) {
			t.buf = make([]byte, len(src.Pix))
		}
		premultiply(t.buf, src.Pix)
		t.img.WritePixels(t.buf)
		t.doc, t.rev, t.frame, t.ok = d, d.Rev(), frame, true
	}
	return t.img
}

// premultiply converts straight RGBA to the premultiplied form Ebitengine wants.
func premultiply(dst, src []byte) {
	for i := 0; i+3 < len(src); i += 4 {
		a := uint32(src[i+3])
		dst[i] = uint8((uint32(src[i])*a + 127) / 255)
		dst[i+1] = uint8((uint32(src[i+1])*a + 127) / 255)
		dst[i+2] = uint8((uint32(src[i+2])*a + 127) / 255)
		dst[i+3] = src[i+3]
	}
}

type vimgTextures struct {
	main, onion, prev vimgImg
	tile              *ebiten.Image
	icons             vimgIcons
	sv                *ebiten.Image // saturation/value square of the picker
	svHue             float64
	hue               *ebiten.Image
	white             *ebiten.Image // 1x1, the source of colored triangles
}

// freeDoc releases the GPU images of the document (the shared tile, icons and
// picker images stay).
func (t *vimgTextures) freeDoc() {
	for _, im := range []*vimgImg{&t.main, &t.onion, &t.prev} {
		if im.img != nil {
			im.img.Deallocate()
		}
		*im = vimgImg{}
	}
}

// shared hands over what does not depend on the document.
func (t *vimgTextures) shared() vimgTextures {
	return vimgTextures{tile: t.tile, icons: t.icons, sv: t.sv, svHue: t.svHue, hue: t.hue}
}

func (t *vimgTextures) checker() *ebiten.Image {
	if t.tile == nil {
		t.tile = ebiten.NewImage(vimgCheckTile, vimgCheckTile)
		h := vimgCheckTile / 2
		t.tile.Fill(vimgCheckA)
		ui.FillRect(t.tile, image.Rect(h, 0, 2*h, h), vimgCheckB)
		ui.FillRect(t.tile, image.Rect(0, h, h, 2*h), vimgCheckB)
	}
	return t.tile
}

const pickerRes = 32

// svSquare returns the picker's saturation/value square for hue h.
func (t *vimgTextures) svSquare(h float64) *ebiten.Image {
	if t.sv == nil || t.svHue != h {
		if t.sv == nil {
			t.sv = ebiten.NewImage(pickerRes, pickerRes)
		}
		pix := make([]byte, pickerRes*pickerRes*4)
		for y := 0; y < pickerRes; y++ {
			for x := 0; x < pickerRes; x++ {
				c := editor.ColorCandidate{H: h, S: float64(x) / (pickerRes - 1), V: 1 - float64(y)/(pickerRes-1), Alpha: 255}.RGBA()
				o := (y*pickerRes + x) * 4
				pix[o], pix[o+1], pix[o+2], pix[o+3] = c.R, c.G, c.B, 255
			}
		}
		t.sv.WritePixels(pix)
		t.svHue = h
	}
	return t.sv
}

func (t *vimgTextures) hueBar() *ebiten.Image {
	if t.hue == nil {
		const n = 64
		t.hue = ebiten.NewImage(1, n)
		pix := make([]byte, n*4)
		for y := 0; y < n; y++ {
			c := editor.ColorCandidate{H: float64(y) / (n - 1), S: 1, V: 1, Alpha: 255}.RGBA()
			pix[y*4], pix[y*4+1], pix[y*4+2], pix[y*4+3] = c.R, c.G, c.B, 255
		}
		t.hue.WritePixels(pix)
	}
	return t.hue
}

// ---- panel ----

// vimgKeys handles the keyboard shortcuts of the panel (not while a text
// field is being edited).
func (s *App) vimgKeys() {
	v := &s.vimg
	// Only the Control key counts as Ctrl; Meta
	// (Cmd) and Alt belong to other shortcuts and switch the tool keys off.
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	just := inpututil.IsKeyJustPressed
	switch {
	case ctrl && !shift && !alt && ui.KeyRepeat(ebiten.KeyZ):
		s.vimgUndo()
	case ctrl && !alt && (ui.KeyRepeat(ebiten.KeyY) || (shift && ui.KeyRepeat(ebiten.KeyZ))):
		s.vimgRedo()
	case ctrl && !shift && !alt && just(ebiten.KeyC):
		s.copySelection()
	case ctrl && !shift && !alt && just(ebiten.KeyX):
		s.cutSelection()
	case ctrl && !shift && !alt && just(ebiten.KeyV):
		s.pasteClip()
	case ctrl && !shift && !alt && just(ebiten.KeyD):
		s.duplicateSelection()
	case ctrl || alt: // other shortcuts, not ours
	case just(ebiten.KeyEscape):
		if v.drag != nil {
			v.cancelDrag()
		} else {
			v.deselect()
		}
	case toolKeyPressed(v):
	case just(ebiten.KeyB):
		v.filled = !v.filled
		v.cancelDrag()
	case ui.KeyRepeat(ebiten.KeyBracketLeft):
		s.brushSize(-1)
	case ui.KeyRepeat(ebiten.KeyBracketRight):
		s.brushSize(1)
	case just(ebiten.KeyG):
		v.grid = !v.grid
	case ui.KeyRepeat(ebiten.KeyComma):
		v.selectFrame(v.frame - 1)
	case ui.KeyRepeat(ebiten.KeyPeriod):
		v.selectFrame(v.frame + 1)
	}
}

// vimgToolKey maps a key to the tool it assigns to the left button.
func vimgToolKey(k ebiten.Key) (vimgTool, bool) {
	switch k {
	case ebiten.KeyP:
		return toolPencil, true
	case ebiten.KeyE:
		return toolEraser, true
	case ebiten.KeyF:
		return toolFill, true
	case ebiten.KeyI:
		return toolPick, true
	case ebiten.KeyL:
		return toolLine, true
	case ebiten.KeyR:
		return toolRect, true
	case ebiten.KeyO:
		return toolEllipse, true
	case ebiten.KeyT:
		return toolTriangle, true
	case ebiten.KeyS:
		return toolSelRect, true
	case ebiten.KeyW:
		return toolWand, true
	case ebiten.KeyM:
		return toolMoveSel, true
	}
	return 0, false
}

var vimgToolKeyList = []ebiten.Key{ebiten.KeyP, ebiten.KeyE, ebiten.KeyF, ebiten.KeyI, ebiten.KeyL, ebiten.KeyR,
	ebiten.KeyO, ebiten.KeyT, ebiten.KeyS, ebiten.KeyW, ebiten.KeyM}

// toolKeyPressed assigns the left-button tool if a tool key was just pressed.
func toolKeyPressed(v *vimgState) bool {
	for _, k := range vimgToolKeyList {
		if inpututil.IsKeyJustPressed(k) {
			t, _ := vimgToolKey(k)
			v.assignTool(0, t)
			return true
		}
	}
	return false
}

func (s *App) vimgUndo() {
	v := &s.vimg
	v.cancelDrag()
	v.cancelPicker()
	v.sel = nil // like the earlier editor: undo and redo drop the selection
	v.ed.Undo()
	v.gesture = gestBlocked
	v.clamp()
}

func (s *App) vimgRedo() {
	v := &s.vimg
	v.cancelDrag()
	v.cancelPicker()
	v.sel = nil
	v.ed.Redo()
	v.gesture = gestBlocked
	v.clamp()
}

// vimgFail logs an editing error.
func (s *App) vimgFail(err error) {
	if err != nil {
		s.Logf("Vimg: %v", err)
	}
}

// ---- top bar ----

// vimgAsk replaces the top bar while a switch waits for the user's answer.
func (s *App) vimgAsk(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, color.RGBA{0x5a, 0x45, 0x1c, 0xff})
	x := r.Max.X - 6
	btn := func(label string, w int) bool {
		x -= w
		b := image.Rect(x, r.Min.Y+3, x+w, r.Max.Y-3)
		x -= 4
		return u.Button(b, label, true)
	}
	if btn("Cancel", 64) {
		s.vimgAnswer('c')
	}
	if btn("Discard", 70) {
		s.vimgAnswer('d')
	}
	if btn("Save", 54) {
		s.vimgAnswer('s')
	}
	msg := fmt.Sprintf("%s has unsaved changes. Before %s:", v.name(), v.pending.what)
	if r.Dx() < 520 {
		msg = fmt.Sprintf("Save %s before %s?", v.name(), v.pending.what)
	}
	u.Text(image.Rect(r.Min.X+10, r.Min.Y, max(x-8, r.Min.X+10), r.Max.Y), u.FitText(msg, float64(max(x-24-r.Min.X, 20))), u.Theme.Text)
}

// ---- tools column ----

// vimgCol is a vertical column of widgets that scrolls with the wheel. Widgets
// that are not fully inside the visible part are neither drawn nor
// interactive.
type vimgCol struct {
	view image.Rectangle
	y    int
	top  int
}

func newVimgCol(view image.Rectangle, scroll int) *vimgCol {
	return &vimgCol{view: view, y: view.Min.Y + 4 - scroll, top: view.Min.Y + 4 - scroll}
}

// next returns the next full-width row of height h and whether it is fully
// visible.
func (c *vimgCol) next(h int) (image.Rectangle, bool) {
	r := image.Rect(c.view.Min.X+6, c.y, c.view.Max.X-12, c.y+h)
	c.y += h + 4
	return r, c.visible(r)
}

func (c *vimgCol) visible(r image.Rectangle) bool {
	return r.Min.Y >= c.view.Min.Y && r.Max.Y <= c.view.Max.Y
}

// finish clamps the scroll offset and draws a thin scroll bar when the column
// holds more than it shows. It returns the new offset.
func (c *vimgCol) finish(u *ui.Context, scroll int) int {
	content := c.y - c.top
	scroll = min(max(scroll, 0), max(0, content-c.view.Dy()+8))
	if content > c.view.Dy() {
		h := max(c.view.Dy()*c.view.Dy()/content, 16)
		y := c.view.Min.Y + (c.view.Dy()-h)*scroll/max(content-c.view.Dy()+8, 1)
		u.Fill(image.Rect(c.view.Max.X-5, y, c.view.Max.X-2, y+h), u.Theme.ButtonHover)
	}
	return scroll
}

func (s *App) vimgTools(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, u.Theme.Panel)
	if u.Hover(r) && u.Wheel != 0 {
		v.toolScroll -= int(u.Wheel * 40)
	}
	col := newVimgCol(r, v.toolScroll)
	// the icon grid: 14 tools, then clear selection, crop, fill shapes, center
	cols := min(max((r.Dx()-8)/(vimgIconBtn+2), 1), 20)
	n := 0
	cell := func() (image.Rectangle, bool) {
		cx, cy := n%cols, n/cols
		n++
		rr := image.Rect(r.Min.X+4+cx*(vimgIconBtn+2), col.top+cy*(vimgIconBtn+2), r.Min.X+4+cx*(vimgIconBtn+2)+vimgIconBtn, col.top+cy*(vimgIconBtn+2)+vimgIconBtn)
		return rr, col.visible(rr)
	}
	st := s.iconStyle()
	icon := func(rr image.Rectangle, ic vimgIcon, active, enabled bool, left, right bool) {
		hover := u.Hover(rr)
		u.Emit(func(dst *ebiten.Image) {
			fill := u.Theme.Button
			if hover && enabled {
				fill = u.Theme.ButtonHover
			}
			if active {
				fill = color.RGBA{0x2f, 0x5f, 0x9e, 0xff}
			}
			ui.FillRect(dst, rr, fill)
			ui.StrokeRect(dst, rr, u.Theme.Border)
			tc := u.Theme.Text
			if !enabled {
				tc = u.Theme.TextDim
			}
			v.tex.icons.draw(dst, st, ic, rr, tc, !enabled)
			if left {
				ui.FillRect(dst, image.Rect(rr.Min.X+4, rr.Min.Y+2, rr.Max.X-4, rr.Min.Y+4), colLeft)
			}
			if right {
				ui.FillRect(dst, image.Rect(rr.Min.X+4, rr.Max.Y-4, rr.Max.X-4, rr.Max.Y-2), colRight)
			}
		})
	}
	for t := vimgTool(0); t < numVimgTools; t++ {
		if t == toolRect || t == toolEllipse || t == toolTriangle {
			continue // all drawing shapes share the Line slot
		}
		rr, ok := cell()
		if !ok {
			continue
		}
		l, rt := v.leftTool == t, v.rightTool == t
		ic := vimgIcon(t)
		if t == toolLine {
			l, rt = v.leftTool.isShape(), v.rightTool.isShape()
			if l {
				ic = vimgIcon(v.leftTool)
			} else if rt {
				ic = vimgIcon(v.rightTool)
			}
		}
		tip := vimgToolNames[t] + ": " + vimgToolHints[t]
		if s.touchMode {
			// fingers have one tool: no right tool, no button markers
			icon(rr, ic, l, true, false, false)
		} else {
			icon(rr, ic, l || rt, true, l, rt)
			if t == toolLine {
				tip = "Shapes: left click selects; middle click chooses line, rectangle, ellipse or triangle."
			} else {
				tip += " (left click: left button, right click: right button)"
			}
		}
		if u.Hover(rr) {
			v.tip = tip
			if u.Pressed {
				if t == toolLine && v.leftTool.isShape() {
					v.assignTool(0, v.leftTool)
				} else {
					v.assignTool(0, t)
				}
			}
			if t == toolLine && u.MiddlePressed && !s.touchMode {
				v.shapeMenuOpen, v.shapeMenuPos = true, image.Pt(rr.Max.X, rr.Min.Y)
			}
			if t != toolLine && u.RightPressed && !s.touchMode {
				v.assignTool(1, t)
			}
		}
	}
	other := func(ic vimgIcon, tip string, active, enabled bool) bool {
		rr, ok := cell()
		if !ok {
			return false
		}
		icon(rr, ic, active, enabled, false, false)
		if u.Hover(rr) {
			v.tip = tip
			return enabled && u.Pressed
		}
		return false
	}
	if other(iconClearSel, "Deselect. Content and history do not change.", false, true) {
		v.deselect()
	}
	if other(iconCrop, "Crop to the selection: a solid rectangle. Crops every frame and layer.", false, v.sel != nil) {
		s.cropToSelection()
	}
	if other(iconFilled, "Fill shapes: on = filled rectangle/ellipse/triangle, off = outline.", v.filled, true) {
		v.filled = !v.filled
		v.cancelDrag()
	}
	if other(iconCenter, "Center the canvas.", false, true) {
		v.centerView()
	}
	tRound, tPerfect, tSymm, tDither := s.brushTips()
	b := s.brush()
	if other(iconRound, tRound, b.Round, true) {
		s.toggleRound()
	}
	if other(iconPerfect, tPerfect, b.Perfect, true) {
		s.togglePerfect()
	}
	if other(iconSymm, tSymm, b.Sym != editor.SymNone, true) {
		s.cycleSymmetry()
	}
	if other(iconDither, tDither, s.vimgPrefs.Dither, true) {
		s.toggleDither()
	}
	col.y = col.top + ((n+cols-1)/cols)*(vimgIconBtn+2) + 4

	// layer operations and view options
	e := v.ed
	grid := 0
	bcols := min(max((r.Dx()-8)/70, 2), 8)
	btn := func(label string, active, toggle bool) bool {
		cx, cy := grid%bcols, grid/bcols
		grid++
		rr := image.Rect(r.Min.X+4+cx*(66+4), col.y+cy*(vimgBtnH+3), r.Min.X+4+cx*(66+4)+66, col.y+cy*(vimgBtnH+3)+vimgBtnH)
		if !col.visible(rr) {
			return false
		}
		if toggle {
			return u.Toggle(rr, label, active)
		}
		return u.Button(rr, label, true)
	}
	act := func(label string, fn func() error) {
		if btn(label, false, false) {
			v.cancelDrag()
			s.vimgFail(fn())
		}
	}
	act("Flip H", func() error { return e.FlipH(v.frame, v.layer) })
	act("Flip V", func() error { return e.FlipV(v.frame, v.layer) })
	act("Rot R", func() error { return e.Rotate90(v.frame, v.layer, true) })
	act("Rot L", func() error { return e.Rotate90(v.frame, v.layer, false) })
	act("Clear", func() error { return e.Clear(v.frame, v.layer) })
	// moving and aligning: the selection if there is one, else the layer
	run := func(label string, fn func()) {
		if btn(label, false, false) {
			fn()
		}
	}
	run("Center", func() { s.alignOp(editor.AlignCenter, editor.AlignCenter) })
	run("Ctr H", func() { s.alignOp(editor.AlignCenter, editor.AlignKeep) })
	run("Ctr V", func() { s.alignOp(editor.AlignKeep, editor.AlignCenter) })
	run("Left", func() { s.alignOp(editor.AlignMin, editor.AlignKeep) })
	run("Right", func() { s.alignOp(editor.AlignMax, editor.AlignKeep) })
	run("Top", func() { s.alignOp(editor.AlignKeep, editor.AlignMin) })
	run("Bottom", func() { s.alignOp(editor.AlignKeep, editor.AlignMax) })
	run("< 1px", func() { s.nudge(-1, 0) })
	run("1px >", func() { s.nudge(1, 0) })
	run("^ 1px", func() { s.nudge(0, -1) })
	run("v 1px", func() { s.nudge(0, 1) })
	run("Sel all", s.selectAll)
	run("Invert", s.invertSelection)
	run("Autocrop", s.autocrop)
	run("Copy", s.copySelection)
	run("Cut", s.cutSelection)
	run("Paste", s.pasteClip)
	run("Dupl", s.duplicateSelection)
	run("Resize", s.askResize)
	run("Scale", s.askScale)
	if btn("Brush -", false, false) {
		s.brushSize(-1)
	}
	if btn(fmt.Sprintf("Size %d", s.brush().Size), false, false) {
		s.brushSize(1 - s.brush().Size) // back to 1
	}
	if btn("Brush +", false, false) {
		s.brushSize(1)
	}
	if btn("Sym: "+s.brush().Sym.String(), s.brush().Sym != editor.SymNone, true) {
		s.cycleSymmetry()
	}
	if btn("Grid", v.grid, true) {
		v.grid = !v.grid
	}
	if btn("Grid...", false, false) {
		s.askGrid()
	}
	if btn("Onion", v.onion, true) {
		v.onion = !v.onion
	}
	if btn("Tile", s.tileOn(), true) {
		s.toggleTile()
	}
	if btn("Wrap", s.vimgPrefs.WrapDraw, true) {
		s.toggleWrap()
	}
	if btn("Scroll", !s.vimgPrefs.NoInvertScroll, true) {
		s.vimgPrefs.NoInvertScroll = !s.vimgPrefs.NoInvertScroll
		s.saveVimgPrefs()
	}
	if u.Hover(r) {
		// a hint for the scroll toggle (the last cell)
		cx, cy := (grid-1)%bcols, (grid-1)/bcols
		rr := image.Rect(r.Min.X+4+cx*70, col.y+cy*(vimgBtnH+3), r.Min.X+4+cx*70+66, col.y+cy*(vimgBtnH+3)+vimgBtnH)
		if u.Hover(rr) {
			v.tip = "Scroll: the wheel/touchpad pans by the negative scroll delta (on = inverted, the default)."
		}
	}
	col.y += ((grid+bcols-1)/bcols)*(vimgBtnH+3) + 6
	// zoom row
	if rr, ok := col.next(vimgBtnH); ok {
		if u.Button(image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+28, rr.Max.Y), "-", v.zoom > vimgMinZoom) {
			s.zoomStep(1 / vimgZoomStep)
		}
		// the value is a button: fit window -> 100% -> whole zoom -> fit
		if u.Button(image.Rect(rr.Min.X+32, rr.Min.Y, rr.Min.X+88, rr.Max.Y), zoomLabel(v.zoom), true) {
			v.cycleZoom(s.lay.Canvas)
		}
		if u.Button(image.Rect(rr.Min.X+90, rr.Min.Y, rr.Min.X+118, rr.Max.Y), "+", v.zoom < vimgMaxZoom) {
			s.zoomStep(vimgZoomStep)
		}
	}
	hints := []string{"Wheel: pan", "Ctrl+wheel: zoom", "Space/middle: pan"}
	if s.touchMode {
		hints = []string{"Drag: draw", "Two fingers: pan, zoom"}
	}
	for _, h := range hints {
		if rr, ok := col.next(16); ok {
			u.Text(rr, h, u.Theme.TextDim)
		}
	}
	if rr, ok := col.next(16); ok {
		u.Text(rr, "Game: frame 0 only", u.Theme.TextDim)
	}
	v.toolScroll = col.finish(u, v.toolScroll)
}

// ---- canvas ----

// selectionEdges returns the 1-pixel segments (as rectangles) that outline the
// selected pixels inside the visible part of the view, with the selection
// shifted by off (a move being dragged). At most max segments are returned.
func (v *vimgState) selectionEdges(sel *editor.Selection, off [2]int, rect, view image.Rectangle, limit int) []image.Rectangle {
	vis := rect.Intersect(view)
	if sel == nil || vis.Empty() {
		return nil
	}
	x0 := max0(v.index(rect.Min.X, vis.Min.X))
	y0 := max0(v.index(rect.Min.Y, vis.Min.Y))
	x1 := min(v.index(rect.Min.X, vis.Max.X-1)+1, sel.W)
	y1 := min(v.index(rect.Min.Y, vis.Max.Y-1)+1, sel.H)
	in := func(x, y int) bool {
		sx, sy := x-off[0], y-off[1]
		return x >= 0 && y >= 0 && x < sel.W && y < sel.H && sx >= 0 && sy >= 0 && sx < sel.W && sy < sel.H && sel.Mask[sy*sel.W+sx]
	}
	var out []image.Rectangle
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if !in(x, y) {
				continue
			}
			px0, py0 := v.span(rect.Min.X, x), v.span(rect.Min.Y, y)
			px1, py1 := max(v.span(rect.Min.X, x+1), px0+1), max(v.span(rect.Min.Y, y+1), py0+1)
			if !in(x-1, y) {
				out = append(out, image.Rect(px0, py0, px0+1, py1))
			}
			if !in(x+1, y) {
				out = append(out, image.Rect(px1-1, py0, px1, py1))
			}
			if !in(x, y-1) {
				out = append(out, image.Rect(px0, py0, px1, py0+1))
			}
			if !in(x, y+1) {
				out = append(out, image.Rect(px0, py1-1, px1, py1))
			}
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}

func max0(a int) int { return max(a, 0) }

// regionRuns returns row runs [x0,y,x1] of the pixels a region selection
// between two corners covers (for the drag preview).
func regionRuns(kind editor.SelectKind, a, b [2]int) [][3]int {
	var runs [][3]int
	add := func(x, y int) {
		if n := len(runs); n > 0 && runs[n-1][1] == y && runs[n-1][2]+1 == x {
			runs[n-1][2] = x
			return
		}
		runs = append(runs, [3]int{x, y, x})
	}
	if kind == editor.SelectEllipse {
		editor.FillEllipse(a[0], a[1], b[0], b[1], add)
	} else {
		editor.FillRect(a[0], a[1], b[0], b[1], add)
	}
	return runs
}

func (s *App) vimgCanvas(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	if v.frameCounter == 1 || v.zoom == 0 {
		v.fitZoom(c)
	}
	wx, wy := u.WheelX, u.Wheel
	if u.Shift && wx == 0 { // Shift+wheel scrolls sideways
		wx, wy = wy, 0
	}
	hover := u.Hover(c)
	in := vimgPointer{
		Pos: image.Pt(u.MX, u.MY), InView: hover,
		Down:     [3]bool{u.Down, u.RightDown, u.MiddleDown},
		Pressed:  [3]bool{u.Pressed, u.RightPressed, u.MiddlePressed},
		Released: [3]bool{u.Released, u.RightReleased, u.MiddleReleased},
		Delta:    image.Pt(u.DX, u.DY), Space: u.Space, Shift: u.Shift,
		Ctrl:    ebiten.IsKeyPressed(ebiten.KeyControl),
		ScrollX: wx * vimgScrollPx, ScrollY: wy * vimgScrollPx,
	}
	if s.touchMode { // no right or middle button on a touch screen
		in.Down[1], in.Pressed[1], in.Released[1] = false, false, false
		in.Down[2], in.Pressed[2], in.Released[2] = false, false, false
	}
	if !hover { // only a scroll over the canvas belongs to it
		in.ScrollX, in.ScrollY = 0, 0
	}
	s.canvasStep(c, in, v.pending != nil)
	v.clamp()
	d = v.ed.Doc

	img := v.tex.main.get(d, v.frame)
	var onion *ebiten.Image
	if ref := v.referenceIndex(); v.onion && ref >= 0 && ref != v.frame {
		onion = v.tex.onion.get(d, ref)
	}
	z := v.zoom
	dst := v.canvasRect(c)
	vis := dst.Intersect(c)
	grid := v.grid && z >= 4
	gs, major := s.gridSize(), s.gridMajor()
	tiled := s.tileOn()
	bgVis := vis // where the checker and the neighbour copies are drawn
	if tiled {
		bgVis = c
	}
	tile := v.tex.checker()
	px, py, inside := v.pixelAt(dst, image.Pt(u.MX, u.MY))
	showCursor := hover && inside && v.gesture != gestPan
	cur := v.selectedRGBA()
	// selection outline (shifted by a move being dragged) and drag previews
	var edges []image.Rectangle
	off := [2]int{}
	if dr := v.drag; dr != nil && dr.tool == toolMoveSel {
		off = [2]int{dr.end[0] - dr.start[0], dr.end[1] - dr.start[1]}
	}
	if v.sel != nil {
		edges = v.selectionEdges(v.sel, off, dst, c, 20000)
	}
	sym := s.brush().Sym
	var preview [][3]int
	if dr := v.drag; dr != nil && dr.tool.isSelect() {
		kind := editor.SelectRect
		if dr.tool == toolSelEllipse {
			kind = editor.SelectEllipse
		}
		preview = regionRuns(kind, dr.start, dr.end)
	}
	u.EmitLogical(c, func(dstImg *ebiten.Image) {
		ui.FillRect(dstImg, c, color.RGBA{0x16, 0x17, 0x1c, 0xff})
		if vis.Empty() {
			return
		}
		sub := dstImg.SubImage(vis).(*ebiten.Image)
		subBg := dstImg.SubImage(bgVis).(*ebiten.Image)
		x0 := dst.Min.X + floorDiv(bgVis.Min.X-dst.Min.X, vimgCheckTile)*vimgCheckTile
		y0 := dst.Min.Y + floorDiv(bgVis.Min.Y-dst.Min.Y, vimgCheckTile)*vimgCheckTile
		for ty := y0; ty < bgVis.Max.Y; ty += vimgCheckTile {
			for tx := x0; tx < bgVis.Max.X; tx += vimgCheckTile {
				op := &ebiten.DrawImageOptions{}
				op.GeoM.Translate(float64(tx), float64(ty))
				subBg.DrawImage(tile, op)
			}
		}
		draw := func(im *ebiten.Image, alpha float32) {
			op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
			op.GeoM.Scale(z, z)
			op.GeoM.Translate(float64(dst.Min.X), float64(dst.Min.Y))
			op.ColorScale.ScaleAlpha(alpha)
			sub.DrawImage(im, op)
		}
		if tiled { // the eight neighbours of the image, dimmed
			for ty := -1; ty <= 1; ty++ {
				for tx := -1; tx <= 1; tx++ {
					r := image.Rect(v.span(dst.Min.X, tx*d.W), v.span(dst.Min.Y, ty*d.H), v.span(dst.Min.X, (tx+1)*d.W), v.span(dst.Min.Y, (ty+1)*d.H))
					if (tx == 0 && ty == 0) || !r.Overlaps(bgVis) {
						continue
					}
					op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
					op.GeoM.Scale(z, z)
					op.GeoM.Translate(float64(r.Min.X), float64(r.Min.Y))
					op.ColorScale.ScaleAlpha(tileDim)
					subBg.DrawImage(img, op)
				}
			}
		}
		draw(img, 1)
		if onion != nil {
			draw(onion, 0.3)
		}
		if grid {
			for i := max(v.index(dst.Min.X, vis.Min.X), 0); i <= min(v.index(dst.Min.X, vis.Max.X)+1, d.W); i++ {
				if on, maj := gridLine(i, d.W, gs, major); on {
					x := v.span(dst.Min.X, i)
					ui.FillRect(sub, image.Rect(x, vis.Min.Y, x+1, vis.Max.Y), gridColor(maj))
				}
			}
			for i := max(v.index(dst.Min.Y, vis.Min.Y), 0); i <= min(v.index(dst.Min.Y, vis.Max.Y)+1, d.H); i++ {
				if on, maj := gridLine(i, d.H, gs, major); on {
					y := v.span(dst.Min.Y, i)
					ui.FillRect(sub, image.Rect(vis.Min.X, y, vis.Max.X, y+1), gridColor(maj))
				}
			}
		}
		v.drawSymmetryAxes(sub, dst, vis, sym)
		for _, run := range preview {
			rr := image.Rect(v.span(dst.Min.X, run[0]), v.span(dst.Min.Y, run[1]), v.span(dst.Min.X, run[2]+1), v.span(dst.Min.Y, run[1]+1))
			if rr.Overlaps(vis) {
				ui.FillRect(sub, rr, color.RGBA{25, 50, 64, 90})
			}
		}
		for _, e := range edges {
			ui.FillRect(sub, e.Inset(-1), color.RGBA{0, 0, 0, 255})
		}
		for _, e := range edges {
			ui.FillRect(sub, e, color.RGBA{0xad, 0xd8, 0xe6, 255})
		}
		if showCursor {
			pr := image.Rect(v.span(dst.Min.X, px), v.span(dst.Min.Y, py), max(v.span(dst.Min.X, px+1), v.span(dst.Min.X, px)+1), max(v.span(dst.Min.Y, py+1), v.span(dst.Min.Y, py)+1))
			ui.StrokeRect(sub, pr, color.RGBA{0xff, 0xff, 0xff, 0xff})
			if z >= 3 {
				ui.StrokeRect(sub, pr.Inset(1), color.RGBA{cur.R, cur.G, cur.B, 0xff})
			}
		}
		ui.StrokeRect(dstImg.SubImage(c).(*ebiten.Image), dst, u.Theme.Border)
	})
	status := fmt.Sprintf("%d×%d   zoom %s", d.W, d.H, zoomLabel(z))
	if showCursor {
		status += fmt.Sprintf("   x %d y %d   index %d", px, py, d.At(v.frame, v.layer, px, py))
	}
	if v.sel != nil {
		status += fmt.Sprintf("   selected %d", v.sel.Count())
	}
	if v.tip != "" {
		status = v.tip
	}
	st := image.Rect(c.Min.X+8, c.Max.Y-20, c.Max.X-8, c.Max.Y-2)
	u.Text(st, u.FitText(status, float64(st.Dx())), u.Theme.TextDim)
}

// floorDiv divides rounding towards negative infinity (tile origins left of
// the view).
func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}
