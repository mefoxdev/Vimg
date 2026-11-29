package app

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The touch interface: a bar on top, the tools in a permanent column at the
// left edge, the canvas, and one low tab panel. Nothing scrolls. A list that is
// longer than the page is split into pages with previous / next buttons, and
// forms (color mixer, names, animations) are full pages that replace the canvas
// until they are closed.

const (
	tgap    = layout.TouchGap
	tNavW   = 44
	tActH   = 48
	tListIx = 2 // index of the first palette entry in the palette list (after Mix and All)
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

// drawTouchEditor draws the open image in the touch interface.
func (s *App) drawTouchEditor(size image.Point) {
	u, v := s.ui, &s.vimg
	s.targets = s.targets[:0]
	s.dragAreas = s.dragAreas[:0]
	tl := layout.ComputeTouch(size, s.pref, int(numVimgTools)+4)
	s.tl = tl
	canvas := tl.Canvas
	if v.tpage != tpNone {
		canvas = image.Rectangle{} // the canvas is not shown: nothing can start a stroke
	}
	s.lay = layout.Layout{OK: tl.OK, Kind: layout.Choose(size, s.pref), Dock: tl.Dock, Window: tl.Window, Bar: tl.Bar,
		Canvas: canvas, Tools: tl.Tools, Panel: tl.Panel, TabBar: tl.TabBar, Content: tl.Content}
	if !tl.OK {
		return
	}
	s.touchBar(tl.Bar)
	s.touchTools(tl)
	if v.tpage != tpNone {
		v.cancelDrag()
		v.gesture = gestBlocked
		s.toastArea = tl.Page
		s.touchPage(tl.Page)
	} else {
		s.toastArea = tl.Canvas
		s.touchPanel(tl)
		s.vimgCanvas(tl.Canvas)
	}
	if !u.Focused() && v.pending == nil && s.dlg == nil {
		s.vimgKeys()
	}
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

// touchTools is the tool column at the left edge.
func (s *App) touchTools(tl layout.TouchLayout) {
	u, v := s.ui, &s.vimg
	u.Fill(tl.Tools, u.Theme.Panel)
	n := int(numVimgTools) + 4
	cells := tl.ToolRects(n)
	icon := func(i int, ic vimgIcon, active, enabled bool, name string) bool {
		rr := cells[i]
		s.reg("tool "+name, rr)
		hover := u.Hover(rr) && enabled
		u.Emit(func(dst *ebiten.Image) {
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
			v.tex.icons.draw(dst, ic, rr, tc)
		})
		return hover && u.Pressed
	}
	for t := vimgTool(0); t < numVimgTools; t++ {
		if icon(int(t), vimgIcon(t), v.leftTool == t, true, vimgToolNames[t]) {
			v.tpage = tpNone
			v.assignTool(0, t)
			s.Logf("%s: %s", vimgToolNames[t], vimgToolHints[t])
		}
	}
	i := int(numVimgTools)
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

// touchColorTab shows the palette: Mix and All first, then the colors, in a
// grid that fits the page (cells shrink down to 32 before the grid is paged).
func (s *App) touchColorTab(c image.Rectangle) {
	v := &s.vimg
	d := v.ed.Doc
	n := len(d.Palette) + tListIx
	p := layout.FitPager(c, n, 32, 48, 2, tNavW)
	page := v.pageFor(0, v.color+tListIx, p.Pages)
	if v.tpg[0] < 0 {
		v.tpg[0] = p.PageOf(v.color + tListIx)
		page = v.tpg[0]
	}
	s.nav(0, "palette", p, page)
	u := s.ui
	for k := 0; k < p.Per; k++ {
		i := page*p.Per + k
		if i >= n {
			break
		}
		r := p.Rect(k, 2)
		switch {
		case i == 0:
			if s.tbtn("mix", r, "Mix", true) {
				v.cancelPicker()
				v.tpage = tpColor
			}
		case i == 1:
			if s.tbtn("all colors", r, "All", true) {
				v.tpage = tpPalette
				v.tpg[0] = -1
			}
		default:
			ci := i - tListIx
			s.reg(fmt.Sprintf("color %d", ci), r)
			col, sel := d.Palette[ci], ci == v.color
			if u.Hover(r) && u.Pressed {
				v.selectColor(ci)
			}
			u.Emit(func(dst *ebiten.Image) { vimgSwatchDraw(dst, r, col, sel) })
		}
	}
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
	v := &s.vimg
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
	s.chipList(2, "frame", rest, len(d.Frames), v.frame, 52, func(i int) (string, bool, color.RGBA) {
		var m color.RGBA
		if i == pf {
			m = markPlay
		} else if inAnim[i] {
			m = markAnim
		}
		return strconv.Itoa(i), false, m
	}, func(i int) {
		v.stopPlay()
		v.selectFrame(i)
	})
}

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
		{"grid", "Grid", v.grid, true, func() { v.grid = !v.grid }},
		{"onion", "Onion", v.onion, true, func() { v.onion = !v.onion }},
		{"zoom out", "Zoom -", v.zoom > vimgMinZoom, false, func() { s.zoomStep(1 / vimgZoomStep) }},
		{"zoom fit", zoomLabel(v.zoom), true, false, func() { v.cycleZoom(s.tl.Canvas) }},
		{"zoom in", "Zoom +", v.zoom < vimgMaxZoom, false, func() { s.zoomStep(vimgZoomStep) }},
	}
	p := layout.FitPager(c, len(items), 44, 56, tgap, tNavW)
	page := v.pageFor(4, 0, p.Pages)
	if v.tpg[4] < 0 {
		v.tpg[4], page = 0, 0
	}
	s.nav(4, "more", p, page)
	for k := 0; k < p.Per; k++ {
		i := page*p.Per + k
		if i >= len(items) {
			break
		}
		a, r := items[i], p.Rect(k, tgap)
		var hit bool
		switch {
		case a.toggle:
			hit = s.ttoggle(a.name, r, a.label, a.enabled)
		default:
			hit = s.tbtn(a.name, r, a.label, a.enabled)
		}
		if hit {
			a.fn()
		}
	}
}

// ---- full pages ----

func (s *App) touchPage(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	u.Fill(r, u.Theme.Panel)
	c := r.Inset(8)
	switch v.tpage {
	case tpColor:
		s.touchMixer(c)
	case tpPalette:
		s.touchAllColors(c)
	case tpLayer:
		s.touchLayerForm(c)
	case tpFrame:
		s.touchFrameForm(c)
	case tpAnim:
		s.touchAnimForm(c)
	}
}

// formRow cuts the next row of a form from c.
type formRows struct {
	c image.Rectangle
	y int
}

func (f *formRows) next() image.Rectangle {
	r := image.Rect(f.c.Min.X, f.y, f.c.Max.X, f.y+tActH)
	f.y += tActH + tgap
	return r
}

func (s *App) done(r image.Rectangle) {
	if s.tbtn("done", r, "Done", true) {
		s.vimg.tpage = tpNone
	}
}

func (s *App) touchAllColors(c image.Rectangle) {
	v := &s.vimg
	d := v.ed.Doc
	u := s.ui
	back := image.Rect(c.Min.X, c.Max.Y-tActH, c.Max.X, c.Max.Y)
	grid := image.Rect(c.Min.X, c.Min.Y, c.Max.X, back.Min.Y-tgap)
	n := len(d.Palette)
	p := layout.FitPager(grid, n, 32, 56, 2, tNavW)
	page := v.pageFor(0, v.color, p.Pages)
	if v.tpg[0] < 0 {
		v.tpg[0] = p.PageOf(v.color)
		page = v.tpg[0]
	}
	s.nav(0, "all", p, page)
	for k := 0; k < p.Per; k++ {
		i := page*p.Per + k
		if i >= n {
			break
		}
		r := p.Rect(k, 2)
		s.reg(fmt.Sprintf("color %d", i), r)
		col, sel := d.Palette[i], i == v.color
		if u.Hover(r) && u.Pressed {
			v.selectColor(i)
			v.tpage = tpNone
		}
		u.Emit(func(dst *ebiten.Image) { vimgSwatchDraw(dst, r, col, sel) })
	}
	s.done(back)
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
	if s.ttoggle("layer visible", f.next(), "Visible", cur.Visible) {
		s.vimgFail(v.ed.SetLayerVisible(v.frame, v.layer, !cur.Visible))
	}
	s.done(f.next())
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
	s.done(f.next())
}

// touchToastRect is where messages appear in the touch interface: the top of
// the canvas (or page), clear of the panel.
func (s *App) touchToastRect(h int) (image.Rectangle, bool) {
	a := s.toastArea
	if !s.touchMode || !s.vimg.open() || a.Empty() {
		return image.Rectangle{}, false
	}
	if s.vimg.tpage != tpNone {
		return image.Rectangle{}, true // forms hide messages; they show when the form closes
	}
	return image.Rect(a.Min.X+6, a.Min.Y+6, a.Max.X-6, a.Min.Y+6+h), true
}

var _ = time.Now
