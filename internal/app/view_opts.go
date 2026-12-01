package app

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/mefoxdev/vimg/internal/ui"
)

// View options: tile mode (the frame repeated 3x3, optionally with wrapping
// pencil/eraser/line) and the grid cell with major lines. They are view state
// kept in vimgPrefs (vimg.json): not part of the document, not in undo.

// maxGrid is the largest grid cell and major interval.
const maxGrid = 64

// tileDim is the opacity of the neighbour copies in tile mode: dimmed, so the
// real image (also outlined) stays distinguishable from its repeats.
const tileDim = 0.6

// gridSize is the grid cell in pixels (1..64).
func (s *App) gridSize() int { return min(max(s.vimgPrefs.GridSize, 1), maxGrid) }

// gridMajor is the number of cells between major lines (0 = none).
func (s *App) gridMajor() int { return min(max(s.vimgPrefs.GridMajor, 0), maxGrid) }

func (s *App) setGrid(size, major int) {
	s.vimgPrefs.GridSize = min(max(size, 1), maxGrid)
	s.vimgPrefs.GridMajor = min(max(major, 0), maxGrid)
	s.saveVimgPrefs()
}

func (s *App) tileOn() bool { return s.vimgPrefs.Tile }

// wrapOn reports whether strokes wrap: only meaningful together with tile mode.
func (s *App) wrapOn() bool { return s.vimgPrefs.Tile && s.vimgPrefs.WrapDraw }

func (s *App) toggleTile() {
	s.vimgPrefs.Tile = !s.vimgPrefs.Tile
	s.vimg.cancelDrag()
	s.saveVimgPrefs()
}

func (s *App) toggleWrap() {
	s.vimgPrefs.WrapDraw = !s.vimgPrefs.WrapDraw
	s.vimg.cancelDrag()
	s.saveVimgPrefs()
	if s.vimgPrefs.WrapDraw && !s.vimgPrefs.Tile {
		s.Logf("Wrap draw works in tile mode: turn Tile on.")
	}
}

// wrapPixel maps a screen point inside the 3x3 tile area around rect to the
// pixel coordinates relative to the real image (not clamped: -W..2W-1).
func (v *vimgState) wrapPixel(rect image.Rectangle, p image.Point) (x, y int, ok bool) {
	area := image.Rect(rect.Min.X-rect.Dx(), rect.Min.Y-rect.Dy(), rect.Max.X+rect.Dx(), rect.Max.Y+rect.Dy())
	if !p.In(area) {
		return 0, 0, false
	}
	d := v.ed.Doc
	x = min(max(v.index(rect.Min.X, p.X), -d.W), 2*d.W-1)
	y = min(max(v.index(rect.Min.Y, p.Y), -d.H), 2*d.H-1)
	return x, y, true
}

// gridLine says whether the grid line before pixel i (of n) is drawn, for a
// cell of gs pixels, and whether it is a major line (every major cells). The
// outer edge n is always a line.
func gridLine(i, n, gs, major int) (on, isMajor bool) {
	if gs < 1 || (i%gs != 0 && i != n) {
		return false, false
	}
	return true, major > 0 && i%(gs*major) == 0
}

func gridColor(major bool) color.RGBA {
	if major {
		return color.RGBA{0, 0, 0, 0xc0}
	}
	return color.RGBA{0, 0, 0, 0x50}
}

// ---- grid dialog ----

// askGrid opens the dialog of the grid cell and the major lines.
func (s *App) askGrid() {
	if s.dlg != nil {
		return
	}
	s.dlg = &dialog{kind: dlgGrid, w: strconv.Itoa(s.gridSize()), h: strconv.Itoa(s.gridMajor())}
}

// applyGrid reads the fields of the grid dialog; a bad number stays in the
// dialog as an error.
func (s *App) applyGrid() bool {
	d := s.dlg
	size, err1 := strconv.Atoi(strings.TrimSpace(d.w))
	major, err2 := strconv.Atoi(strings.TrimSpace(d.h))
	if err1 != nil || err2 != nil || size < 1 || size > maxGrid || major < 0 || major > maxGrid {
		d.err = "The cell must be 1..64 and the major interval 0..64 (0 = none)."
		return false
	}
	s.setGrid(size, major)
	s.vimg.grid = true
	s.closeDialog()
	return true
}

func (s *App) drawGrid(win image.Rectangle) {
	u, d := s.ui, s.dlg
	fieldH, btnH, fieldW := vimgFieldH, vimgBtnH, 64
	if s.touchMode {
		fieldH, btnH, fieldW = dlgBtnH(), dlgBtnH(), 96
	}
	b := box(win, 360, 44+2*(fieldH+8)+2*(ui.LineHeight+8)+btnH+4+30)
	body, back := s.dialogFrame(win, b, "Grid")
	if back {
		return
	}
	y := body.Min.Y + 10
	row := func(h int) image.Rectangle {
		r := image.Rect(body.Min.X+10, y, body.Max.X-10, y+h)
		y += h + 8
		return r
	}
	field := func(label, id string, val *string) {
		r := row(fieldH)
		u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+120, r.Max.Y), label, u.Theme.Text)
		if t, ok := u.Field(id, image.Rect(r.Min.X+124, r.Min.Y, r.Min.X+124+fieldW, r.Max.Y), *val, true); ok {
			*val = t
		}
	}
	field("Cell (px)", "vimg.gridCell", &d.w)
	field("Major every", "vimg.gridMajor", &d.h)
	u.Text(row(ui.LineHeight), u.FitText("Cell 1..64 pixels; major line every N cells (0 = none).", float64(body.Dx()-20)), u.Theme.TextDim)
	if d.err != "" {
		u.Text(row(ui.LineHeight), u.FitText(d.err, float64(body.Dx()-20)), color.RGBA{0xff, 0x9a, 0x7a, 0xff})
	} else {
		u.Text(row(ui.LineHeight), "The grid shows from zoom 4x (Grid toggle, G).", u.Theme.TextDim)
	}
	r := row(btnH + 4)
	half := (r.Dx() - 8) / 2
	if u.Button(image.Rect(r.Min.X, r.Min.Y, r.Min.X+half, r.Max.Y), "Apply", true) {
		s.applyGrid()
	}
	if u.Button(image.Rect(r.Min.X+half+8, r.Min.Y, r.Max.X, r.Max.Y), "Cancel", true) {
		s.closeDialog()
	}
	if s.escape() {
		s.closeDialog()
	}
}
