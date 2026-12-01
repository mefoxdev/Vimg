package app

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/editor"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The selection clipboard (Copy, Cut, Paste, Duplicate) and the whole-image
// size operations (Resize canvas, Scale image) with their dialogs.

// selection returns the selection if it belongs to the current layer.
func (v *vimgState) selection() *editor.Selection {
	if v.sel != nil && v.sel.Matches(v.ed.Doc, v.frame, v.layer) {
		return v.sel
	}
	return nil
}

func (v *vimgState) hasClip() bool { return v.clip != nil }

// copySelection puts the selected pixels of the layer in the clipboard.
func (s *App) copySelection() {
	v := &s.vimg
	v.cancelDrag()
	sel := v.selection()
	if sel == nil {
		s.Logf("Copy: select something first.")
		return
	}
	c, err := editor.Copy(v.ed.Doc, sel)
	if err != nil || c == nil {
		s.Logf("Copy: nothing is selected.")
		return
	}
	v.clip = c
	s.Logf("Copied %d×%d", c.W, c.H)
}

// cutSelection copies the selection and clears it to the transparent color.
func (s *App) cutSelection() {
	v := &s.vimg
	v.cancelDrag()
	sel := v.selection()
	if sel == nil {
		s.Logf("Cut: select something first.")
		return
	}
	c, err := v.ed.Cut(sel)
	switch {
	case errors.Is(err, vimg.ErrNoClear):
		s.Logf("Cut: the palette needs a fully transparent color (use the eraser once, or add one).")
	case err != nil:
		s.vimgFail(err)
	case c != nil:
		v.clip = c
		s.Logf("Cut %d×%d", c.W, c.H)
	}
}

// pasteClip puts the clipboard at the selection's corner, or else at the
// top-left of the visible canvas, selects it and arms the move tool.
func (s *App) pasteClip() {
	v := &s.vimg
	v.cancelDrag()
	if v.clip == nil {
		s.Logf("Paste: the clipboard is empty.")
		return
	}
	x, y := v.pasteOrigin()
	sel, err := v.ed.Paste(v.frame, v.layer, v.clip, x, y)
	if err != nil {
		s.Logf("Paste: %v", err)
		return
	}
	v.sel = sel
	v.assignTool(0, toolMoveSel)
}

// pasteOrigin is the pixel where a paste starts.
func (v *vimgState) pasteOrigin() (x, y int) {
	if sel := v.selection(); sel != nil {
		if x0, y0, _, _, ok := sel.Bounds(); ok {
			return x0, y0
		}
	}
	if !v.view.Empty() {
		if x, y, ok := v.clampedPixel(v.canvasRect(v.view), v.view, v.view.Min); ok {
			return x, y
		}
	}
	return 0, 0
}

// duplicateSelection copies the selected pixels next to the selection.
func (s *App) duplicateSelection() {
	v := &s.vimg
	v.cancelDrag()
	sel := v.selection()
	if sel == nil {
		s.Logf("Duplicate: select something first.")
		return
	}
	out, err := v.ed.Duplicate(sel)
	if err != nil {
		s.vimgFail(err)
		return
	}
	v.sel = out
	v.assignTool(0, toolMoveSel)
}

// afterResize refreshes the view state after the size of the image changed.
func (v *vimgState) afterResize() {
	v.sel = nil
	v.tex.freeDoc()
	v.clamp()
	v.panX, v.panY = 0, 0
}

// resizeCanvas changes the canvas size around an anchor, without scaling.
func (s *App) resizeCanvas(w, h int, a editor.Anchor) error {
	v := &s.vimg
	v.cancelDrag()
	ok, err := v.ed.ResizeCanvas(w, h, a)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the canvas already has this size")
	}
	v.afterResize()
	s.Logf("Canvas %d×%d", w, h)
	return nil
}

// scaleImage scales every frame and layer to w×h (nearest neighbor).
func (s *App) scaleImage(w, h int) error {
	v := &s.vimg
	v.cancelDrag()
	ok, err := v.ed.ScaleImage(w, h)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the image already has this size")
	}
	v.afterResize()
	s.Logf("Image scaled to %d×%d", w, h)
	return nil
}

// ---- the size dialogs ----

// anchorNames label the nine anchor buttons, row by row.
var anchorNames = [9]string{"TL", "T", "TR", "L", "C", "R", "BL", "B", "BR"}

var scalePresets = []struct {
	label    string
	mul, div int
}{{"×2", 2, 1}, {"×3", 3, 1}, {"×4", 4, 1}, {"÷2", 1, 2}}

func (s *App) askSize(kind dialogKind) {
	if s.dlg != nil || !s.vimg.open() {
		return
	}
	d := s.vimg.ed.Doc
	s.dlg = &dialog{kind: kind, w: strconv.Itoa(d.W), h: strconv.Itoa(d.H), anchor: int(editor.AnchorCenter)}
}

func (s *App) askResize() { s.askSize(dlgResize) }
func (s *App) askScale()  { s.askSize(dlgScale) }

// applySize runs the open Resize or Scale dialog with its fields. A refusal
// stays in the dialog (d.err) so the numbers can be fixed.
func (s *App) applySize() bool {
	d := s.dlg
	w, err1 := strconv.Atoi(strings.TrimSpace(d.w))
	h, err2 := strconv.Atoi(strings.TrimSpace(d.h))
	if err1 != nil || err2 != nil {
		d.err = "The size must be two whole numbers."
		return false
	}
	var err error
	if d.kind == dlgResize {
		err = s.resizeCanvas(w, h, editor.Anchor(d.anchor))
	} else {
		err = s.scaleImage(w, h)
	}
	if err != nil {
		d.err = err.Error()
		return false
	}
	s.closeDialog()
	return true
}

func (s *App) drawSize(win image.Rectangle) {
	u, v, d := s.ui, &s.vimg, s.dlg
	if !v.open() {
		s.closeDialog()
		return
	}
	resize := d.kind == dlgResize
	title, apply := "Scale image", "Scale"
	if resize {
		title, apply = "Resize canvas", "Resize"
	}
	fieldH, btnH, fieldW := vimgFieldH, vimgBtnH, 64
	if s.touchMode {
		fieldH, btnH, fieldW = dlgBtnH(), dlgBtnH(), 96
	}
	b := box(win, 360, 44+(fieldH+8)+3*(btnH+4)+2*(ui.LineHeight+8)+btnH+30)
	body, back := s.dialogFrame(win, b, title)
	if back {
		return
	}
	y := body.Min.Y + 10
	row := func(h int) image.Rectangle {
		r := image.Rect(body.Min.X+10, y, body.Max.X-10, y+h)
		y += h + 8
		return r
	}
	cur := v.ed.Doc
	r := row(fieldH)
	x := r.Min.X
	u.Text(image.Rect(x, r.Min.Y, x+54, r.Max.Y), "Size", u.Theme.Text)
	x += 58
	if t, ok := u.Field("vimg.sizeW", image.Rect(x, r.Min.Y, x+fieldW, r.Max.Y), d.w, true); ok {
		d.w = t
	}
	x += fieldW + 4
	u.Text(image.Rect(x, r.Min.Y, x+14, r.Max.Y), "×", u.Theme.TextDim)
	x += 18
	if t, ok := u.Field("vimg.sizeH", image.Rect(x, r.Min.Y, x+fieldW, r.Max.Y), d.h, true); ok {
		d.h = t
	}
	if resize {
		// the anchor: where the old content stays; 3×3 buttons
		u.Text(row(ui.LineHeight), "Anchor", u.Theme.TextDim)
		gw := (body.Dx() - 20 - 2*6) / 3
		gh := btnH
		for i, n := range anchorNames {
			cell := image.Rect(body.Min.X+10+(i%3)*(gw+6), y+(i/3)*(gh+4), body.Min.X+10+(i%3)*(gw+6)+gw, y+(i/3)*(gh+4)+gh)
			if u.Toggle(cell, n, i == d.anchor) {
				d.anchor = i
			}
		}
		y += 3*(gh+4) + 4
	} else {
		r = row(btnH)
		pw := (r.Dx() - (len(scalePresets)-1)*6) / len(scalePresets)
		for i, p := range scalePresets {
			pr := image.Rect(r.Min.X+i*(pw+6), r.Min.Y, r.Min.X+i*(pw+6)+pw, r.Max.Y)
			if u.Button(pr, p.label, true) {
				d.w = strconv.Itoa(max(cur.W*p.mul/p.div, 1))
				d.h = strconv.Itoa(max(cur.H*p.mul/p.div, 1))
			}
		}
	}
	hint := fmt.Sprintf("Now %d×%d. Max %d per side, %d pixels.", cur.W, cur.H, vimg.MaxSide, vimg.MaxPixels)
	u.Text(row(ui.LineHeight), u.FitText(hint, float64(body.Dx()-20)), u.Theme.TextDim)
	if d.err != "" {
		u.Text(row(ui.LineHeight), u.FitText(d.err, float64(body.Dx()-20)), color.RGBA{0xff, 0x9a, 0x7a, 0xff})
	} else if resize {
		u.Text(row(ui.LineHeight), "Cut or padded with the transparent color.", u.Theme.TextDim)
	} else {
		u.Text(row(ui.LineHeight), "Nearest neighbor: no new colors.", u.Theme.TextDim)
	}
	r = row(btnH + 4)
	half := (r.Dx() - 8) / 2
	if u.Button(image.Rect(r.Min.X, r.Min.Y, r.Min.X+half, r.Max.Y), apply, true) {
		s.applySize()
	}
	if u.Button(image.Rect(r.Min.X+half+8, r.Min.Y, r.Max.X, r.Max.Y), "Cancel", true) {
		s.closeDialog()
	}
	if s.escape() {
		s.closeDialog()
	}
}
