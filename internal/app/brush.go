package app

import (
	"fmt"
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/ui"
)

// Brush options: size 1..16, square or round, pixel-perfect freehand, mirror
// symmetry and dithered shape fill. They are view state kept in vimgPrefs
// (vimg.json): not part of the document, not in undo. A stroke takes a copy
// when it starts.

// numToolExtras is the number of cells after the tools in the tool column:
// deselect, crop, fill shapes, center, round, pixel-perfect, symmetry, dither.
const numToolExtras = 8

// brush is the current brush (always valid).
func (s *App) brush() editor.Brush {
	return s.vimgPrefs.Brush.Normalized()
}

func (s *App) setBrush(b editor.Brush) {
	s.vimgPrefs.Brush = b.Normalized()
	s.saveVimgPrefs()
}

// brushSize changes the size by d, clamped to 1..editor.MaxBrush.
func (s *App) brushSize(d int) {
	b := s.brush()
	b.Size += d
	s.setBrush(b)
	s.Logf("Brush size %d", s.brush().Size)
}

func (s *App) toggleRound() {
	b := s.brush()
	b.Round = !b.Round
	s.setBrush(b)
}

func (s *App) togglePerfect() {
	b := s.brush()
	b.Perfect = !b.Perfect
	s.setBrush(b)
}

func (s *App) cycleSymmetry() {
	b := s.brush()
	b.Sym = b.Sym.Next()
	s.setBrush(b)
	s.Logf("Symmetry: %s", b.Sym)
}

func (s *App) toggleDither() {
	s.vimgPrefs.Dither = !s.vimgPrefs.Dither
	s.vimg.cancelDrag()
	s.saveVimgPrefs()
}

// brushFor is the brush a tool strokes with: pixel-perfect belongs to the
// pencil, and only at size 1 (the editor checks the size).
func (s *App) brushFor(t vimgTool) editor.Brush {
	b := s.brush()
	if t != toolPencil {
		b.Perfect = false
	}
	return b
}

// secondary is the second color of dithered shapes: the color selected before
// the current one, else the transparent color.
func (v *vimgState) secondary() int {
	d := v.ed.Doc
	if v.prevColor != v.color && v.prevColor >= 0 && v.prevColor < len(d.Palette) {
		return v.prevColor
	}
	if i := d.TransparentIndex(); i >= 0 && i != v.color {
		return i
	}
	return v.color
}

// fillStyle is how the shape tools fill: outline, solid or dither.
func (s *App) fillStyle() editor.FillStyle {
	switch {
	case !s.vimg.filled:
		return editor.FillNone
	case s.vimgPrefs.Dither:
		return editor.FillDither
	}
	return editor.FillSolid
}

// Tooltips of the brush buttons.
func (s *App) brushTips() (round, perfect, symm, dither string) {
	b := s.brush()
	shape := "square"
	if b.Round {
		shape = "round"
	}
	return fmt.Sprintf("Brush shape: %s (size %d). Click: square / round. [ and ] change the size (pencil, eraser, line, outlines).", shape, b.Size),
		"Pixel-perfect pencil: drops the corner pixel of L-shaped bends while drawing. Only at brush size 1.",
		fmt.Sprintf("Symmetry: %s. Click: Off, V (vertical axis), H (horizontal axis), Both. Mirrors pencil, eraser, line and shapes across the canvas center.", b.Sym),
		"Dither: filled rectangle and ellipse become a checkerboard of the current and the previous color (needs Fill shapes)."
}

// drawSymmetryAxes draws the mirror axes over the canvas (dst is the canvas
// area in logical pixels, vis the visible part of it).
func (v *vimgState) drawSymmetryAxes(img *ebiten.Image, dst, vis image.Rectangle, sym editor.Symmetry) {
	if sym == editor.SymNone {
		return
	}
	d := v.ed.Doc
	col := color.RGBA{0xff, 0x6a, 0xd5, 0xff}
	if sym&editor.SymV != 0 { // x -> W-1-x: the axis is between pixels (W even) or through a column
		x := (v.span(dst.Min.X, 0) + v.span(dst.Min.X, d.W)) / 2
		ui.FillRect(img, image.Rect(x, vis.Min.Y, x+1, vis.Max.Y), col)
	}
	if sym&editor.SymH != 0 {
		y := (v.span(dst.Min.Y, 0) + v.span(dst.Min.Y, d.H)) / 2
		ui.FillRect(img, image.Rect(vis.Min.X, y, vis.Max.X, y+1), col)
	}
}
