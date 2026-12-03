package app

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The touch interface: a bar on top, the tools in a permanent one-column strip
// at the left edge, the canvas, and one low tab panel. Two things scroll with a
// finger: the tool column (vertically) and the palette row of the Color tab
// (horizontally); a drag there never draws and a tap selects. Other lists are
// split into pages with previous / next buttons. The color mixer is drawn in
// the panel, which grows while it is open; the canvas stays visible but gets no
// input. Name and animation forms are full pages that replace the canvas.

const (
	tgap  = layout.TouchGap
	tNavW = 44
	tActH = 48
)

// touchTarget is one interactive element of the current touch frame (the tests
// check them).
type touchTarget struct {
	name string
	r    image.Rectangle
}

func (s *App) reg(name string, r image.Rectangle) {
	s.targets = append(s.targets, touchTarget{name, r})
}

func (s *App) tbtn(name string, r image.Rectangle, label string, enabled bool) bool {
	s.reg(name, r)
	return s.ui.Button(r, label, enabled)
}

func (s *App) ttoggle(name string, r image.Rectangle, label string, active bool) bool {
	s.reg(name, r)
	return s.ui.Toggle(r, label, active)
}

func (s *App) tfield(id string, r image.Rectangle, value string, numeric bool) (string, bool) {
	s.reg("field "+id, r)
	return s.ui.Field(id, r, value, numeric)
}

// tchip is a list item: a filled box with a label; it reports a tap.
func (s *App) tchip(name string, r image.Rectangle, label string, selected, dim bool, mark color.RGBA) bool {
	u := s.ui
	s.reg(name, r)
	hover := u.Hover(r)
	label = u.FitText(label, float64(r.Dx()-8))
	u.Emit(func(dst *ebiten.Image) {
		fill := u.Theme.Button
		switch {
		case selected:
			fill = color.RGBA{0x2f, 0x5f, 0x9e, 0xff}
		case hover:
			fill = u.Theme.ButtonHover
		}
		ui.FillRect(dst, r, fill)
		ui.StrokeRect(dst, r, u.Theme.Border)
		if mark.A != 0 {
			ui.FillRect(dst, image.Rect(r.Min.X+1, r.Max.Y-5, r.Max.X-1, r.Max.Y-1), mark)
		}
		tc := u.Theme.Text
		if dim {
			tc = u.Theme.TextDim
		}
		u.DrawText(dst, label, float64(r.Min.X)+(float64(r.Dx())-u.TextWidth(label))/2, float64(r.Min.Y+(r.Dy()-ui.FontSize)/2-1), tc)
	})
	return hover && u.Pressed
}

// touchState keeps the page of a paged list on the page of the current item
// until the user turns the page by hand.
func (v *vimgState) pageFor(list, cur, pages int) int {
	if v.tpgSeen[list] != cur+1 {
		v.tpgSeen[list] = cur + 1
		v.tpg[list] = -1 // follow the item
	}
	return min(max(v.tpg[list], 0), pages-1)
}

// turn changes the page of a list by hand.
func (v *vimgState) turn(list, page, d, pages int) {
	v.tpg[list] = min(max(page+d, 0), pages-1)
}

// nav draws the previous / next buttons of a pager and turns the page.
func (s *App) nav(list int, name string, p layout.Pager, page int) {
	if p.Pages <= 1 {
		return
	}
	v := &s.vimg
	if s.tbtn(name+" prev", p.Prev, "‹", page > 0) {
		v.turn(list, page, -1, p.Pages)
	}
	if s.tbtn(name+" next", p.Next, "›", page < p.Pages-1) {
		v.turn(list, page, +1, p.Pages)
	}
	// "2/5" under the arrows' middle
	mid := image.Rect(p.Prev.Min.X, p.Prev.Min.Y, p.Prev.Max.X, p.Prev.Min.Y+16)
	s.ui.Text(mid, fmt.Sprintf("%d/%d", page+1, p.Pages), s.ui.Theme.TextDim)
}

// Scrolling parameters. Colors: the content moves twice as far as the finger
// and up to three times faster again when the finger is quick. The tool
// column moves 1:1 (a precise column: a tool is hit where the finger sees
// it) but coasts the same way, with the same code.
var (
	colorScroll = input.ScrollParams{Base: 2, Accel: 2}
	toolScroll  = input.ScrollParams{Base: 1, Accel: 0}
	moreScroll  = colorScroll // the More strip scrolls exactly like the palette
)

// frameDT is the length of this frame in seconds (1/60 unless the loop
// measured it).
func (s *App) frameDT() float64 {
	if s.dt <= 0 {
		return 1.0 / 60
	}
	return s.dt
}

// scrollStep runs one scrolling region for this frame: it starts, drags,
// releases (fling) and coasts the scroller, and reports the offset to use.
//
// A drag belongs to the region where the touch began (Origin), for the whole
// touch: reaching the end of the content or leaving the region does not pass
// the movement on to anything else. A touch that begins on a coasting region
// stops it, and the tap that ends such a touch selects nothing (s.swallow).
func (s *App) scrollStep(id string, scr *input.Scroller, p input.ScrollParams, r image.Rectangle, horizontal bool, maxOff int) int {
	u, o := s.ui, s.tout
	mx := float64(max(maxOff, 0))
	dt := s.frameDT()
	owner := o.Active && o.OnUI && !o.Multi && o.Origin.In(r)
	if owner && o.Begin {
		s.swallow = ""
		if scr.Stop() {
			s.swallow = id
		}
	}
	if owner {
		if sc := o.Scroll; sc != (image.Point{}) {
			d := sc.Y
			if horizontal {
				d = sc.X
			}
			scr.Drag(float64(d), dt, s.tclock, mx, p)
			s.tout.Scroll = image.Point{}
		}
	} else if scr.Dragging() {
		scr.Release(s.tclock) // the finger lifted (or a second one came)
	}
	if !owner && !scr.Dragging() {
		scr.Tick(dt, mx)
	}
	scr.Clamp(mx)
	if !o.Active && u.Hover(r) { // the mouse wheel; not while a finger is down
		w := u.Wheel
		if horizontal && u.WheelX != 0 {
			w = u.WheelX
		}
		if w != 0 {
			scr.Nudge(-w*40, mx)
		}
	}
	return int(math.Round(scr.Off))
}

// tapOK reports whether a tap in region id may select something: not when
// that tap only stopped a coasting strip.
func (s *App) tapOK(id string) bool { return s.swallow != id }

// scrollBar draws the thin indicator of a scrolled strip.
func (s *App) scrollBar(track image.Rectangle, off, content int, horizontal bool) {
	view := track.Dy()
	if horizontal {
		view = track.Dx()
	}
	if content <= view || view <= 0 {
		return
	}
	th := max(view*view/content, 16)
	pos := (view - th) * off / max(content-view, 1)
	r := image.Rect(track.Min.X, track.Min.Y+pos, track.Max.X, track.Min.Y+pos+th)
	if horizontal {
		r = image.Rect(track.Min.X+pos, track.Min.Y, track.Min.X+pos+th, track.Max.Y)
	}
	col := s.ui.Theme.TextDim
	s.ui.Emit(func(dst *ebiten.Image) { ui.FillRect(dst, r, col) })
}

// drawTouchEditor draws the open image in the touch interface.
func (s *App) drawTouchEditor(size image.Point) {
	u, v := s.ui, &s.vimg
	s.targets = s.targets[:0]
	s.dragAreas = s.dragAreas[:0]
	s.tclock += s.frameDT()
	mixer := v.tpage == tpColor
	tl := layout.ComputeTouch(size, s.pref, int(numVimgTools)+4, mixer)
	s.tl = tl
	canvas := tl.Canvas
	if v.tpage != tpNone {
		canvas = image.Rectangle{} // no input to the canvas: nothing can start a stroke
	}
	s.lay = layout.Layout{OK: tl.OK, Kind: layout.Choose(size, s.pref), Dock: tl.Dock, Window: tl.Window, Bar: tl.Bar,
		Canvas: canvas, Tools: tl.Tools, Panel: tl.Panel, TabBar: tl.TabBar, Content: tl.Content}
	if !tl.OK {
		return
	}
	s.touchBar(tl.Bar)
	s.touchTools(tl)
	switch {
	case mixer:
		v.cancelDrag()
		v.gesture = gestBlocked
		s.toastArea = tl.Canvas
		u.Fill(tl.Panel, u.Theme.Panel)
		s.touchMixer(tl.Panel.Inset(4))
		restore := u.Mute() // the canvas shows the result but gets no input
		s.touchCanvas(tl.Canvas)
		restore()
	case v.tpage != tpNone:
		v.cancelDrag()
		v.gesture = gestBlocked
		s.toastArea = tl.Page
		s.touchPage(tl.Page)
	default:
		s.toastArea = tl.Canvas
		s.touchPanel(tl)
		s.touchCanvas(tl.Canvas)
	}
	if !u.Focused() && v.pending == nil && s.dlg == nil {
		s.vimgKeys()
	}
}

// touchCanvas draws the canvas. A finger on the screen never scrolls it as a
// wheel: a drag that began in a list or panel belongs to that area, also when
// it reaches the end of the list or leaves the area.
func (s *App) touchCanvas(c image.Rectangle) {
	u := s.ui
	w, wx := u.Wheel, u.WheelX
	if s.tout.Active {
		u.Wheel, u.WheelX = 0, 0
	}
	s.vimgCanvas(c)
	u.Wheel, u.WheelX = w, wx
}

// touchBar: current color, title, undo, redo, save, menu.
func (s *App) touchBar(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	u.Fill(r, u.Theme.PanelHead)
	h := r.Dy() - 4
	x := r.Max.X - tgap
	btn := func(name, label string, w int, enabled bool) bool {
		x -= w
		b := image.Rect(x, r.Min.Y+2, x+w, r.Min.Y+2+h)
		x -= tgap
		return s.tbtn(name, b, label, enabled)
	}
	if btn("menu", "Menu", 52, true) {
		s.dlg = &dialog{kind: dlgMenu}
	}
	if btn("save", "Save", 52, v.dirty() || (v.path == "" && v.uri == "")) {
		s.saveVimg()
	}
	if btn("redo", "Redo", 48, v.ed.Hist.CanRedo()) {
		s.vimgRedo()
	}
	if btn("undo", "Undo", 48, v.ed.Hist.CanUndo()) {
		s.vimgUndo()
	}
	sw := image.Rect(r.Min.X+tgap, r.Min.Y+2, r.Min.X+tgap+h, r.Min.Y+2+h)
	s.reg("current color", sw)
	c := v.selectedRGBA()
	u.Emit(func(dst *ebiten.Image) { vimgSwatchDraw(dst, sw, c, false) })
	if u.Hover(sw) && u.Pressed {
		v.cancelPicker()
		v.tpage = tpColor
	}
	name := v.name()
	if v.dirty() {
		name += " *"
	}
	tr := image.Rect(sw.Max.X+6, r.Min.Y, max(x, sw.Max.X+6), r.Max.Y)
	u.Text(tr, u.FitText(name, float64(tr.Dx())), u.Theme.Text)
	_ = d
}

// touchTools is the tool column at the left edge. It is one column; when it
// does not fit it scrolls with a finger, and the current tool is brought into
// view when it changes.
func (s *App) touchTools(tl layout.TouchLayout) {
	u, v := s.ui, &s.vimg
	u.Fill(tl.Tools, u.Theme.Panel)
	tools := []vimgTool{toolPencil, toolEraser, toolFill, toolPick, toolLine,
		toolSelRect, toolSelEllipse, toolWand, toolSelColor, toolMoveSel}
	selected := 0
	for i, t := range tools {
		if v.leftTool == t || (t == toolLine && v.leftTool.isShape()) {
			selected = i
			break
		}
	}
	n := len(tools) + numToolExtras
	view, content := tl.Tools.Dy(), tl.ToolContent(n)
	if v.toolSeen != selected+1 {
		v.toolSeen = selected + 1
		v.toolScr.Set(float64(layout.EnsureVisible(int(math.Round(v.toolScr.Off)), selected*tl.ToolCell, (selected+1)*tl.ToolCell, view)), float64(max(content-view, 0)))
	}
	off := s.scrollStep("tools", &v.toolScr, toolScroll, tl.Tools, false, content-view)
	cells := tl.ToolRects(n, off)
	st := s.iconStyle()
	icon := func(i int, ic vimgIcon, active, enabled bool, name string) bool {
		rr := cells[i]
		clip := rr.Intersect(tl.Tools)
		if clip.Empty() {
			return false
		}
		s.reg("tool "+name, clip)
		hover := u.Hover(clip) && enabled
		u.Emit(func(dst *ebiten.Image) {
			dst = ui.Sub(dst, clip)
			fill := u.Theme.Button
			if hover {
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
		})
		return hover && u.Pressed && s.tapOK("tools")
	}
	for i, t := range tools {
		ic := vimgIcon(t)
		if t == toolLine && v.leftTool.isShape() {
			ic = vimgIcon(v.leftTool)
		}
		if icon(i, ic, v.leftTool == t || (t == toolLine && v.leftTool.isShape()), true, vimgToolNames[t]) {
			v.tpage = tpNone
			if t == toolLine {
				if v.leftTool.isShape() {
					v.shapeMenuOpen, v.shapeMenuPos = true, image.Pt(cells[i].Max.X, cells[i].Min.Y)
				} else {
					v.assignTool(0, toolLine)
				}
			} else {
				v.assignTool(0, t)
				s.Logf("%s: %s", vimgToolNames[t], vimgToolHints[t])
			}
		}
	}
	i := len(tools)
	if icon(i, iconClearSel, false, true, "deselect") {
		v.deselect()
	}
	if icon(i+1, iconCrop, false, v.sel != nil, "crop") {
		s.cropToSelection()
	}
	if icon(i+2, iconFilled, v.filled, true, "fill shapes") {
		v.filled = !v.filled
		v.cancelDrag()
	}
	if icon(i+3, iconCenter, false, true, "center") {
		v.centerView()
	}
	b := s.brush()
	tRound, tPerfect, _, tDither := s.brushTips()
	if icon(i+4, iconRound, b.Round, true, "round brush") {
		s.toggleRound()
		s.Logf("%s", tRound)
	}
	if icon(i+5, iconPerfect, b.Perfect, true, "pixel perfect") {
		s.togglePerfect()
		s.Logf("%s", tPerfect)
	}
	if icon(i+6, iconSymm, b.Sym != editor.SymNone, true, "symmetry") {
		s.cycleSymmetry()
	}
	if icon(i+7, iconDither, s.vimgPrefs.Dither, true, "dither") {
		s.toggleDither()
		s.Logf("%s", tDither)
	}
	s.scrollBar(image.Rect(tl.Tools.Max.X-3, tl.Tools.Min.Y, tl.Tools.Max.X-1, tl.Tools.Max.Y), off, content, false)
}

// touchPanel draws the tab strip and the current page of the panel.
func (s *App) touchPanel(tl layout.TouchLayout) {
	u, v := s.ui, &s.vimg
	u.Fill(tl.Panel, u.Theme.Panel)
	for i, r := range layout.TabRects(tl.TabBar, int(layout.NumTTabs)) {
		t := layout.TTab(i)
		if s.ttoggle("tab "+t.String(), r.Inset(1), t.String(), t == v.ttab) {
			v.cancelDrag()
			v.ttab = t
		}
	}
	c := tl.Content.Inset(tgap)
	switch v.ttab {
	case layout.TTColor:
		s.touchColorTab(c)
	case layout.TTLayers:
		s.touchLayersTab(c)
	case layout.TTFrames:
		s.touchFramesTab(c)
	case layout.TTAnims:
		s.touchAnimsTab(c)
	case layout.TTMore:
		s.touchMoreTab(c)
	}
}

// ---- color tab ----

// Palette cells in the Color tab (logical pixels).
const (
	clrMin, clrMax, clrGap, clrBar = 28, 36, 2, 4
	clrMixW                        = 48
)

// touchColorTab shows Mix (fixed) and the palette as one or two rows of small
// swatches that scroll sideways with a finger; the current color is scrolled
// into view when it changes.
func (s *App) touchColorTab(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	rows := 1
	if c.Dy()-clrBar >= 2*clrMin+clrGap {
		rows = 2
	}
	cell := min(max((c.Dy()-clrBar-(rows-1)*clrGap)/rows, clrMin), clrMax)
	gridH := rows*cell + (rows-1)*clrGap
	mix := image.Rect(c.Min.X, c.Min.Y, c.Min.X+clrMixW, c.Min.Y+gridH)
	if s.tbtn("mix", mix, "Mix", true) {
		v.cancelPicker()
		v.tpage = tpColor
	}
	vp := image.Rect(mix.Max.X+tgap, c.Min.Y, c.Max.X, c.Min.Y+gridH)
	n := len(d.Palette)
	cols := (n + rows - 1) / rows
	content := cols*(cell+clrGap) - clrGap
	if v.clrSeen != v.color+1 {
		v.clrSeen = v.color + 1
		x := (v.color / rows) * (cell + clrGap)
		v.clrScr.Set(float64(layout.EnsureVisible(int(math.Round(v.clrScr.Off)), x, x+cell, vp.Dx())), float64(max(content-vp.Dx(), 0)))
	}
	zone := image.Rect(vp.Min.X, c.Min.Y, vp.Max.X, c.Max.Y)
	off := s.scrollStep("colors", &v.clrScr, colorScroll, zone, true, content-vp.Dx())
	for ci := 0; ci < n; ci++ {
		x := vp.Min.X + (ci/rows)*(cell+clrGap) - off
		if x >= vp.Max.X || x+cell <= vp.Min.X {
			continue
		}
		y := c.Min.Y + (ci%rows)*(cell+clrGap)
		r := image.Rect(x, y, x+cell, y+cell)
		clip := r.Intersect(vp)
		s.reg(fmt.Sprintf("color %d", ci), clip)
		col, sel := d.Palette[ci], ci == v.color
		if u.Hover(clip) && u.Pressed && s.tapOK("colors") {
			v.selectColor(ci)
		}
		u.Emit(func(dst *ebiten.Image) { vimgSwatchDraw(ui.Sub(dst, clip), r, col, sel) })
	}
	s.scrollBar(image.Rect(vp.Min.X, c.Min.Y+gridH+1, vp.Max.X, c.Min.Y+gridH+3), off, content, true)
}

// ---- generic list page: a row of actions above a paged row of chips ----

type tAct struct {
	name, label string
	enabled     bool
	toggle      bool
	fn          func()
}

// actionRows lays the actions out above the list and returns what is left.
func (s *App) actionRows(c image.Rectangle, acts []tAct) image.Rectangle {
	per := max((c.Dx()+tgap)/(44+tgap), 1)
	rows := (len(acts) + per - 1) / per
	per = (len(acts) + rows - 1) / rows
	y := c.Min.Y
	for r := 0; r < rows; r++ {
		part := acts[r*per : min((r+1)*per, len(acts))]
		cells := layout.SplitX(image.Rect(c.Min.X, y, c.Max.X, y+tActH), len(part), tgap)
		for i, a := range part {
			var hit bool
			if a.toggle {
				hit = s.ttoggle(a.name, cells[i], a.label, a.enabled)
			} else {
				hit = s.tbtn(a.name, cells[i], a.label, a.enabled)
			}
			if hit && a.fn != nil {
				a.fn()
			}
		}
		y += tActH + tgap
	}
	return image.Rect(c.Min.X, min(y, c.Max.Y), c.Max.X, c.Max.Y)
}

// chipList draws a paged list of count chips; the page of the current item is
// shown until the user turns it.
func (s *App) chipList(list int, name string, r image.Rectangle, count, cur, w int, label func(i int) (string, bool, color.RGBA), pick func(i int)) {
	v := &s.vimg
	p := layout.ChipPager(r, count, w, tActH, tgap, tNavW)
	page := v.pageFor(list, cur, p.Pages)
	if v.tpg[list] < 0 {
		v.tpg[list] = p.PageOf(cur)
		page = v.tpg[list]
	}
	s.nav(list, name, p, page)
	for k := 0; k < p.Per; k++ {
		i := page*p.Per + k
		if i >= count {
			break
		}
		txt, dim, mark := label(i)
		if s.tchip(fmt.Sprintf("%s %d", name, i), p.Rect(k, tgap), txt, i == cur, dim, mark) {
			pick(i)
		}
	}
}

var (
	markPlay = color.RGBA{0x5c, 0xc9, 0x6b, 0xff}
	markAnim = color.RGBA{0xe5, 0xa2, 0x4b, 0xff}
)

func (s *App) touchLayersTab(c image.Rectangle) {
	v := &s.vimg
	ls := v.layers()
	rest := s.actionRows(c, []tAct{
		{"layer add", "Add", len(ls) < vimg.MaxLayers, false, s.addLayer},
		{"layer del", "Del", len(ls) > 1, false, s.deleteLayer},
		{"layer up", "Up", v.layer < len(ls)-1, false, func() {
			if v.ed.MoveLayer(v.frame, v.layer, v.layer+1) == nil {
				v.layer++
			}
		}},
		{"layer down", "Down", v.layer > 0, false, func() {
			if v.ed.MoveLayer(v.frame, v.layer, v.layer-1) == nil {
				v.layer--
			}
		}},
		{"layer edit", "Edit", true, false, func() { v.tpage = tpLayer }},
	})
	ls = v.layers() // the actions above may have added or removed layers
	s.chipList(1, "layer", rest, len(ls), v.layer, 84, func(i int) (string, bool, color.RGBA) {
		return fmt.Sprintf("%d %s", i, ls[i].Name), !ls[i].Visible, color.RGBA{}
	}, func(i int) { v.selectLayer(i) })
}

func (s *App) touchFramesTab(c image.Rectangle) {
	v, u := &s.vimg, s.ui
	d := v.ed.Doc
	play := "Play"
	if v.playing {
		play = "Pause"
	}
	rest := s.actionRows(c, []tAct{
		{"frame add", "Add", len(d.Frames) < vimg.MaxFrames, false, s.addFrame},
		{"frame dup", "Dup", len(d.Frames) < vimg.MaxFrames, false, s.dupFrame},
		{"frame del", "Del", len(d.Frames) > 1, false, s.deleteFrame},
		{"frame play", play, true, false, s.vimgTogglePlay},
		{"frame edit", "Edit", true, false, func() { v.tpage = tpFrame }},
	})
	pf := -1
	if v.playing || v.playMs > 0 {
		pf = v.previewFrame()
	}
	var inAnim map[int]bool
	if v.animSel >= 0 && v.animSel < len(d.Anims) {
		inAnim = map[int]bool{}
		for _, f := range d.Anims[v.animSel].Frames {
			inAnim[f] = true
		}
	}
	p := layout.ChipPager(rest, len(d.Frames), 64, tActH, tgap, tNavW)
	page := v.pageFor(2, v.frame, p.Pages)
	if v.tpg[2] < 0 {
		v.tpg[2] = p.PageOf(v.frame)
		page = v.tpg[2]
	}
	s.nav(2, "frame", p, page)
	for k := 0; k < p.Per; k++ {
		i := page*p.Per + k
		if i >= len(d.Frames) {
			break
		}
		cell := p.Rect(k, tgap).Intersect(rest)
		if cell.Empty() {
			continue
		}
		s.reg(fmt.Sprintf("frame %d", i), cell)
		f := d.Frames[i]
		if u.Hover(cell) && u.Pressed && !v.refHoldConsumed {
			v.stopPlay()
			v.selectFrame(i)
		}
		if s.tout.Active && s.tout.OnUI && s.tout.Origin.In(cell) && !s.tout.Multi && s.tout.Scroll == (image.Point{}) {
			if v.refHoldFrame != f {
				v.refHoldFrame, v.refHoldStart = f, s.tclock
			}
			if !v.refHoldConsumed && s.tclock-v.refHoldStart >= .5 {
				v.openReferenceMenu(f, centerOf(cell))
				v.refHoldConsumed = true
			}
		}
		s.drawFrameCell(cell, cell, i, i == v.frame, i == pf, inAnim[i])
	}
	if s.tout.Released {
		// The tracker has finished the synthetic press/release of the hold.
		v.refHoldFrame, v.refHoldConsumed = nil, false
	} else if !s.tout.Active && !v.refMenuOpen {
		v.refHoldFrame, v.refHoldConsumed = nil, false
	}
}

func centerOf(r image.Rectangle) image.Point { return r.Min.Add(r.Size().Div(2)) }

func (s *App) touchAnimsTab(c image.Rectangle) {
	v := &s.vimg
	d := v.ed.Doc
	play := "Play"
	if v.playing {
		play = "Pause"
	}
	rest := s.actionRows(c, []tAct{
		{"anim new", "New", len(d.Anims) < vimg.MaxAnims, false, func() {
			fs := make([]int, len(d.Frames))
			for i := range fs {
				fs[i] = i
			}
			a := vimg.Anim{Name: fmt.Sprintf("Animation %d", len(d.Anims)+1), DurationMs: vimg.DefaultMs, Frames: fs}
			if err := v.ed.AddAnim(a); err != nil {
				s.vimgFail(err)
			} else {
				v.selectAnim(len(d.Anims) - 1)
			}
		}},
		{"anim edit", "Edit", true, false, func() {
			if v.animSel < 0 && len(d.Anims) > 0 {
				v.selectAnim(0)
			}
			v.tpage = tpAnim
		}},
		{"anim del", "Del", v.animSel >= 0, false, func() {
			s.vimgFail(v.ed.RemoveAnim(v.animSel))
			v.animSel = -1
			v.stopPlay()
			v.clamp()
		}},
		{"anim play", play, true, false, s.vimgTogglePlay},
	})
	s.chipList(3, "anim", rest, len(d.Anims), v.animSel, 96, func(i int) (string, bool, color.RGBA) {
		return d.Anims[i].Name, false, color.RGBA{}
	}, func(i int) { v.selectAnim(i) })
}

// ---- more: layer operations and view options, as a paged grid of buttons ----

func (s *App) touchMoreTab(c image.Rectangle) {
	v := &s.vimg
	e := v.ed
	op := func(fn func() error) func() {
		return func() {
			v.cancelDrag()
			s.vimgFail(fn())
		}
	}
	items := []tAct{
		{"flip h", "Flip H", true, false, op(func() error { return e.FlipH(v.frame, v.layer) })},
		{"flip v", "Flip V", true, false, op(func() error { return e.FlipV(v.frame, v.layer) })},
		{"rotate right", "Rot R", true, false, op(func() error { return e.Rotate90(v.frame, v.layer, true) })},
		{"rotate left", "Rot L", true, false, op(func() error { return e.Rotate90(v.frame, v.layer, false) })},
		{"clear layer", "Clear", true, false, op(func() error { return e.Clear(v.frame, v.layer) })},
		{"center", "Center", true, false, func() { s.alignOp(editor.AlignCenter, editor.AlignCenter) }},
		{"center h", "Ctr H", true, false, func() { s.alignOp(editor.AlignCenter, editor.AlignKeep) }},
		{"center v", "Ctr V", true, false, func() { s.alignOp(editor.AlignKeep, editor.AlignCenter) }},
		{"align left", "Left", true, false, func() { s.alignOp(editor.AlignMin, editor.AlignKeep) }},
		{"align right", "Right", true, false, func() { s.alignOp(editor.AlignMax, editor.AlignKeep) }},
		{"align top", "Top", true, false, func() { s.alignOp(editor.AlignKeep, editor.AlignMin) }},
		{"align bottom", "Bottom", true, false, func() { s.alignOp(editor.AlignKeep, editor.AlignMax) }},
		{"nudge left", "< 1px", true, false, func() { s.nudge(-1, 0) }},
		{"nudge right", "1px >", true, false, func() { s.nudge(1, 0) }},
		{"nudge up", "^ 1px", true, false, func() { s.nudge(0, -1) }},
		{"nudge down", "v 1px", true, false, func() { s.nudge(0, 1) }},
		{"select all", "Sel all", true, false, s.selectAll},
		{"invert selection", "Invert", v.sel != nil, false, s.invertSelection},
		{"autocrop", "Autocrop", true, false, s.autocrop},
		{"copy", "Copy", v.selection() != nil, false, s.copySelection},
		{"cut", "Cut", v.selection() != nil, false, s.cutSelection},
		{"paste", "Paste", v.hasClip(), false, s.pasteClip},
		{"duplicate", "Dupl", v.selection() != nil, false, s.duplicateSelection},
		{"resize canvas", "Resize", true, false, s.askResize},
		{"scale image", "Scale", true, false, s.askScale},
		{"export", "Export", true, false, s.askExport},
		{"export again", "Re-export", true, false, func() { s.exportVimgPNG() }},
		{"brush smaller", "Brush -", s.brush().Size > 1, false, func() { s.brushSize(-1) }},
		{"brush size", fmt.Sprintf("Size %d", s.brush().Size), true, false, func() { s.brushSize(1 - s.brush().Size) }},
		{"brush bigger", "Brush +", s.brush().Size < editor.MaxBrush, false, func() { s.brushSize(1) }},
		{"brush round", "Round", s.brush().Round, true, s.toggleRound},
		{"pixel perfect", "Perfect", s.brush().Perfect, true, s.togglePerfect},
		{"symmetry", "Sym: " + s.brush().Sym.String(), s.brush().Sym != editor.SymNone, true, s.cycleSymmetry},
		{"dither", "Dither", s.vimgPrefs.Dither, true, s.toggleDither},
		{"fill shapes", "Fill", v.filled, true, func() { v.filled = !v.filled; v.cancelDrag() }},
		{"grid", "Grid", v.grid, true, func() { v.grid = !v.grid }},
		{"grid settings", "Grid...", true, false, s.askGrid},
		{"onion", "Onion", v.onion, true, func() { v.onion = !v.onion }},
		{"tile view", "Tile", s.tileOn(), true, s.toggleTile},
		{"wrap draw", "Wrap", s.vimgPrefs.WrapDraw, true, s.toggleWrap},
		{"zoom out", "Zoom -", v.zoom > vimgMinZoom, false, func() { s.zoomStep(1 / vimgZoomStep) }},
		{"zoom fit", zoomLabel(v.zoom), true, false, func() { v.cycleZoom(s.tl.Canvas) }},
		{"zoom in", "Zoom +", v.zoom < vimgMaxZoom, false, func() { s.zoomStep(vimgZoomStep) }},
	}
	// A strip of buttons that scrolls sideways like the palette: the same
	// drag, acceleration and coasting. The buttons run down the rows first, so
	// related ones stay together.
	const bar, minH, cellW = 4, 44, 76
	rows := min(max((c.Dy()-bar+tgap)/(minH+tgap), 1), 3)
	cellH := min((c.Dy()-bar-(rows-1)*tgap)/rows, 56)
	gridH := rows*cellH + (rows-1)*tgap
	cols := (len(items) + rows - 1) / rows
	content := cols*(cellW+tgap) - tgap
	zone := image.Rect(c.Min.X, c.Min.Y, c.Max.X, c.Min.Y+gridH)
	off := s.scrollStep("more", &v.moreScr, moreScroll, zone, true, content-zone.Dx())
	u := s.ui
	for i, a := range items {
		x := zone.Min.X + (i/rows)*(cellW+tgap) - off
		if x >= zone.Max.X || x+cellW <= zone.Min.X {
			continue
		}
		y := zone.Min.Y + (i%rows)*(cellH+tgap)
		r := image.Rect(x, y, x+cellW, y+cellH)
		clip := r.Intersect(zone)
		s.reg("more "+a.name, clip)
		hover := u.Hover(clip)
		if hover && u.Pressed && (a.enabled || a.toggle) && s.tapOK("more") {
			a.fn()
		}
		label := u.FitText(a.label, float64(cellW-8))
		on, enabled := a.toggle && a.enabled, a.enabled || a.toggle
		u.Emit(func(dst *ebiten.Image) {
			d := ui.Sub(dst, clip)
			fill := u.Theme.Button
			switch {
			case on:
				fill = color.RGBA{0x2f, 0x5f, 0x9e, 0xff}
			case hover && enabled:
				fill = u.Theme.ButtonHover
			}
			ui.FillRect(d, r, fill)
			ui.StrokeRect(d, r, u.Theme.Border)
			tc := u.Theme.Text
			if !enabled {
				tc = u.Theme.TextDim
			}
			u.DrawText(d, label, float64(r.Min.X)+(float64(cellW)-u.TextWidth(label))/2, float64(r.Min.Y+(cellH-ui.FontSize)/2-1), tc)
		})
	}
	s.scrollBar(image.Rect(zone.Min.X, zone.Max.Y+1, zone.Max.X, zone.Max.Y+3), off, content, true)
}

// ---- full pages ----

func (s *App) touchPage(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, u.Theme.Panel)
	c := r.Inset(8)
	switch v.tpage {
	case tpLayer:
		s.touchLayerForm(c)
	case tpFrame:
		s.touchFrameForm(c)
	case tpAnim:
		s.touchAnimForm(c)
	case tpAnimSteps:
		s.touchAnimSteps(c)
	case tpLayerOps:
		s.touchLayerOps(c)
	}
}

// formRow cuts the next row of a form from c.
type formRows struct {
	c image.Rectangle
	y int
	h int // row height; tActH when 0
}

func (f *formRows) next() image.Rectangle {
	h := f.h
	if h == 0 {
		h = tActH
	}
	r := image.Rect(f.c.Min.X, f.y, f.c.Max.X, f.y+h)
	f.y += h + tgap
	return r
}

func (s *App) done(r image.Rectangle) {
	if s.tbtn("done", r, "Done", true) {
		s.vimg.tpage = tpNone
	}
}

func (s *App) touchLayerForm(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	cur := v.layers()[v.layer]
	f := formRows{c: c, y: c.Min.Y}
	lbl := func(r image.Rectangle, t string) image.Rectangle {
		u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+72, r.Max.Y), t, u.Theme.TextDim)
		return image.Rect(r.Min.X+76, r.Min.Y, r.Max.X, r.Max.Y)
	}
	r := f.next()
	u.Text(image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Max.Y), fmt.Sprintf("Layer %d of frame %d", v.layer, v.frame), u.Theme.Text)
	r = lbl(f.next(), "Name")
	if t, ok := s.tfield(fmt.Sprintf("vimg.lname.%d.%d", v.frame, v.layer), r, cur.Name, false); ok {
		s.vimgFail(v.ed.RenameLayer(v.frame, v.layer, strings.TrimSpace(t)))
	}
	r = lbl(f.next(), "Opacity")
	r.Max.X = min(r.Max.X, r.Min.X+120)
	if t, ok := s.tfield(fmt.Sprintf("vimg.lop.%d.%d", v.frame, v.layer), r, strconv.Itoa(cur.Opacity), true); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			s.vimgFail(v.ed.SetLayerOpacity(v.frame, v.layer, min(max(n, 0), 255)))
		}
	}
	cells := layout.SplitX(f.next(), 2, tgap)
	if s.ttoggle("layer visible", cells[0], "Visible", cur.Visible) {
		s.vimgFail(v.ed.SetLayerVisible(v.frame, v.layer, !cur.Visible))
	}
	if s.tbtn("layer ops", cells[1], "Layer ops", true) {
		v.tpage = tpLayerOps
	}
	s.done(f.next())
}

// touchLayerOps is the page of the layer operations that combine or copy
// layers: merge down, flatten the frame, duplicate, copy to the next or the
// previous frame. The page stays open after an action (the result is in the
// status line); Done returns to the layers list.
func (s *App) touchLayerOps(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	ls := v.layers()
	f := formRows{c: c, y: c.Min.Y}
	u.Text(f.next(), fmt.Sprintf("Layer %d of frame %d", v.layer, v.frame), u.Theme.Text)
	row := func(name1, label1 string, en1 bool, fn1 func(), name2, label2 string, en2 bool, fn2 func()) {
		cells := layout.SplitX(f.next(), 2, tgap)
		if s.tbtn(name1, cells[0], label1, en1) {
			fn1()
		}
		if s.tbtn(name2, cells[1], label2, en2) {
			fn2()
		}
	}
	nf := len(v.ed.Doc.Frames)
	row("layer merge", "Merge down", v.layer > 0, s.mergeDown,
		"layer flatten", "Flatten", visibleLayers(ls) > 1, s.flattenFrame)
	row("layer dup", "Duplicate", len(ls) < vimg.MaxLayers, s.duplicateLayer,
		"layer to next", "To next frame", v.frame+1 < nf, func() { s.copyLayerToFrame(1) })
	row("layer to prev", "To prev frame", v.frame > 0, func() { s.copyLayerToFrame(-1) },
		"layer ops done", "Done", true, func() { v.tpage = tpNone })
}

func (s *App) touchFrameForm(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	f := formRows{c: c, y: c.Min.Y}
	r := f.next()
	u.Text(r, fmt.Sprintf("Frame %d of %d, %d layers", v.frame, len(d.Frames), len(d.Frames[v.frame].Layers)), u.Theme.Text)
	r = f.next()
	u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+72, r.Max.Y), "Name", u.Theme.TextDim)
	r.Min.X += 76
	if t, ok := s.tfield(fmt.Sprintf("vimg.fname.%d", v.frame), r, d.Frames[v.frame].Name, false); ok {
		s.vimgFail(v.ed.RenameFrame(v.frame, strings.TrimSpace(t)))
	}
	s.done(f.next())
}

func (s *App) touchAnimForm(c image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	if v.animFormFor == -2 {
		v.animName, v.animMs, v.animSeq, v.animFormFor = "anim", vimg.DefaultMs, "0", -1
	}
	f := formRows{c: c, y: c.Min.Y}
	lbl := func(t string) image.Rectangle {
		r := f.next()
		u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+56, r.Max.Y), t, u.Theme.TextDim)
		return image.Rect(r.Min.X+60, r.Min.Y, r.Max.X, r.Max.Y)
	}
	if t, ok := s.tfield("vimg.an.name", lbl("Name"), v.animName, false); ok {
		v.animName = strings.TrimSpace(t)
	}
	r := lbl("ms")
	r.Max.X = min(r.Max.X, r.Min.X+120)
	if t, ok := s.tfield("vimg.an.ms", r, strconv.Itoa(v.animMs), true); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			v.animMs = n
		}
	}
	if t, ok := s.tfield("vimg.an.seq", lbl("Steps"), v.animSeq, false); ok {
		v.animSeq = t
	}
	form := func() (vimg.Anim, bool) {
		seq, err := parseSeq(v.animSeq)
		if err != nil {
			s.Logf("Vimg: animation steps: %v", err)
			return vimg.Anim{}, false
		}
		return vimg.Anim{Name: v.animName, DurationMs: v.animMs, Frames: seq}, true
	}
	acts := layout.SplitX(f.next(), 3, tgap)
	if s.tbtn("anim all frames", acts[0], "All frames", true) {
		fs := make([]int, len(d.Frames))
		for i := range fs {
			fs[i] = i
		}
		v.animSeq = formatSeq(fs)
	}
	if s.tbtn("anim add", acts[1], "Add", len(d.Anims) < vimg.MaxAnims) {
		if v.animName == "" {
			v.animName = fmt.Sprintf("anim%d", len(d.Anims)+1)
		}
		if a, ok := form(); ok {
			if err := v.ed.AddAnim(a); err != nil {
				s.vimgFail(err)
			} else {
				v.selectAnim(len(d.Anims) - 1)
			}
		}
	}
	if s.tbtn("anim update", acts[2], "Update", v.animSel >= 0) {
		if a, ok := form(); ok {
			if err := v.ed.UpdateAnim(v.animSel, a); err != nil {
				s.vimgFail(err)
			} else {
				v.selectAnim(v.animSel)
			}
		}
	}
	footer := layout.SplitX(f.next(), 2, tgap)
	if s.tbtn("anim steps", footer[0], "Visual steps", v.animSel >= 0) {
		v.animStepSel, v.animStepPage, v.tpage = 0, 0, tpAnimSteps
	}
	s.done(footer[1])
}

// Sequence entries are distinct from source frames: a frame can occur more
// than once, and moving/removing a step never edits the underlying frame.
func (s *App) touchAnimSteps(c image.Rectangle) {
	v, u := &s.vimg, s.ui
	if v.animSel < 0 || v.animSel >= len(v.ed.Doc.Anims) {
		v.tpage = tpAnim
		return
	}
	a := v.ed.Doc.Anims[v.animSel]
	v.animStepSel = min(max(v.animStepSel, 0), len(a.Frames)-1)
	u.Text(image.Rect(c.Min.X, c.Min.Y, c.Max.X, c.Min.Y+36), u.FitText(a.Name+" • sequence (repeats allowed)", float64(c.Dx())), u.Theme.Text)
	y := c.Min.Y + 40
	steps := image.Rect(c.Min.X, y, c.Max.X, y+72)
	per := max((steps.Dx()+tgap)/(68+tgap), 1)
	navW := 0
	if len(a.Frames) > per {
		navW = 48
		per = max((steps.Dx()-2*navW+tgap)/(68+tgap), 1)
	}
	pages := max((len(a.Frames)+per-1)/per, 1)
	v.animStepPage = min(max(v.animStepPage, 0), pages-1)
	if navW > 0 {
		if s.tbtn("step prev", image.Rect(steps.Min.X, y, steps.Min.X+navW, y+72), "‹", v.animStepPage > 0) {
			v.animStepPage--
		}
		if s.tbtn("step next", image.Rect(steps.Max.X-navW, y, steps.Max.X, y+72), "›", v.animStepPage < pages-1) {
			v.animStepPage++
		}
	}
	grid := image.Rect(steps.Min.X+navW, y, steps.Max.X-navW, y+72)
	for k := 0; k < per; k++ {
		i := v.animStepPage*per + k
		if i >= len(a.Frames) {
			break
		}
		w := (grid.Dx() - (per-1)*tgap) / per
		r := image.Rect(grid.Min.X+k*(w+tgap), y, grid.Min.X+k*(w+tgap)+w, y+72)
		s.reg(fmt.Sprintf("step %d", i), r)
		f := v.ed.Doc.Frames[a.Frames[i]]
		if u.Hover(r) && u.Pressed && !v.refHoldConsumed {
			v.animStepSel = i
		}
		if s.tout.Active && s.tout.OnUI && s.tout.Origin.In(r) && !s.tout.Multi && s.tout.Scroll == (image.Point{}) {
			if v.refHoldFrame != f {
				v.refHoldFrame, v.refHoldStart = f, s.tclock
			}
			if !v.refHoldConsumed && s.tclock-v.refHoldStart >= .5 {
				v.openReferenceMenu(f, centerOf(r))
				v.refHoldConsumed = true
			}
		}
		s.drawFrameCell(r, r, a.Frames[i], i == v.animStepSel, false, false)
	}
	if s.tout.Released {
		v.refHoldFrame, v.refHoldConsumed = nil, false
	} else if !s.tout.Active && !v.refMenuOpen {
		v.refHoldFrame, v.refHoldConsumed = nil, false
	}
	y += 80
	u.Text(image.Rect(c.Min.X, y, c.Max.X, y+24), fmt.Sprintf("Step %d/%d → frame %d", v.animStepSel+1, len(a.Frames), a.Frames[min(v.animStepSel, len(a.Frames)-1)]), u.Theme.TextDim)
	y += 28
	for _, row := range [][]struct {
		name, label string
		enabled     bool
		edit        func([]int) []int
	}{
		{
			{"step add", "Add current", len(a.Frames) < vimg.MaxAnimSteps, func(fs []int) []int { return append(fs, v.frame) }},
			{"step repeat", "Repeat", len(a.Frames) < vimg.MaxAnimSteps, func(fs []int) []int {
				at := min(v.animStepSel+1, len(fs))
				return append(fs[:at], append([]int{fs[v.animStepSel]}, fs[at:]...)...)
			}},
			{"step remove", "Remove", len(a.Frames) > 1, func(fs []int) []int { return append(fs[:v.animStepSel], fs[v.animStepSel+1:]...) }},
		},
		{
			{"step left", "← Move", v.animStepSel > 0, func(fs []int) []int {
				fs[v.animStepSel], fs[v.animStepSel-1] = fs[v.animStepSel-1], fs[v.animStepSel]
				v.animStepSel--
				return fs
			}},
			{"step right", "Move →", v.animStepSel < len(a.Frames)-1, func(fs []int) []int {
				fs[v.animStepSel], fs[v.animStepSel+1] = fs[v.animStepSel+1], fs[v.animStepSel]
				v.animStepSel++
				return fs
			}},
			{"step back", "Done", true, nil},
		},
	} {
		cells := layout.SplitX(image.Rect(c.Min.X, y, c.Max.X, y+48), len(row), tgap)
		for i, action := range row {
			if s.tbtn(action.name, cells[i], action.label, action.enabled) {
				if action.edit == nil {
					v.tpage = tpAnim
				} else {
					a.Frames = action.edit(append([]int(nil), a.Frames...))
					s.vimgFail(v.ed.UpdateAnim(v.animSel, a))
					v.selectAnim(v.animSel)
					v.animStepSel = min(v.animStepSel, len(a.Frames)-1)
				}
			}
		}
		y += 52
	}
}

// touchToastRect is where messages appear in the touch interface: the top of
// the canvas (or page), clear of the panel.
func (s *App) touchToastRect(h int) (image.Rectangle, bool) {
	a := s.toastArea
	if !s.touchMode || !s.vimg.open() || a.Empty() {
		return image.Rectangle{}, false
	}
	if s.vimg.tpage != tpNone && s.vimg.tpage != tpColor {
		return image.Rectangle{}, true // forms hide messages; they show when the form closes
	}
	return image.Rect(a.Min.X+6, a.Min.Y+6, a.Max.X-6, a.Min.Y+6+h), true
}

var _ = time.Now
