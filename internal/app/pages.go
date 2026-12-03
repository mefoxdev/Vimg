package app

import (
	"image"
	"os"

	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

// Touch mode has no floating windows: every dialog is a full-screen page with
// a Back button on top and big targets. The functions here are shared by the
// dialogs (dialog.go), the start screen and the Save / Discard / Cancel
// question.

// dlgBtnH is the height of buttons and rows on a touch page.
func dlgBtnH() int { return max(vimgBtnH+16, 52) }

// pageHeadH is the height of the header strip of a page.
func pageHeadH() int { return vimgIconBtn + 8 }

// pageHead fills the window with an opaque page and draws its header: a Back
// button and the title. It returns the area below the header and whether
// Back was pressed.
func (s *App) pageHead(win image.Rectangle, title string, backLabel string) (body image.Rectangle, back bool) {
	u := s.ui
	u.Fill(win, u.Theme.Bg)
	head := image.Rect(win.Min.X, win.Min.Y, win.Max.X, win.Min.Y+pageHeadH())
	u.Fill(head, u.Theme.PanelHead)
	u.Fill(image.Rect(head.Min.X, head.Max.Y-1, head.Max.X, head.Max.Y), u.Theme.Border)
	if backLabel != "" {
		bb := image.Rect(head.Min.X+6, head.Min.Y+4, head.Min.X+6+96, head.Max.Y-4)
		back = u.Button(bb, "< "+backLabel, true)
		u.Text(image.Rect(bb.Max.X+12, head.Min.Y, head.Max.X-8, head.Max.Y), u.FitText(title, float64(head.Max.X-bb.Max.X-20)), u.Theme.Text)
	} else {
		u.Text(image.Rect(head.Min.X+12, head.Min.Y, head.Max.X-8, head.Max.Y), u.FitText(title, float64(head.Dx()-20)), u.Theme.Text)
	}
	return image.Rect(win.Min.X, head.Max.Y, win.Max.X, win.Max.Y), back
}

// dialogFrame draws the frame of a dialog: a floating panel b on the desktop,
// a full-screen page with a Back button in touch mode. Back closes the dialog
// (reported so the caller stops drawing it).
func (s *App) dialogFrame(win, b image.Rectangle, title string) (body image.Rectangle, back bool) {
	if !s.touchMode {
		return s.ui.Panel(b, title), false
	}
	body, back = s.pageHead(win, title, "Back")
	if back {
		s.closeDialog()
		return body, true
	}
	return body.Inset(4), false
}

// drawAskPage is the Save / Discard / Cancel question as a page.
func (s *App) drawAskPage(win image.Rectangle) {
	u, v := s.ui, &s.vimg
	body, back := s.pageHead(win, "Unsaved changes", "Back")
	if back {
		s.vimgAnswer('c')
		return
	}
	pad := 12
	y := body.Min.Y + pad
	u.Text(image.Rect(body.Min.X+pad, y, body.Max.X-pad, y+ui.LineHeight), u.FitText(v.name()+" has unsaved changes.", float64(body.Dx()-2*pad)), u.Theme.Text)
	y += ui.LineHeight + 2
	u.Text(image.Rect(body.Min.X+pad, y, body.Max.X-pad, y+ui.LineHeight), u.FitText("Before "+v.pending.what+":", float64(body.Dx()-2*pad)), u.Theme.TextDim)
	y += ui.LineHeight + pad
	h := dlgBtnH()
	buttons := layout.SplitX(image.Rect(body.Min.X+pad, y, body.Max.X-pad, y+h), 3, 8)
	for i, it := range []struct {
		label  string
		choice rune
	}{{"Cancel", 'c'}, {"Discard", 'd'}, {"Save", 's'}} {
		if v.pending == nil {
			return
		}
		if u.Button(buttons[i], it.label, true) {
			s.vimgAnswer(it.choice)
		}
	}
}

// maxRecent is how many recently used files the start screen remembers.
const maxRecent = 8

// noteRecent puts file at the top of the recent list.
func (s *App) noteRecent(file string) {
	if file == "" || len(file) > 400 {
		return
	}
	list := []string{file}
	for _, f := range s.vimgPrefs.Recent {
		if f != file && len(list) < maxRecent {
			list = append(list, f)
		}
	}
	s.vimgPrefs.Recent = list
	s.recent = nil
	s.saveVimgPrefs()
}

// recentFiles returns the remembered files that still exist.
func (s *App) recentFiles() []string {
	var out []string
	for _, f := range s.vimgPrefs.Recent {
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			out = append(out, f)
		}
	}
	return out
}

// drawStartPage is the start screen of the touch version: Open, New and the
// recent files, on the whole screen.
func (s *App) drawStartPage(win image.Rectangle) {
	u := s.ui
	body, _ := s.pageHead(win, "Vimg - pixel-art editor", "")
	pad := 12
	h := dlgBtnH()
	y := body.Min.Y + pad
	half := (body.Dx() - 2*pad - 10) / 2
	open := image.Rect(body.Min.X+pad, y, body.Min.X+pad+half, y+h)
	nw := image.Rect(open.Max.X+10, y, body.Max.X-pad, y+h)
	if u.Button(open, "Open", s.dlg == nil) {
		s.askOpen()
	}
	if u.Button(nw, "New", s.dlg == nil) {
		s.askNew()
	}
	y += h + pad
	s.recentAge++
	if s.recent == nil || s.recentAge > 60 {
		s.recent, s.recentAge = s.recentItems(), 0
	}
	u.Text(image.Rect(body.Min.X+pad, y, body.Max.X-pad, y+ui.LineHeight), "Recent files", u.Theme.TextDim)
	y += ui.LineHeight + 4
	list := image.Rect(body.Min.X+pad, y, body.Max.X-pad, body.Max.Y-pad)
	if len(s.recent) == 0 {
		u.Text(image.Rect(list.Min.X, list.Min.Y, list.Max.X, list.Min.Y+ui.LineHeight), "Nothing yet. Open or create an image.", u.Theme.TextDim)
		return
	}
	rowH := h
	for i, f := range s.recent {
		r := image.Rect(list.Min.X, list.Min.Y+i*(rowH+6), list.Max.X, list.Min.Y+i*(rowH+6)+rowH)
		if r.Max.Y > list.Max.Y {
			break
		}
		if u.Button(r, u.FitText(f.label, float64(r.Dx()-16)), s.dlg == nil) {
			s.openRecent(f)
			return
		}
	}
}
