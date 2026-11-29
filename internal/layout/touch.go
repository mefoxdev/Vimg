package layout

import "image"

// The touch layout: a thin bar on top, a permanent tool column at the left
// edge, the canvas, and ONE low tab panel (under the canvas in portrait, at
// the right in landscape). Nothing in it scrolls: a page that has more than
// fits is split into pages with previous/next buttons (see Pager).

// TTab is a page of the touch panel.
type TTab int

const (
	TTColor  TTab = iota // current color, palette (paged), the color mixer
	TTLayers             // layers of the frame
	TTFrames             // frames and playback
	TTAnims              // animations
	TTMore               // layer operations and view options
	NumTTabs
)

var ttabNames = [...]string{"Color", "Layers", "Frames", "Anims", "More"}

func (t TTab) String() string {
	if t < 0 || t >= NumTTabs {
		return "?"
	}
	return ttabNames[t]
}

// Touch sizes, in logical pixels (about dp).
const (
	TouchBar     = 52 // top bar
	TouchTabH    = 48 // tab strip
	TouchTarget  = 48 // the finger target everything aims for
	TouchMinCell = 40 // smallest tool cell when the screen is tiny
	TouchGap     = 4
)

// TouchLayout is the result of ComputeTouch.
type TouchLayout struct {
	OK     bool
	Dock   Dock
	Window image.Rectangle
	Bar    image.Rectangle

	Tools    image.Rectangle // the left column, full height below the bar
	ToolCols int
	ToolCell int // square cell size
	Canvas   image.Rectangle

	Panel   image.Rectangle // tab strip + content
	TabBar  image.Rectangle
	Content image.Rectangle
	// Page is the area right of the tool column below the bar: full-page forms
	// (color mixer, name and animation forms) use it instead of the canvas.
	Page image.Rectangle
}

// ToolGrid picks the cell size and the number of columns of the tool column
// for n icons in a column of the given height: the biggest cell (48 down to
// 40) whose columns take at most 40% of the width.
func ToolGrid(w, h, n int) (cell, cols int) {
	for _, c := range []int{TouchTarget, 44, TouchMinCell} {
		rows := max(h/c, 1)
		cols = (n + rows - 1) / rows
		cell = c
		if cols*c*5 <= w*2 {
			return
		}
	}
	return
}

// ComputeTouch divides a window for touch use. pref only decides the side of
// the panel: ForceHorizontal puts it at the right, ForceVertical at the
// bottom, otherwise it follows the shape of the window.
func ComputeTouch(size image.Point, pref Pref, nTools int) TouchLayout {
	win := image.Rectangle{Max: size}
	l := TouchLayout{Window: win}
	if size.X < MinW || size.Y < MinH {
		return l
	}
	l.OK = true
	l.Bar = image.Rect(0, 0, size.X, TouchBar)
	bodyH := size.Y - TouchBar
	l.ToolCell, l.ToolCols = ToolGrid(size.X, bodyH, nTools)
	tw := l.ToolCols*l.ToolCell + (l.ToolCols+1)*0
	l.Tools = image.Rect(0, TouchBar, tw, size.Y)
	rest := image.Rect(tw, TouchBar, size.X, size.Y)
	l.Page = rest
	right := rest.Dx() > rest.Dy()*115/100
	switch pref {
	case ForceHorizontal:
		right = rest.Dx() >= 520 // a narrow screen has no room for a side panel
	case ForceVertical:
		right = false
	}
	if right {
		l.Dock = DockRight
		pw := min(max(rest.Dx()*38/100, 300), 380)
		pw = min(pw, rest.Dx()*60/100)
		l.Panel = image.Rect(rest.Max.X-pw, rest.Min.Y, rest.Max.X, rest.Max.Y)
		l.Canvas = image.Rect(rest.Min.X, rest.Min.Y, l.Panel.Min.X, rest.Max.Y)
	} else {
		l.Dock = DockBottom
		// at least the strip, a row of actions, a row of list items and the margins
		ph := max(size.Y/4, TouchTabH+2*TouchTarget+3*TouchGap)
		ph = min(ph, rest.Dy()/2)
		l.Panel = image.Rect(rest.Min.X, rest.Max.Y-ph, rest.Max.X, rest.Max.Y)
		l.Canvas = image.Rect(rest.Min.X, rest.Min.Y, rest.Max.X, l.Panel.Min.Y)
	}
	l.TabBar = image.Rect(l.Panel.Min.X, l.Panel.Min.Y, l.Panel.Max.X, l.Panel.Min.Y+TouchTabH)
	l.Content = image.Rect(l.Panel.Min.X, l.TabBar.Max.Y, l.Panel.Max.X, l.Panel.Max.Y)
	return l
}

// ToolRects returns the n cells of the tool column, column by column from the
// left, top to bottom in each.
func (l TouchLayout) ToolRects(n int) []image.Rectangle {
	out := make([]image.Rectangle, n)
	rows := max(l.Tools.Dy()/l.ToolCell, 1)
	for i := range out {
		cx, cy := i/rows, i%rows
		x, y := l.Tools.Min.X+cx*l.ToolCell, l.Tools.Min.Y+cy*l.ToolCell
		out[i] = image.Rect(x, y, x+l.ToolCell, y+l.ToolCell).Inset(1)
	}
	return out
}

// Pager is the geometry of a paged grid inside a rectangle: cells of one size,
// all items on one page when they fit, otherwise per-page cells and previous /
// next buttons at the two ends.
type Pager struct {
	Grid       image.Rectangle // where the cells are
	Prev, Next image.Rectangle // empty when everything fits
	Cell       image.Point
	Cols, Rows int
	Per        int // cells per page
	Pages      int
}

// FitPager lays n items out in r. The cells are as large as possible between
// maxCell and minCell (square when the shape allows) so that all items fit on
// one page; if even minCell is too small it keeps minCell and pages the items,
// reserving a navW wide button at each end. gap is the space between cells.
func FitPager(r image.Rectangle, n, minCell, maxCell, gap, navW int) Pager {
	fit := func(g image.Rectangle, c int) (cols, rows int) {
		cols, rows = (g.Dx()+gap)/(c+gap), (g.Dy()+gap)/(c+gap)
		return max(cols, 1), max(rows, 1)
	}
	for c := maxCell; c >= minCell; c-- {
		if cols, rows := fit(r, c); cols*rows >= n {
			return makePager(r, image.Rectangle{}, image.Rectangle{}, c, cols, rows, n, gap)
		}
	}
	g := image.Rect(r.Min.X+navW+gap, r.Min.Y, r.Max.X-navW-gap, r.Max.Y)
	if g.Dx() < minCell {
		g = r
	}
	cols, rows := fit(g, minCell)
	prev := image.Rect(r.Min.X, r.Min.Y, r.Min.X+navW, r.Max.Y)
	next := image.Rect(r.Max.X-navW, r.Min.Y, r.Max.X, r.Max.Y)
	return makePager(g, prev, next, minCell, cols, rows, n, gap)
}

func makePager(g, prev, next image.Rectangle, c, cols, rows, n, gap int) Pager {
	per := cols * rows
	// stretch the cells over the free width and height (a little), keeping them
	// at least c
	cw, ch := c, c
	if cols > 0 {
		cw = max((g.Dx()-(cols-1)*gap)/cols, c)
	}
	if rows > 0 {
		ch = max((g.Dy()-(rows-1)*gap)/rows, c)
	}
	return Pager{Grid: g, Prev: prev, Next: next, Cell: image.Pt(min(cw, c*3/2+1), min(ch, c*3/2+1)),
		Cols: cols, Rows: rows, Per: per, Pages: max((n+per-1)/per, 1)}
}

// Rect is the rectangle of the i-th item on its page (i counted from the first
// item of the page).
func (p Pager) Rect(i, gap int) image.Rectangle {
	cx, cy := i%p.Cols, i/p.Cols
	x := p.Grid.Min.X + cx*(p.Cell.X+gap)
	y := p.Grid.Min.Y + cy*(p.Cell.Y+gap)
	return image.Rect(x, y, x+p.Cell.X, y+p.Cell.Y)
}

// PageOf is the page that holds item i.
func (p Pager) PageOf(i int) int { return min(max(i/max(p.Per, 1), 0), p.Pages-1) }

// Split cuts a rectangle into n equal parts side by side with gap between them.
func SplitX(r image.Rectangle, n, gap int) []image.Rectangle {
	out := make([]image.Rectangle, n)
	w := (r.Dx() - (n-1)*gap) / n
	for i := range out {
		x := r.Min.X + i*(w+gap)
		out[i] = image.Rect(x, r.Min.Y, x+w, r.Max.Y)
	}
	return out
}

// ChipPager lays n list items (chips of at least w by h) out in r, rows of
// chips, stretched to the width. When they do not all fit it reserves a navW
// wide previous/next button at each end and pages them.
func ChipPager(r image.Rectangle, n, w, h, gap, navW int) Pager {
	h = min(h, r.Dy())
	g := r
	cols, rows := max((g.Dx()+gap)/(w+gap), 1), max((g.Dy()+gap)/(h+gap), 1)
	var prev, next image.Rectangle
	if cols*rows < n {
		g = image.Rect(r.Min.X+navW+gap, r.Min.Y, r.Max.X-navW-gap, r.Max.Y)
		cols, rows = max((g.Dx()+gap)/(w+gap), 1), max((g.Dy()+gap)/(h+gap), 1)
		prev = image.Rect(r.Min.X, r.Min.Y, r.Min.X+navW, r.Max.Y)
		next = image.Rect(r.Max.X-navW, r.Min.Y, r.Max.X, r.Max.Y)
	}
	per := cols * rows
	cw := max((g.Dx()-(cols-1)*gap)/cols, 1)
	return Pager{Grid: g, Prev: prev, Next: next, Cell: image.Pt(cw, h), Cols: cols, Rows: rows, Per: per,
		Pages: max((n+per-1)/per, 1)}
}
