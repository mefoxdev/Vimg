package app

import (
	"errors"
	"fmt"
	"github.com/mefoxdev/vide-formats/vimg"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/input"
	"github.com/mefoxdev/vimg/internal/layout"
)

// This file is the state and the logic of the Vimg panel that does not draw
// anything: tools, gestures, selection, color picker, view and playback. It
// is driven by vimg_ui.go (widgets, drawing) and tested without a window.

// Zoom limits and steps. The zoom is a factor (1 = 100%) and may be fractional;
// the canvas is drawn with the nearest-neighbor filter.
const (
	vimgMaxZoom   = 64
	vimgMinZoom   = 0.25
	vimgZoomStep  = 1.25 // the + and - buttons, the zoom tool
	vimgWheelZoom = 1.1  // Ctrl+wheel, per notch
)

// The 14 tools of the earlier editor. Each mouse button has its own tool.
type vimgTool int

const (
	toolPencil vimgTool = iota
	toolEraser
	toolFill
	toolPick // eyedropper
	toolLine
	toolRect
	toolEllipse
	toolTriangle
	toolSelRect
	toolSelEllipse
	toolWand
	toolSelColor
	toolMoveSel
	numVimgTools
)

var vimgToolNames = [numVimgTools]string{
	"Pencil", "Eraser", "Fill", "Eyedropper", "Line", "Rectangle", "Ellipse", "Triangle",
	"Select: rectangle", "Select: ellipse", "Magic wand", "Select: by color index",
	"Move selection",
}

var vimgToolHints = [numVimgTools]string{
	"Draw by dragging on the selected layer.",
	"Writes the transparent color (added to the palette if missing).",
	"Connected area of one color index, 4 neighbors.",
	"Picks the color of the pixel on the selected layer.",
	"Drag from the start to the end of the line.",
	"Drag a rectangle; Fill shapes switches outline / filled.",
	"Drag an ellipse; Fill shapes switches outline / filled.",
	"Drag a triangle; Fill shapes switches outline / filled.",
	"Selection of this frame and layer replaces the previous one.",
	"Selection of this frame and layer replaces the previous one.",
	"Selects the connected area of one color index.",
	"All pixels of one color index on the layer, connected or not.",
	"Drag the selection; it is clipped by the image edges.",
}

// wraps reports the tools whose strokes wrap around the edges in wrap draw.
func (t vimgTool) wraps() bool { return t == toolPencil || t == toolEraser || t == toolLine }

func (t vimgTool) isShape() bool { return t >= toolLine && t <= toolTriangle }
func (t vimgTool) isSelect() bool {
	return t == toolSelRect || t == toolSelEllipse
}

// vimgPrefs are the settings shared by all images and kept between sessions.
type vimgPrefs struct {
	// NoInvertScroll turns off the default: the wheel/touchpad pans by the
	// negative scroll delta. (A negative flag so that the zero value is the
	// default.)
	NoInvertScroll bool `json:"no_invert_scroll"`
	// Layout is the layout preference ("auto", "horizontal", "vertical",
	// "combined"); empty means auto.
	Layout string `json:"layout,omitempty"`
	// IconStyle is the look of the tool icons: "classic" (the default),
	// "pixel16" or "pixel32".
	IconStyle string `json:"icon_style,omitempty"`
	// Export is the last export options (Ctrl+E repeats them).
	Export exportPrefs `json:"export"`
	// Brush is the brush of pencil, eraser, line and outlines (size, shape,
	// pixel-perfect, symmetry); Dither makes filled shapes a checkerboard.
	// View state: not part of the document and not in undo.
	Brush  editor.Brush `json:"brush"`
	Dither bool         `json:"dither,omitempty"`
	// Tile shows the frame repeated 3x3 around the canvas; WrapDraw makes
	// pencil, eraser and line wrap around the canvas edges (view state).
	Tile     bool `json:"tile,omitempty"`
	WrapDraw bool `json:"wrap_draw,omitempty"`
	// GridSize is the grid cell in pixels (1..64, 0 means 1); GridMajor
	// draws a stronger line every N cells (0 = none, up to 64).
	GridSize  int `json:"grid_size,omitempty"`
	GridMajor int `json:"grid_major,omitempty"`
	// Recent lists the files used last, newest first.
	Recent []string `json:"recent,omitempty"`
	// RecentDocs lists documents of the system picker (Android), newest first.
	RecentDocs []recentDoc `json:"recent_docs,omitempty"`
}

type vimgGesture int

const (
	gestIdle vimgGesture = iota
	gestPaint
	gestPan
	// gestBlocked: something interrupted a drag (scroll, a dialog, undo...):
	// the pointer must be released and pressed again before it paints.
	gestBlocked
)

// vimgDrag is the tool gesture in progress.
type vimgDrag struct {
	button      int // 0 left, 1 right
	tool        vimgTool
	start, end  [2]int
	stroke      *editor.Stroke
	erase       int // palette index the eraser writes
	ctrl, shift bool
}

// vimgState is the state of the Vimg panel: one open document at a time.
type vimgState struct {
	path       string // open document file; "" for an image not saved yet
	uri        string // source document of the system picker (no local path); "" if none
	uriName    string // its display name
	title      string // name shown while path is empty
	suggest    string // file name offered by Save As (an imported PNG)
	sourceHash string // hash of the source at open/save; detects external file changes
	ed         *editor.Editor

	frame, layer int
	color        int // current palette index, for both buttons
	prevColor    int // the color selected before it: the second color of Dither
	picker       editor.ColorCandidate
	pickerHex    string
	pickerDrag   int // 0 none, 1 SV square, 2 hue bar, 3 alpha slider
	hexFocus     bool

	leftTool, rightTool vimgTool
	shapeMenuOpen       bool
	shapeMenuPos        image.Point
	filled              bool
	sel                 *editor.Selection
	clip                *editor.Clip // the selection clipboard (palette indices of this document)

	zoom        float64
	view        image.Rectangle // the canvas area of the last frame
	panX, panY  float64         // canvas center relative to the view center (pixels, fractions allowed)
	rotation    int             // view rotation in degrees, not part of the document
	gesture     vimgGesture
	gestButton  int // 0 left, 1 right, 2 middle (for pans)
	drag        *vimgDrag
	grid, onion bool
	// nil means the preceding frame; a pointer follows the same frame through
	// insertions and undo. A deleted reference falls back to Previous.
	reference       *vimg.Frame
	refMenuFrame    *vimg.Frame
	refMenuPos      image.Point
	refMenuOpen     bool
	refHoldStart    float64
	refHoldFrame    *vimg.Frame
	refHoldConsumed bool
	focus           bool
	sideScroll      int
	toolScroll      int
	sideScrollMax   int
	toolScrollMax   int
	frameScroll     int
	animScroll      int
	frameCounter    int
	lastCursor      image.Point
	tip             string // hint of the widget under the pointer, shown in the status line

	// animations and the preview player
	animSel      int    // selected animation, -1 none (kept in step with animSelName)
	animSelName  string // the index moves when others change, the name does not
	animSeen     vimg.Anim
	animName     string
	animMs       int
	animSeq      string // the sequence as text: "0, 1, 0"
	animFormFor  int
	animStepSel  int
	animStepPage int
	playing      bool
	playMs       int
	playAnim     int // animation index, -1 = all frames at 100 ms
	playAnimName string
	lastPlay     time.Time

	newW, newH string

	pending *vimgPending // a switch waiting for Save / Discard / Cancel
	force   bool         // set while a confirmed switch runs: do not ask again

	tab      layout.Tab // page of the tabbed panel (vertical and combined layouts)
	extraTab extraGroup // category of actions under the desktop tool grid

	// touch interface (see touch.go)
	ttab    layout.TTab    // current page of the touch panel
	tabScr  input.Scroller // horizontal scroll of the touch panel tabs
	tabSeen layout.TTab
	tpage   tPage  // full-page form shown instead of the canvas
	tpg     [5]int // current page of each paged list (palette, layers, frames, anims, more)
	tpgSeen [5]int // the item the page was last fitted to
	// scroll offsets (pixels) of the touch tool column and palette row, and the
	// tool / color (+1) last brought into view
	toolScr, clrScr   input.Scroller
	extraScr          [numExtraGroups]input.Scroller
	inspectorScr      [2]input.Scroller
	toolSeen, clrSeen int

	tex    vimgTextures
	thumbs map[*vimg.Frame]frameThumb
}

// vimgPending is an action (open another image, create one, convert a PNG)
// that would replace an image with unsaved changes. The panel asks the user.
// tPage is a full-page form of the touch interface.
type tPage int

const (
	tpNone      tPage = iota
	tpColor           // the color mixer in the (enlarged) panel; the canvas stays visible
	tpLayer           // layer name, opacity, visibility
	tpFrame           // frame name
	tpAnim            // animation form
	tpAnimSteps       // visual sequence editor
	tpLayerOps        // merge down, flatten, duplicate, copy to another frame
)

type vimgPending struct {
	what string
	run  func()
}

func (v *vimgState) open() bool { return v.ed != nil }

func (v *vimgState) dirty() bool { return v.ed != nil && v.ed.Hist.Dirty() }

// newVimgState starts the panel state for a document. old (may be the empty
// state) hands over the options that stay between images.
func newVimgState(path, title string, d *vimg.Doc, old *vimgState) vimgState {
	v := vimgState{path: path, title: title, ed: editor.NewEditor(d), zoom: 8, color: 1,
		leftTool: toolPencil, rightTool: toolEraser, grid: true,
		animSel: -1, playAnim: -1, animFormFor: -2, newW: "32", newH: "32", animMs: 100}
	if old != nil && old.open() {
		v.leftTool, v.rightTool, v.filled = old.leftTool, old.rightTool, old.filled
		v.grid, v.onion = old.grid, old.onion
	}
	v.ed.Hist.MarkSaved()
	if old != nil {
		v.tex = old.tex.shared()
		old.tex.freeDoc()
		old.freeThumbs()
	}
	if v.color >= len(d.Palette) {
		v.color = 0
	}
	v.selectColor(v.color)
	return v
}

// clamp keeps the selections valid after structural edits and undo.
func (v *vimgState) clamp() {
	if v.ed == nil {
		return
	}
	d := v.ed.Doc
	v.frame = min(max(v.frame, 0), len(d.Frames)-1)
	v.layer = min(max(v.layer, 0), len(d.Frames[v.frame].Layers)-1)
	if v.color >= len(d.Palette) {
		v.selectColor(0)
	}
	if v.sel != nil && !v.sel.Matches(d, v.frame, v.layer) {
		v.sel = nil
		v.cancelDrag()
	}
	v.syncAnim()
	if v.reference != nil && v.frameIndex(v.reference) < 0 {
		v.reference = nil
	}
	if v.refMenuOpen && v.frameIndex(v.refMenuFrame) < 0 {
		v.refMenuOpen = false
	}
	for f, thumb := range v.thumbs {
		if v.frameIndex(f) < 0 {
			thumb.img.Deallocate()
			delete(v.thumbs, f)
		}
	}
}

func (v *vimgState) frameIndex(f *vimg.Frame) int {
	if v.ed == nil || f == nil {
		return -1
	}
	for i, candidate := range v.ed.Doc.Frames {
		if candidate == f {
			return i
		}
	}
	return -1
}

func (v *vimgState) referenceIndex() int {
	if v.reference != nil {
		return v.frameIndex(v.reference)
	}
	if v.frame > 0 {
		return v.frame - 1
	}
	return -1
}

func animIndex(d *vimg.Doc, name string) int {
	for i, a := range d.Anims {
		if a.Name == name {
			return i
		}
	}
	return -1
}

// syncAnim re-finds the selected and the playing animation by name after any
// edit (frame delete, undo, redo, ...) and refills the form when the selected
// animation was changed behind its back.
func (v *vimgState) syncAnim() {
	d := v.ed.Doc
	if v.animSel >= 0 {
		i := animIndex(d, v.animSelName)
		if i < 0 {
			v.animSel = -1
		} else {
			v.animSel = i
			if a := d.Anims[i]; !animEqual(a, v.animSeen) {
				v.fillForm(a)
			}
		}
	}
	if v.playAnim >= 0 {
		if i := animIndex(d, v.playAnimName); i < 0 {
			v.playAnim = -1
			v.stopPlay()
		} else {
			v.playAnim = i
		}
	}
}

func animEqual(a, b vimg.Anim) bool {
	if a.Name != b.Name || a.DurationMs != b.DurationMs || len(a.Frames) != len(b.Frames) {
		return false
	}
	for i := range a.Frames {
		if a.Frames[i] != b.Frames[i] {
			return false
		}
	}
	return true
}

// selectAnim selects animation i and fills the form from it.
func (v *vimgState) selectAnim(i int) {
	a := v.ed.Doc.Anims[i]
	v.animSel, v.animSelName = i, a.Name
	v.fillForm(a)
}

func (v *vimgState) fillForm(a vimg.Anim) {
	v.animName, v.animMs, v.animSeq = a.Name, a.DurationMs, formatSeq(a.Frames)
	v.animSeen = vimg.Anim{Name: a.Name, DurationMs: a.DurationMs, Frames: append([]int(nil), a.Frames...)}
	v.animFormFor = 0
}

func formatSeq(fs []int) string {
	parts := make([]string, len(fs))
	for i, f := range fs {
		parts[i] = fmt.Sprint(f)
	}
	return strings.Join(parts, ", ")
}

// parseSeq reads "0, 1 ,2" (commas and/or spaces) into frame indices.
func parseSeq(s string) ([]int, error) {
	var out []int
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		var n int
		if _, err := fmt.Sscanf(f, "%d", &n); err != nil || fmt.Sprint(n) != f {
			return nil, fmt.Errorf("%q is not a frame number", f)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the sequence needs at least one frame")
	}
	return out, nil
}

// ---- layers and frames (selection state) ----

// layers returns the layer set of the current frame.
func (v *vimgState) layers() []*vimg.Layer { return v.ed.Doc.Frames[v.frame].Layers }

func (v *vimgState) selectLayer(i int) {
	if i != v.layer {
		v.cancelDrag()
		v.layer = i
		v.clamp()
	}
}

func (v *vimgState) selectFrame(i int) {
	i = min(max(i, 0), len(v.ed.Doc.Frames)-1)
	if i != v.frame {
		v.cancelDrag()
		v.frame, v.layer = i, 0 // each frame has its own layers: start at the bottom
		v.clamp()
	}
}

// ---- structure edits ----
//
// Adding or removing a layer or a frame renumbers what a selection points at,
// so these drop the selection first (as the earlier editor did). Undo and redo
// drop it too (vimgUndo, vimgRedo). Flip, Rot, Clear and Remove color act on
// the whole layer and ignore the selection; only the drawing tools, fill and
// moving honor it.

func (s *App) addLayer() {
	v := &s.vimg
	v.deselect()
	at := v.layer + 1
	if err := v.ed.AddLayer(v.frame, at, fmt.Sprintf("Layer %d", len(v.layers())+1)); err != nil {
		s.vimgFail(err)
		return
	}
	v.selectLayer(at)
}

func (s *App) deleteLayer() {
	v := &s.vimg
	v.deselect()
	s.vimgFail(v.ed.DeleteLayer(v.frame, v.layer))
	v.clamp()
}

// visibleLayers counts the visible layers of ls.
func visibleLayers(ls []*vimg.Layer) int {
	n := 0
	for _, l := range ls {
		if l.Visible {
			n++
		}
	}
	return n
}

// mergeDown merges the current layer into the one below it; the palette may
// get the colors the blend needs (see editor.MergeDown).
func (s *App) mergeDown() {
	v := &s.vimg
	v.deselect()
	n := len(v.ed.Doc.Palette)
	i, err := v.ed.MergeDown(v.frame, v.layer)
	if err != nil {
		s.vimgFail(err)
		return
	}
	v.layer = i
	v.clamp()
	if k := len(v.ed.Doc.Palette) - n; k > 0 {
		s.Logf("Merged down; %d new colors were added to the palette.", k)
	}
}

// flattenFrame merges all visible layers of the current frame into one.
func (s *App) flattenFrame() {
	v := &s.vimg
	v.deselect()
	n := len(v.ed.Doc.Palette)
	i, err := v.ed.FlattenFrame(v.frame)
	if err != nil {
		s.vimgFail(err)
		return
	}
	v.layer = i
	v.clamp()
	if k := len(v.ed.Doc.Palette) - n; k > 0 {
		s.Logf("Flattened; %d new colors were added to the palette.", k)
	}
}

// duplicateLayer puts a copy of the current layer right above it and selects it.
func (s *App) duplicateLayer() {
	v := &s.vimg
	v.deselect()
	i, err := v.ed.DuplicateLayer(v.frame, v.layer)
	if err != nil {
		s.vimgFail(err)
		return
	}
	v.selectLayer(i)
}

// copyLayerToFrame copies the current layer onto the top of the next (delta
// 1) or previous (delta -1) frame. The view stays where it is.
func (s *App) copyLayerToFrame(delta int) {
	v := &s.vimg
	v.deselect()
	dst := v.frame + delta
	if dst < 0 || dst >= len(v.ed.Doc.Frames) {
		s.Logf("Vimg: there is no frame %d.", dst)
		return
	}
	if _, err := v.ed.CopyLayerToFrame(v.frame, v.layer, dst); err != nil {
		s.vimgFail(err)
		return
	}
	s.Logf("Copied the layer to frame %d.", dst)
}

func (s *App) addFrame() {
	v := &s.vimg
	v.deselect()
	if err := v.ed.AddFrame(v.frame + 1); err != nil {
		s.vimgFail(err)
		return
	}
	v.selectFrame(v.frame + 1)
}

func (s *App) dupFrame() {
	v := &s.vimg
	v.deselect()
	if err := v.ed.DuplicateFrame(v.frame); err != nil {
		s.vimgFail(err)
		return
	}
	v.selectFrame(v.frame + 1)
}

func (s *App) deleteFrame() {
	v := &s.vimg
	v.deselect()
	s.vimgFail(v.ed.DeleteFrame(v.frame))
	v.stopPlay()
	v.clamp()
}

// ---- color ----

func (v *vimgState) selectedRGBA() color.NRGBA { return v.ed.Doc.Palette[v.color] }

// selectColor makes palette entry i the current color and resets the picker
// to it.
func (v *vimgState) selectColor(i int) {
	v.cancelDrag()
	if i != v.color {
		v.prevColor = v.color // the second color of dithered shapes
	}
	v.color = i
	v.cancelPicker()
}

func (v *vimgState) cancelPicker() {
	v.picker = editor.NewCandidate(v.selectedRGBA())
	v.pickerHex = vimg.FormatColor(v.selectedRGBA())
	v.pickerDrag = 0
}

func (v *vimgState) syncHex() { v.pickerHex = vimg.FormatColor(v.picker.RGBA()) }

// chooseCandidate makes c the current color: an existing palette entry is
// selected, otherwise c is appended to the palette (an undo step) and
// selected. A full palette refuses with an error and keeps the old color.
func (v *vimgState) chooseCandidate(c color.NRGBA) (bool, error) {
	if i := v.ed.Doc.FindColor(c); i >= 0 {
		v.selectColor(i)
		return true, nil
	}
	i, err := v.ed.AddColor(c)
	if err != nil {
		v.cancelPicker()
		return false, fmt.Errorf("The palette is full (256 colors): the new color was not added. Pick an existing swatch.")
	}
	v.cancelDrag()
	v.color = i
	v.picker = editor.NewCandidate(c)
	v.syncHex()
	return true, nil
}

// commitPicker applies the picker's hex text: called when a drag on the
// square, hue bar or alpha slider is released and when the hex field is
// confirmed. The hue is kept through gray and black.
func (v *vimgState) commitPicker() error {
	c, err := vimg.ParseColor(strings.TrimSpace(v.pickerHex))
	if err != nil {
		return err
	}
	cand := v.picker
	ok, err := v.chooseCandidate(c)
	if ok {
		v.picker = cand
		v.syncHex()
	}
	return err
}

// setHex takes a typed hex value: the picker follows it when it is valid.
func (v *vimgState) setHex(text string) {
	v.pickerHex = text
	if c, err := vimg.ParseColor(strings.TrimSpace(text)); err == nil {
		v.picker = editor.NewCandidate(c)
	}
}

// ---- view ----

// canvasRect is the screen rectangle of the image inside a view.
func (v *vimgState) canvasRect(view image.Rectangle) image.Rectangle {
	d := v.ed.Doc
	ox, oy := v.origin(view)
	x0, y0 := int(math.Floor(ox+0.5)), int(math.Floor(oy+0.5))
	w := max(int(math.Round(float64(d.W)*v.zoom)), 1)
	h := max(int(math.Round(float64(d.H)*v.zoom)), 1)
	return image.Rect(x0, y0, x0+w, y0+h)
}

// origin is the exact (fractional) screen position of the image's top-left
// corner; canvasRect rounds it.
func (v *vimgState) origin(view image.Rectangle) (ox, oy float64) {
	d := v.ed.Doc
	cx := float64(view.Min.X+view.Max.X)/2 + v.panX
	cy := float64(view.Min.Y+view.Max.Y)/2 + v.panY
	return cx - float64(d.W)*v.zoom/2, cy - float64(d.H)*v.zoom/2
}

// span is the screen coordinate where image pixel i starts, for an image whose
// edge is at origin. A screen pixel belongs to the image pixel under its
// center, which is how the nearest-neighbor filter draws it, so
// span(i) <= x < span(i+1) exactly when index(origin, x) == i.
func (v *vimgState) span(origin, i int) int {
	return origin + int(math.Ceil(float64(i)*v.zoom-0.5))
}

// index is the image pixel (not clamped) under the screen pixel x.
func (v *vimgState) index(origin, x int) int {
	return int(math.Floor((float64(x-origin) + 0.5) / v.zoom))
}

// pixelAt maps a screen point to a pixel; ok is false outside the image.
func (v *vimgState) pixelAt(rect image.Rectangle, p image.Point) (x, y int, ok bool) {
	d := v.ed.Doc
	if !p.In(rect) {
		return 0, 0, false
	}
	x = min(max(v.index(rect.Min.X, p.X), 0), d.W-1)
	y = min(max(v.index(rect.Min.Y, p.Y), 0), d.H-1)
	return x, y, true
}

// clampedPixel maps a point to the nearest pixel of the visible part of the
// image (a shape endpoint dragged outside stays on the edge).
func (v *vimgState) clampedPixel(rect, view image.Rectangle, p image.Point) (x, y int, ok bool) {
	if v.rotation != 0 {
		// The viewport is no longer axis-aligned in the drawing plane.
		view = rect
	}
	vis := rect.Intersect(view)
	if vis.Empty() {
		return 0, 0, false
	}
	p.X = min(max(p.X, vis.Min.X), vis.Max.X-1)
	p.Y = min(max(p.Y, vis.Min.Y), vis.Max.Y-1)
	return v.pixelAt(rect, p)
}

// clampZoom keeps a zoom inside the limits.
func clampZoom(z float64) float64 {
	if math.IsNaN(z) {
		return 1
	}
	return min(max(z, vimgMinZoom), vimgMaxZoom)
}

func (v *vimgState) setZoom(z float64) {
	z = clampZoom(z)
	if z != v.zoom {
		v.cancelDrag()
		v.zoom = z
	}
}

// centerView puts the image back in the middle of the view.
func (v *vimgState) centerView() {
	v.cancelDrag()
	v.panX, v.panY = 0, 0
	v.gesture = gestBlocked
}

// rotateView changes only the display orientation, never document pixels.
func (v *vimgState) rotateView(degrees int) {
	next := ((v.rotation+degrees)%360 + 360) % 360
	if next != v.rotation {
		v.cancelDrag()
		v.gesture = gestBlocked
		v.rotation = next
	}
}

// unrotatePoint maps the pointer back into the unrotated drawing plane.
func (v *vimgState) unrotatePoint(view image.Rectangle, p image.Point) image.Point {
	if v.rotation == 0 {
		return p
	}
	a := float64(v.rotation) * math.Pi / 180
	sin, cos := math.Sincos(a)
	cx := float64(view.Min.X+view.Max.X) / 2
	cy := float64(view.Min.Y+view.Max.Y) / 2
	dx, dy := float64(p.X)+0.5-cx, float64(p.Y)+0.5-cy
	return image.Pt(int(math.Floor(cx+dx*cos+dy*sin)), int(math.Floor(cy-dx*sin+dy*cos)))
}

// fitScale is the exact zoom at which the image just fits the view.
func (v *vimgState) fitScale(view image.Rectangle) float64 {
	d := v.ed.Doc
	return clampZoom(min(float64(view.Dx()-16)/float64(d.W), float64(view.Dy()-16)/float64(d.H)))
}

// fitZoom is what a new image opens with: the largest whole zoom at which it
// fits (the exact fit when it needs to be smaller than 100%).
func (v *vimgState) fitZoom(view image.Rectangle) {
	z := v.fitScale(view)
	if z >= 1 {
		z = math.Floor(z)
	}
	v.zoom = clampZoom(z)
	v.panX, v.panY = 0, 0
}

// cycleZoom is the tap on the zoom value: fit the window (exact), then 100%,
// then the largest whole zoom that fits, then fit again.
func (v *vimgState) cycleZoom(view image.Rectangle) {
	fit := v.fitScale(view)
	whole := clampZoom(math.Max(math.Floor(fit), 1))
	switch {
	case approx(v.zoom, fit):
		v.zoom = 1
	case approx(v.zoom, 1):
		v.zoom = whole
	default:
		v.zoom = fit
	}
	v.cancelDrag()
	v.panX, v.panY = 0, 0
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// ---- canvas gestures ----

// vimgPointer is the input of one frame for the canvas.
type vimgPointer struct {
	Pos      image.Point
	InView   bool    // the pointer is inside the canvas view
	Down     [3]bool // left, right, middle
	Pressed  [3]bool // went down this frame
	Released [3]bool // went up this frame
	Delta    image.Point
	Space    bool // Space held, no text field focused
	Shift    bool
	Ctrl     bool
	ScrollX  float64
	ScrollY  float64
}

func (v *vimgState) tool(button int) vimgTool {
	if button == 0 {
		return v.leftTool
	}
	return v.rightTool
}

func (v *vimgState) assignTool(button int, t vimgTool) {
	v.cancelDrag()
	if t < 0 || t >= numVimgTools { // e.g. the removed Pan/Zoom ids from an old value
		t = toolPencil
		if button != 0 {
			t = toolEraser
		}
	}
	if button == 0 {
		if v.leftTool != t {
			v.inspectorScr[0].Set(0, 0)
		}
		v.leftTool = t
	} else {
		if v.rightTool != t {
			v.inspectorScr[1].Set(0, 0)
		}
		v.rightTool = t
	}
}

// cancelDrag abandons the tool gesture in progress, undoing its preview, and
// requires a fresh press before painting again.
func (v *vimgState) cancelDrag() {
	if v.drag != nil && v.drag.stroke != nil {
		v.drag.stroke.Cancel()
	}
	v.drag = nil
	if v.gesture == gestPaint {
		v.gesture = gestBlocked
	}
}

// finishDrag commits an open stroke without ending the gesture.
func (v *vimgState) finishStroke() {
	if v.drag != nil && v.drag.stroke != nil {
		v.drag.stroke.Commit()
		v.drag.stroke = nil
	}
}

// canvasStep processes one frame of pointer input over a view. blocked is
// true while a question is open: nothing may be painted or navigated.
func (s *App) canvasStep(view image.Rectangle, in vimgPointer, blocked bool) {
	v := &s.vimg
	if !v.open() {
		return
	}
	v.view = view
	v.clamp()
	if blocked {
		v.cancelDrag()
		v.gesture = gestBlocked
	} else {
		if in.InView && (in.ScrollX != 0 || in.ScrollY != 0) {
			if in.Ctrl && in.Shift {
				wheel := in.ScrollY
				if wheel == 0 {
					wheel = in.ScrollX // some platforms report Shift+wheel horizontally
				}
				v.rotateView(int(math.Round(wheel / vimgScrollPx * 5)))
			} else if in.Ctrl {
				v.zoomAt(v.zoom*math.Pow(vimgWheelZoom, in.ScrollY/vimgScrollPx), v.unrotatePoint(view, in.Pos), view)
			} else {
				k := 1.0
				if !s.vimgPrefs.NoInvertScroll {
					k = -1
				}
				v.panX += float64(int(k * in.ScrollX))
				v.panY += float64(int(k * in.ScrollY))
			}
			v.cancelDrag()
		}
		// Space or the middle button may take over a brush stroke, never the reverse.
		if v.gesture == gestPaint && (in.Space || in.Down[2]) {
			v.cancelDrag()
			v.gesture, v.gestButton = gestPan, 0
			if in.Down[2] {
				v.gestButton = 2
			}
		}
		if v.gesture == gestPan {
			if in.Down[v.gestButton] || in.Released[v.gestButton] {
				if !in.Pressed[v.gestButton] { // the press frame's delta may include travel from outside
					v.panX += float64(in.Delta.X)
					v.panY += float64(in.Delta.Y)
				}
			}
			if !in.Down[v.gestButton] {
				v.gesture = gestBlocked
			}
		}
	}
	in.Pos = v.unrotatePoint(view, in.Pos)
	rect := v.canvasRect(view)
	if v.gesture == gestIdle && !blocked && in.InView {
		for _, b := range []int{2, 0, 1} {
			if !in.Pressed[b] {
				continue
			}
			t := v.tool(b)
			if s.touchMode {
				t = v.leftTool // a touch screen has one tool
			}
			switch {
			case b == 2 || (b == 0 && in.Space):
				v.gesture, v.gestButton = gestPan, b
			default:
				x, y, ok := v.pixelAt(rect, in.Pos)
				if !ok && s.wrapOn() && t.wraps() {
					x, y, ok = v.wrapPixel(rect, in.Pos) // a neighbour tile: paints wrapped
				}
				if ok {
					v.gesture = gestPaint
					s.startDrag(b, t, x, y, in)
				}
			}
			break
		}
	}
	if v.gesture == gestPaint && v.drag != nil {
		s.continueDrag(view, rect, in)
	}
	if !in.Down[0] && !in.Down[1] && !in.Down[2] {
		v.finishStroke()
		v.drag = nil
		v.gesture = gestIdle
	}
	v.lastCursor = in.Pos
}

func sign(f float64) int {
	if f < 0 {
		return -1
	}
	return 1
}

// startDrag handles the press of a tool button on pixel (x,y).
func (s *App) startDrag(button int, t vimgTool, x, y int, in vimgPointer) {
	v := &s.vimg
	d := &vimgDrag{button: button, tool: t, start: [2]int{x, y}, end: [2]int{x, y}}
	v.drag = d
	doc := v.ed.Doc
	switch t {
	case toolFill:
		if st, err := v.ed.BeginStroke(v.frame, v.layer, v.sel); err == nil {
			st.Fill(x, y, v.color)
			st.Commit()
		}
		v.drag = nil
	case toolWand:
		v.sel = editor.SelectWand(doc, v.frame, v.layer, x, y)
		v.drag = nil
	case toolSelColor:
		v.sel = editor.SelectColor(doc, v.frame, v.layer, x, y)
		v.drag = nil
	case toolPick:
		if i, ok := v.ed.Pick(v.frame, v.layer, x, y); ok {
			v.selectColor(i)
		}
		v.drag = nil
	case toolPencil, toolEraser, toolLine, toolRect, toolEllipse, toolTriangle:
		st, err := v.ed.BeginStroke(v.frame, v.layer, v.sel)
		if err != nil {
			s.Logf("Cannot draw: %v", err)
			v.drag = nil
			return
		}
		d.stroke = st
		st.SetBrush(s.brushFor(t))
		st.SetWrap(s.wrapOn() && t.wraps())
		if t == toolEraser {
			idx, err := st.EraseIndex()
			if err != nil {
				s.Logf("Eraser: the palette is full (256 colors) and has no fully transparent color.")
				st.Cancel()
				v.drag = nil
				return
			}
			d.erase = idx
		}
		d.ctrl, d.shift = in.Ctrl, in.Shift
		s.paintDrag(d)
	}
}

// paintDrag draws the current state of a drag into its stroke.
func (s *App) paintDrag(d *vimgDrag) {
	v := &s.vimg
	st := d.stroke
	switch d.tool {
	case toolPencil, toolEraser:
		c := v.color
		if d.tool == toolEraser {
			c = d.erase
		}
		st.Freehand(d.end[0], d.end[1], c)
	case toolLine, toolRect, toolEllipse, toolTriangle:
		x0, y0, x1, y1 := shapeBounds(d.start, d.end, d.tool, d.ctrl, d.shift)
		shape := editor.ShapeLine
		switch d.tool {
		case toolRect:
			shape = editor.ShapeRect
		case toolEllipse:
			shape = editor.ShapeEllipse
		case toolTriangle:
			shape = editor.ShapeTriangle
		}
		fill := s.fillStyle()
		if d.tool == toolLine {
			fill = editor.FillNone
		}
		st.Reset()
		st.ShapeFill(shape, fill, x0, y0, x1, y1, v.color, v.secondary())
	}
}

// Ctrl grows shapes around the initial point; Shift constrains rectangles and
// ellipses to a square, triangles to an equilateral ratio, and lines to 45° steps.
func shapeBounds(start, end [2]int, tool vimgTool, ctrl, shift bool) (x0, y0, x1, y1 int) {
	dx, dy := end[0]-start[0], end[1]-start[1]
	if shift {
		if tool == toolLine {
			switch {
			case absInt(dx)*2 < absInt(dy):
				dx = 0
			case absInt(dy)*2 < absInt(dx):
				dy = 0
			default:
				n := max(absInt(dx), absInt(dy))
				dx, dy = signInt(dx)*n, signInt(dy)*n
			}
		} else if tool == toolTriangle {
			// A triangle's base spans the box width and its height is
			// sqrt(3)/2 of that width. Expand to contain the dragged extent.
			n := max(absInt(dx), int(math.Ceil(float64(absInt(dy))*2/math.Sqrt(3))))
			dx, dy = signInt(dx)*n, signInt(dy)*int(math.Round(float64(n)*math.Sqrt(3)/2))
		} else {
			n := max(absInt(dx), absInt(dy))
			dx, dy = signInt(dx)*n, signInt(dy)*n
		}
	}
	x0, y0, x1, y1 = start[0], start[1], start[0]+dx, start[1]+dy
	if ctrl {
		x0 -= dx
		y0 -= dy
	}
	return
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
func signInt(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

// continueDrag follows the pointer while a tool button is held and finishes
// the gesture when it is released.
func (s *App) continueDrag(view, rect image.Rectangle, in vimgPointer) {
	v := &s.vimg
	d := v.drag
	if d.stroke == nil && !(d.tool == toolMoveSel || d.tool.isSelect()) {
		// the stroke was committed under the gesture (a save): start afresh
		v.drag = nil
		v.gesture = gestBlocked
		return
	}
	released := in.Released[d.button]
	switch d.tool {
	case toolPencil, toolEraser:
		x, y, ok := v.pixelAt(rect, in.Pos)
		if !ok && s.wrapOn() {
			x, y, ok = v.wrapPixel(rect, in.Pos)
		}
		if ok && in.InView {
			d.end = [2]int{x, y}
			s.paintDrag(d)
		} else {
			d.stroke.FreehandBreak() // left the canvas: do not connect to the re-entry point
		}
	default:
		// Shapes, selections and moves: the endpoint is clamped to the visible
		// image, also on a release outside it.
		if x, y, ok := v.clampedPixel(rect, view, in.Pos); ok {
			d.end = [2]int{x, y}
		}
		if d.tool == toolLine && s.wrapOn() { // the line may run into the neighbour tiles
			if x, y, ok := v.wrapPixel(rect, in.Pos); ok && in.InView {
				d.end = [2]int{x, y}
			}
		}
		if d.stroke != nil {
			d.ctrl, d.shift = in.Ctrl, in.Shift
			s.paintDrag(d)
		}
	}
	if !released {
		return
	}
	switch {
	case d.tool.isSelect():
		kind := editor.SelectRect
		if d.tool == toolSelEllipse {
			kind = editor.SelectEllipse
		}
		v.sel = editor.SelectRegion(v.ed.Doc, kind, v.frame, v.layer, d.start[0], d.start[1], d.end[0], d.end[1])
	case d.tool == toolMoveSel:
		if v.sel != nil {
			moved, err := v.ed.MoveSelection(v.sel, d.end[0]-d.start[0], d.end[1]-d.start[1])
			if err != nil {
				s.Logf("Move: the palette needs a fully transparent color (use the eraser once, or add one).")
			} else {
				v.sel = moved
			}
		}
	}
	v.finishStroke()
	v.drag = nil
	v.gesture = gestBlocked // until every button is up
}

// deselect drops the selection (view state: not an undo step).
func (v *vimgState) deselect() {
	v.cancelDrag()
	v.sel = nil
}

// cropToSelection crops every frame and layer to the rectangular selection.
func (s *App) cropToSelection() bool {
	v := &s.vimg
	v.cancelDrag()
	if v.sel == nil || !v.sel.Matches(v.ed.Doc, v.frame, v.layer) {
		return false
	}
	ok, err := v.ed.Crop(v.sel)
	if err != nil {
		s.Logf("Crop: the selection must be a solid rectangle without gaps.")
		return false
	}
	if ok {
		v.sel = nil
		v.tex.freeDoc()
		v.clamp()
		v.panX, v.panY = 0, 0
	}
	return ok
}

// ---- aligning and moving (the selection if there is one, else the layer) ----

// alignOp aligns the selection, or the content of the layer, on both axes.
func (s *App) alignOp(ax, ay editor.AlignKind) {
	v := &s.vimg
	v.cancelDrag()
	sel, err := v.ed.Align(v.frame, v.layer, v.sel, ax, ay)
	s.afterMove(sel, err)
}

// nudge moves the selection, or the whole layer, by (dx,dy).
func (s *App) nudge(dx, dy int) {
	v := &s.vimg
	v.cancelDrag()
	sel, err := v.ed.Nudge(v.frame, v.layer, v.sel, dx, dy)
	s.afterMove(sel, err)
}

func (s *App) afterMove(sel *editor.Selection, err error) {
	if errors.Is(err, vimg.ErrNoClear) {
		s.Logf("Move: the palette needs a fully transparent color (use the eraser once, or add one).")
		return
	}
	if err != nil {
		s.vimgFail(err)
		return
	}
	s.vimg.sel = sel
}

// autocrop cuts the image to the box that holds everything visible.
func (s *App) autocrop() {
	v := &s.vimg
	v.cancelDrag()
	ok, err := v.ed.Autocrop()
	if err != nil {
		s.vimgFail(err)
		return
	}
	if !ok {
		s.Logf("Autocrop: nothing to cut.")
		return
	}
	v.sel = nil
	v.tex.freeDoc()
	v.clamp()
	v.panX, v.panY = 0, 0
}

func (s *App) selectAll() {
	v := &s.vimg
	v.cancelDrag()
	v.sel = editor.SelectAll(v.ed.Doc, v.frame, v.layer)
}

func (s *App) invertSelection() {
	v := &s.vimg
	v.cancelDrag()
	if v.sel != nil && v.sel.Matches(v.ed.Doc, v.frame, v.layer) {
		v.sel = v.sel.Invert()
	}
}

// ---- preview player ----

// previewFrame is the frame the preview shows.
func (v *vimgState) previewFrame() int {
	if !v.playing && v.playMs == 0 {
		return v.frame
	}
	d := v.ed.Doc
	if v.playAnim >= 0 && v.playAnim < len(d.Anims) {
		return d.AnimFrame(v.playAnim, v.playMs)
	}
	return (v.playMs / vimg.DefaultMs) % len(d.Frames)
}

// playStep advances the preview by dt milliseconds of real time.
func (v *vimgState) playStep(dt int) {
	if v.playing && v.ed != nil {
		v.playMs += dt
	}
}

func (v *vimgState) togglePlay(now time.Time) {
	if v.playing {
		v.playing = false
		return
	}
	v.playing, v.playMs, v.lastPlay = true, 0, now
}

// stopPlay stops the preview and returns it to the edited frame.
func (v *vimgState) stopPlay() { v.playing, v.playMs = false, 0 }

// zoomAt zooms to z keeping the image point under p (a screen point inside
// view) where it is.
func (v *vimgState) zoomAt(z float64, p image.Point, view image.Rectangle) {
	z = clampZoom(z)
	if z == v.zoom {
		return
	}
	// exact: the pan is fractional, so repeated small steps do not drift
	ox, oy := v.origin(view)
	fx := (float64(p.X) - ox) / v.zoom
	fy := (float64(p.Y) - oy) / v.zoom
	v.setZoom(z)
	nx, ny := v.origin(view)
	v.panX += float64(p.X) - fx*z - nx
	v.panY += float64(p.Y) - fy*z - ny
}
