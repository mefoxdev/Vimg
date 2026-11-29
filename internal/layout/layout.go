// Package layout decides how the Vimg window is divided into areas. It is
// pure geometry: no input, no drawing, no Ebitengine, so every rule is
// covered by plain tests.
//
// There are three layouts:
//
//   - Horizontal (desktop): a tool column on the left, the canvas, a side
//     column (preview, palette, layers) on the right, the timeline below.
//   - Vertical (phone): the canvas with one tabbed panel (Tools, Palette and
//     layers, Frames, Animations). The panel is under the canvas in portrait
//     and next to it in landscape.
//   - Combined (tablet and small windows): the tool column stays on the left,
//     the other panels are tabs. Like the vertical layout the tab panel is at
//     the right in landscape and at the bottom in portrait, so rotating the
//     device moves it.
//
// Choose picks the layout from the window size alone.
package layout

import (
	"image"
	"strings"
)

// Kind is one of the three layouts.
type Kind int

const (
	Horizontal Kind = iota
	Vertical
	Combined
)

func (k Kind) String() string {
	switch k {
	case Horizontal:
		return "horizontal"
	case Vertical:
		return "vertical"
	case Combined:
		return "combined"
	}
	return "?"
}

// Pref is the user's choice: Auto lets Choose decide by the window size.
type Pref int

const (
	Auto Pref = iota
	ForceHorizontal
	ForceVertical
	ForceCombined
)

var prefNames = [...]string{"auto", "horizontal", "vertical", "combined"}

func (p Pref) String() string {
	if p < 0 || int(p) >= len(prefNames) {
		return "auto"
	}
	return prefNames[p]
}

// ParsePref reads "auto", "horizontal", "vertical" or "combined" (any case);
// the empty string is auto.
func ParsePref(s string) (Pref, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return Auto, true
	}
	for i, n := range prefNames {
		if s == n {
			return Pref(i), true
		}
	}
	return Auto, false
}

// Next is the preference that follows p when the user cycles through them.
func (p Pref) Next() Pref { return Pref((int(p) + 1) % len(prefNames)) }

// Window size thresholds, in logical pixels.
const (
	// PhoneShort: a window whose shorter side is below this is a phone.
	PhoneShort = 520
	// DesktopW and DesktopH: the smallest window with the full horizontal layout.
	DesktopW = 960
	DesktopH = 540
	// DesktopAspect: the horizontal layout needs w >= h * DesktopAspect.
	DesktopAspect = 1.15
	// MinW and MinH: below this nothing useful fits.
	MinW = 300
	MinH = 300
)

// Choose picks the layout for a window of the given size. Rotating a device
// swaps the sides, so a tablet moves between horizontal (landscape) and
// combined (portrait) by itself.
func Choose(size image.Point, pref Pref) Kind {
	switch pref {
	case ForceHorizontal:
		return Horizontal
	case ForceVertical:
		return Vertical
	case ForceCombined:
		return Combined
	}
	w, h := size.X, size.Y
	if min(w, h) < PhoneShort {
		return Vertical
	}
	if w >= DesktopW && h >= DesktopH && float64(w) >= float64(h)*DesktopAspect {
		return Horizontal
	}
	return Combined
}

// Tab is a page of the tabbed panel.
type Tab int

const (
	TabTools  Tab = iota // the tool grid, layer operations, view options
	TabSide              // preview, palette with color picker, layers
	TabFrames            // frame list and playback
	TabAnims             // animations
)

var tabNames = [...]string{"Tools", "Palette", "Frames", "Anims"}

func (t Tab) String() string {
	if t < 0 || int(t) >= len(tabNames) {
		return "?"
	}
	return tabNames[t]
}

// Dock says where the tabbed panel sits.
type Dock int

const (
	DockNone   Dock = iota // Horizontal: no tabbed panel
	DockBottom             // under the canvas (portrait)
	DockRight              // right of the canvas (landscape)
)

// Metrics are the sizes the layout is built from; touch input uses bigger ones.
type Metrics struct {
	Bar      int // top bar height
	Tab      int // tab strip height
	ToolsW   int // tool column width (Horizontal, Combined)
	SideW    int // side column width (Horizontal)
	TimeH    int // timeline height (Horizontal)
	AnimsW   int // animations part of the timeline (Horizontal)
	PanelMin int // smallest tab panel size along its axis
}

// Mouse and Touch are the two standard metric sets.
var (
	Mouse = Metrics{Bar: 30, Tab: 28, ToolsW: 146, SideW: 236, TimeH: 150, AnimsW: 310, PanelMin: 200}
	Touch = Metrics{Bar: 44, Tab: 40, ToolsW: 196, SideW: 260, TimeH: 190, AnimsW: 310, PanelMin: 240}
)

// Layout is the result: rectangles in window coordinates. Rectangles that the
// layout does not use are empty.
type Layout struct {
	OK     bool // false if the window is too small for any layout
	Kind   Kind
	Dock   Dock
	Window image.Rectangle

	Bar    image.Rectangle
	Canvas image.Rectangle

	Tools image.Rectangle // fixed tool column (Horizontal, Combined)
	Side  image.Rectangle // fixed side column (Horizontal)

	Timeline, Frames, Anims image.Rectangle // Horizontal

	Panel   image.Rectangle // whole tabbed panel (Vertical, Combined)
	TabBar  image.Rectangle // strip of tab buttons, inside Panel
	Content image.Rectangle // page of the current tab, inside Panel
	Tabs    []Tab           // the tabs this layout offers, in order
}

// TabsFor lists the tabs a layout offers.
func TabsFor(k Kind) []Tab {
	switch k {
	case Vertical:
		return []Tab{TabTools, TabSide, TabFrames, TabAnims}
	case Combined:
		return []Tab{TabSide, TabFrames, TabAnims}
	}
	return nil
}

// ValidTab returns t if the layout offers it, else its first tab.
func ValidTab(k Kind, t Tab) Tab {
	tabs := TabsFor(k)
	for _, x := range tabs {
		if x == t {
			return t
		}
	}
	if len(tabs) > 0 {
		return tabs[0]
	}
	return t
}

// Compute divides a window of the given size.
func Compute(size image.Point, k Kind, m Metrics) Layout {
	win := image.Rectangle{Max: size}
	l := Layout{Kind: k, Window: win, Tabs: TabsFor(k)}
	if size.X < MinW || size.Y < MinH {
		return l
	}
	l.OK = true
	l.Bar = image.Rect(0, 0, size.X, m.Bar)
	body := image.Rect(0, m.Bar, size.X, size.Y)
	switch k {
	case Horizontal:
		timeH := min(m.TimeH, body.Dy()/2)
		l.Timeline = image.Rect(0, size.Y-timeH, size.X, size.Y)
		mid := image.Rect(0, body.Min.Y, size.X, l.Timeline.Min.Y)
		toolsW := min(m.ToolsW, mid.Dx()/4)
		sideW := min(m.SideW, mid.Dx()/3)
		l.Tools = image.Rect(0, mid.Min.Y, toolsW, mid.Max.Y)
		l.Side = image.Rect(mid.Max.X-sideW, mid.Min.Y, mid.Max.X, mid.Max.Y)
		l.Canvas = image.Rect(l.Tools.Max.X, mid.Min.Y, l.Side.Min.X, mid.Max.Y)
		animsW := min(m.AnimsW, l.Timeline.Dx()/2)
		l.Anims = image.Rect(size.X-animsW, l.Timeline.Min.Y, size.X, size.Y)
		l.Frames = image.Rect(0, l.Timeline.Min.Y, l.Anims.Min.X, size.Y)
	default:
		rest := body
		if k == Combined {
			toolsW := min(m.ToolsW, body.Dx()/3)
			l.Tools = image.Rect(0, body.Min.Y, toolsW, body.Max.Y)
			rest.Min.X = toolsW
		}
		if rest.Dx() > rest.Dy() || (k == Vertical && size.X > size.Y) {
			// landscape: the panel is at the right
			l.Dock = DockRight
			pw := panelSize(rest.Dx(), m.PanelMin, 0.42)
			l.Panel = image.Rect(rest.Max.X-pw, rest.Min.Y, rest.Max.X, rest.Max.Y)
			l.Canvas = image.Rect(rest.Min.X, rest.Min.Y, l.Panel.Min.X, rest.Max.Y)
		} else {
			l.Dock = DockBottom
			ph := panelSize(rest.Dy(), m.PanelMin, 0.45)
			l.Panel = image.Rect(rest.Min.X, rest.Max.Y-ph, rest.Max.X, rest.Max.Y)
			l.Canvas = image.Rect(rest.Min.X, rest.Min.Y, rest.Max.X, l.Panel.Min.Y)
		}
		l.TabBar = image.Rect(l.Panel.Min.X, l.Panel.Min.Y, l.Panel.Max.X, l.Panel.Min.Y+m.Tab)
		l.Content = image.Rect(l.Panel.Min.X, l.TabBar.Max.Y, l.Panel.Max.X, l.Panel.Max.Y)
	}
	return l
}

// panelSize is the panel's extent along its axis: a share of the room, but at
// least min and never more than leaves the canvas half of it.
func panelSize(room, minSize int, share float64) int {
	p := int(float64(room) * share)
	p = max(p, minSize)
	return min(p, room/2+room/8)
}

// TabRects splits the tab bar into one rectangle per tab, of equal width.
func TabRects(bar image.Rectangle, n int) []image.Rectangle {
	if n <= 0 {
		return nil
	}
	out := make([]image.Rectangle, n)
	for i := range out {
		x0 := bar.Min.X + bar.Dx()*i/n
		x1 := bar.Min.X + bar.Dx()*(i+1)/n
		out[i] = image.Rect(x0, bar.Min.Y, x1, bar.Max.Y)
	}
	return out
}

// ZoomCtl is the floating zoom control over the canvas: minus, the value
// (a tap on it switches fit / 100% / whole) and plus, in one row.
type ZoomCtl struct {
	Minus, Value, Plus image.Rectangle
}

// Bounds is the rectangle that holds the whole control.
func (z ZoomCtl) Bounds() image.Rectangle { return z.Minus.Union(z.Value).Union(z.Plus) }

// ZoomControl places the control in the bottom-right corner of the canvas,
// above the status line (status pixels at the bottom of the canvas). bottom,
// when above the canvas bottom, is the top edge of what covers the screen
// (the on-screen keyboard), in the same coordinates; the control stays above
// it. cell is the side of a button, valueW the width of the value cell. ok is
// false when the canvas is too small to hold the control.
func ZoomControl(canvas image.Rectangle, bottom, cell, valueW, margin, status int) (z ZoomCtl, ok bool) {
	w := 2*cell + valueW
	limit := canvas.Max.Y - status
	if bottom > 0 && bottom < canvas.Max.Y {
		limit = min(limit, bottom)
	}
	y1 := limit - margin
	y0 := y1 - cell
	x1 := canvas.Max.X - margin
	x0 := x1 - w
	if x0 < canvas.Min.X+margin || y0 < canvas.Min.Y+margin {
		return z, false
	}
	z.Minus = image.Rect(x0, y0, x0+cell, y1)
	z.Value = image.Rect(x0+cell, y0, x0+cell+valueW, y1)
	z.Plus = image.Rect(x0+cell+valueW, y0, x1, y1)
	return z, true
}
