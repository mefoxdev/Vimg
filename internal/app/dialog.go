package app

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/ui"
)

// The modal dialogs: the main menu, "New image", and the file browser used to
// open and to save. A modal dialog takes all input; what is under it is drawn
// but does not react.

type dialogKind int

const (
	dlgMenu dialogKind = iota
	dlgNew
	dlgOpen
	dlgSaveAs
)

type dirEntry struct {
	name  string
	isDir bool
}

// maxDirEntries bounds a listing (a huge folder must not stall the UI).
const maxDirEntries = 2000

type dialog struct {
	kind dialogKind

	// browser
	dir     string
	entries []dirEntry
	scroll  int
	name    string // file name field (save)
	confirm string // path the user must confirm to overwrite
	after   func() // runs after a successful save
	err     string
}

func (s *App) askOpen() {
	if s.dlg != nil {
		return
	}
	if p := s.filePicker(); p != nil {
		s.pickOpenDoc(p)
		return
	}
	s.dlg = &dialog{kind: dlgOpen}
	s.dlg.setDir(s.startDir())
}

// askSaveAs opens the Save As dialog; after runs once the image is saved.
func (s *App) askSaveAs(after func()) {
	if s.dlg != nil || !s.vimg.open() {
		return
	}
	if p := s.filePicker(); p != nil {
		s.pickCreateDoc(p, after)
		return
	}
	d := &dialog{kind: dlgSaveAs, after: after}
	dir, name := s.startDir(), s.vimg.name()
	if p := s.vimg.path; p != "" {
		dir = filepath.Dir(p)
	} else if sg := s.vimg.suggest; sg != "" {
		dir, name = filepath.Dir(sg), filepath.Base(sg)
	}
	if !isVimgFile(name) {
		name = strings.TrimSuffix(name, filepath.Ext(name)) + vimg.Ext
	}
	if name == "untitled"+vimg.Ext || name == "untitled" {
		name = "sprite" + vimg.Ext
	}
	d.name = name
	d.setDir(dir)
	s.dlg = d
}

func (s *App) askNew() {
	if s.dlg != nil {
		return
	}
	s.dlg = &dialog{kind: dlgNew}
}

func (s *App) startDir() string {
	if s.dir != "" {
		return s.dir
	}
	return "."
}

// setDir lists dir (dirs first, then .vimg and .png files, by name).
func (d *dialog) setDir(dir string) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	d.dir, d.scroll, d.err, d.confirm = dir, 0, "", ""
	d.entries = d.entries[:0]
	list, err := os.ReadDir(dir)
	if err != nil {
		d.err = err.Error()
		return
	}
	for _, e := range list {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 { // a link to a folder is browsable
			if st, err := os.Stat(filepath.Join(dir, name)); err == nil && st.IsDir() {
				isDir = true
			}
		}
		if !isDir && !isVimgFile(name) && !(d.kind == dlgOpen && isPNGFile(name)) {
			continue
		}
		if len(d.entries) >= maxDirEntries {
			d.err = fmt.Sprintf("only the first %d entries are listed", maxDirEntries)
			break
		}
		d.entries = append(d.entries, dirEntry{name, isDir})
	}
	sort.SliceStable(d.entries, func(i, j int) bool {
		a, b := d.entries[i], d.entries[j]
		if a.isDir != b.isDir {
			return a.isDir
		}
		return strings.ToLower(a.name) < strings.ToLower(b.name)
	})
}

// drawDialog draws the open modal dialog over the window.
func (s *App) drawDialog(win image.Rectangle) {
	d := s.dlg
	if d == nil {
		return
	}
	u := s.ui
	if !s.touchMode {
		u.Fill(win, color.RGBA{0, 0, 0, 150})
	}
	switch d.kind {
	case dlgMenu:
		s.drawMenu(win)
	case dlgNew:
		s.drawNew(win)
	default:
		s.drawBrowser(win)
	}
	if u.Pressed || u.RightPressed {
		u.Pressed = false // the dialog consumed the click
	}
}

// box returns the rectangle of a dialog of about w×h, kept inside the window.
func box(win image.Rectangle, w, h int) image.Rectangle {
	w = min(w, win.Dx()-16)
	h = min(h, win.Dy()-16)
	x, y := win.Min.X+(win.Dx()-w)/2, win.Min.Y+(win.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

func (s *App) closeDialog() { s.dlg = nil }

// ---- menu ----

func (s *App) drawMenu(win image.Rectangle) {
	u, v := s.ui, &s.vimg
	rowH := vimgBtnH + 8
	if s.touchMode {
		rowH = max(min(dlgBtnH()+8, (win.Dy()-pageHeadH()-16)/7-4), vimgBtnH)
	}
	items := []struct {
		label string
		on    bool
		run   func()
		ok    bool
	}{
		{"Open...", false, s.askOpen, true},
		{"New...", false, s.askNew, true},
		{"Save", false, func() { s.saveVimg() }, v.open()},
		{"Save As...", false, func() { s.askSaveAs(nil) }, v.open()},
		{"Export PNG", false, func() { s.exportVimgPNG() }, v.open()},
		{"Export all frames as a sheet", v.sheet, func() { v.sheet = !v.sheet }, true},
		{"Layout: " + s.pref.String() + " (tap to change)", false, s.cycleLayout, true},
	}
	b := box(win, 340, 44+len(items)*(rowH+4)+8)
	body, back := s.dialogFrame(win, b, "Menu")
	if back {
		return
	}
	y := body.Min.Y + 6
	close := true
	for _, it := range items {
		r := image.Rect(body.Min.X+8, y, body.Max.X-8, y+rowH)
		y += rowH + 4
		var hit bool
		if it.on {
			hit = u.Toggle(r, it.label, true)
		} else {
			hit = u.Button(r, it.label, it.ok)
		}
		if hit && it.ok {
			closeFirst := it.label != "Export all frames as a sheet" && !strings.HasPrefix(it.label, "Layout")
			if closeFirst {
				s.closeDialog()
			}
			it.run()
			close = closeFirst
		}
	}
	if !s.touchMode && u.Pressed && !u.Hover(b) && close {
		s.closeDialog()
	}
	if s.escape() {
		s.closeDialog()
	}
}

// ---- new image ----

var newPresets = []int{16, 32, 64, 128}

func (s *App) drawNew(win image.Rectangle) {
	u, v := s.ui, &s.vimg
	b := box(win, 360, 230)
	body, back := s.dialogFrame(win, b, "New image")
	if back {
		return
	}
	fieldH, btnH, fieldW := vimgFieldH, vimgBtnH, 64
	if s.touchMode {
		fieldH, btnH, fieldW = dlgBtnH(), dlgBtnH(), 96
	}
	y := body.Min.Y + 10
	row := func(h int) image.Rectangle {
		r := image.Rect(body.Min.X+10, y, body.Max.X-10, y+h)
		y += h + 8
		return r
	}
	r := row(fieldH)
	x := r.Min.X
	u.Text(image.Rect(x, r.Min.Y, x+54, r.Max.Y), "Size", u.Theme.Text)
	x += 58
	if t, ok := u.Field("vimg.newW", image.Rect(x, r.Min.Y, x+fieldW, r.Max.Y), v.newW, true); ok {
		v.newW = t
	}
	x += fieldW + 4
	u.Text(image.Rect(x, r.Min.Y, x+14, r.Max.Y), "×", u.Theme.TextDim)
	x += 18
	if t, ok := u.Field("vimg.newH", image.Rect(x, r.Min.Y, x+fieldW, r.Max.Y), v.newH, true); ok {
		v.newH = t
	}
	r = row(btnH)
	pw := (r.Dx() - 3*6) / len(newPresets)
	for i, n := range newPresets {
		pr := image.Rect(r.Min.X+i*(pw+6), r.Min.Y, r.Min.X+i*(pw+6)+pw, r.Max.Y)
		if u.Button(pr, fmt.Sprintf("%d×%d", n, n), true) {
			v.newW, v.newH = strconv.Itoa(n), strconv.Itoa(n)
		}
	}
	u.Text(row(ui.LineHeight), fmt.Sprintf("1..%d per side, at most %d pixels in all.", vimg.MaxSide, vimg.MaxPixels), u.Theme.TextDim)
	r = row(btnH + 4)
	half := (r.Dx() - 8) / 2
	if u.Button(image.Rect(r.Min.X, r.Min.Y, r.Min.X+half, r.Max.Y), "Create", true) {
		w, err1 := strconv.Atoi(strings.TrimSpace(v.newW))
		h, err2 := strconv.Atoi(strings.TrimSpace(v.newH))
		if err1 != nil || err2 != nil {
			s.Logf("The size must be two whole numbers.")
		} else {
			s.closeDialog()
			if err := s.newImage(w, h); err != nil {
				s.Logf("Cannot create the image: %v", err)
			}
		}
	}
	if u.Button(image.Rect(r.Min.X+half+8, r.Min.Y, r.Max.X, r.Max.Y), "Cancel", true) {
		s.closeDialog()
	}
	if s.escape() {
		s.closeDialog()
	}
}

// escape reports an Escape press that no text field is using.
func (s *App) escape() bool {
	return !s.ui.Focused() && inpututil.IsKeyJustPressed(ebiten.KeyEscape)
}

// ---- file browser ----

func (s *App) drawBrowser(win image.Rectangle) {
	u := s.ui
	d := s.dlg
	save := d.kind == dlgSaveAs
	title := "Open a .vimg file or a PNG"
	if save {
		title = "Save as"
	}
	b := box(win, 560, 520)
	body, back := s.dialogFrame(win, b, title)
	if back {
		return
	}
	y := body.Min.Y + 6

	// path line with the Up button
	rowH := vimgBtnH
	if s.touchMode {
		rowH = dlgBtnH()
	}
	up := image.Rect(body.Min.X+8, y, body.Min.X+8+52, y+rowH)
	if u.Button(up, "Up", filepath.Dir(d.dir) != d.dir) {
		d.setDir(filepath.Dir(d.dir))
	}
	home := image.Rect(up.Max.X+4, y, up.Max.X+4+60, y+rowH)
	if u.Button(home, "Home", true) {
		if h, err := os.UserHomeDir(); err == nil {
			d.setDir(h)
		}
	}
	u.Text(image.Rect(home.Max.X+8, y, body.Max.X-8, y+rowH), u.FitText(d.dir, float64(body.Max.X-8-home.Max.X-8)), u.Theme.TextDim)
	y += rowH + 6

	// bottom area: name field and buttons (save) or just Cancel
	bottomH := rowH + 8
	if save {
		bottomH += rowH + 8
	}
	if d.err != "" || d.confirm != "" {
		bottomH += ui.LineHeight
	}
	list := image.Rect(body.Min.X+8, y, body.Max.X-8, body.Max.Y-bottomH-6)
	s.drawEntries(list)

	by := list.Max.Y + 6
	if d.err != "" {
		u.Text(image.Rect(list.Min.X, by, list.Max.X, by+ui.LineHeight), u.FitText(d.err, float64(list.Dx())), color.RGBA{0xff, 0x9a, 0x7a, 0xff})
		by += ui.LineHeight
	} else if d.confirm != "" {
		u.Text(image.Rect(list.Min.X, by, list.Max.X, by+ui.LineHeight), "The file exists. Press Overwrite to replace it.", color.RGBA{0xff, 0xd0, 0x7a, 0xff})
		by += ui.LineHeight
	}
	if save {
		nr := image.Rect(list.Min.X, by, list.Max.X, by+rowH)
		u.Text(image.Rect(nr.Min.X, nr.Min.Y, nr.Min.X+46, nr.Max.Y), "Name", u.Theme.TextDim)
		if t, ok := u.Field("vimg.saveas", image.Rect(nr.Min.X+50, nr.Min.Y, nr.Max.X, nr.Max.Y), d.name, false); ok {
			d.name = t
			d.confirm = ""
		}
		by += rowH + 8
	}
	br := image.Rect(list.Min.X, by, list.Max.X, by+rowH)
	half := (br.Dx() - 8) / 2
	if save {
		label := "Save"
		if d.confirm != "" {
			label = "Overwrite"
		}
		if u.Button(image.Rect(br.Min.X, br.Min.Y, br.Min.X+half, br.Max.Y), label, strings.TrimSpace(d.name) != "") {
			s.commitSaveAs()
		}
		if u.Button(image.Rect(br.Min.X+half+8, br.Min.Y, br.Max.X, br.Max.Y), "Cancel", true) {
			s.closeDialog()
		}
	} else if u.Button(br, "Cancel", true) {
		s.closeDialog()
	}
	if s.escape() {
		s.closeDialog()
	}
}

// drawEntries draws the scrolling list of the folder and handles clicks. A
// tap (or click) on a folder enters it; on a file opens it, or fills the name
// field when saving.
func (s *App) drawEntries(list image.Rectangle) {
	u := s.ui
	d := s.dlg
	rowH := vimgBtnH + 6
	if s.touchMode {
		rowH = dlgBtnH() + 4
	}
	content := len(d.entries) * rowH
	if u.Hover(list) && u.Wheel != 0 {
		d.scroll -= int(u.Wheel * 40)
	}
	d.scroll = min(max(d.scroll, 0), max(0, content-list.Dy()))
	u.Fill(list, u.Theme.Bg)
	if len(d.entries) == 0 {
		u.Text(image.Rect(list.Min.X+8, list.Min.Y+6, list.Max.X, list.Min.Y+6+ui.LineHeight), "Nothing to show here.", u.Theme.TextDim)
	}
	var enter string
	var pick = -1
	for i, e := range d.entries {
		r := image.Rect(list.Min.X, list.Min.Y+i*rowH-d.scroll, list.Max.X, list.Min.Y+(i+1)*rowH-d.scroll)
		if r.Max.Y <= list.Min.Y || r.Min.Y >= list.Max.Y {
			continue
		}
		hover := u.Hover(r) && u.Hover(list)
		if hover && u.Pressed {
			if e.isDir {
				enter = e.name
			} else {
				pick = i
			}
		}
		label := e.name
		if e.isDir {
			label += "/"
		}
		label = u.FitText(label, float64(r.Dx()-16))
		col := u.Theme.Text
		if e.isDir {
			col = u.Theme.Accent
		}
		sel := d.kind == dlgSaveAs && e.name == d.name
		u.Emit(func(dst *ebiten.Image) {
			clip := dst.SubImage(list).(*ebiten.Image)
			if hover || sel {
				fill := u.Theme.PanelHead
				if sel {
					fill = color.RGBA{0x2f, 0x4a, 0x6e, 0xff}
				}
				ui.FillRect(clip, r, fill)
			}
			u.DrawText(dst.SubImage(list).(*ebiten.Image), label, float64(r.Min.X+8), float64(r.Min.Y+(r.Dy()-ui.FontSize)/2-1), col)
		})
	}
	if content > list.Dy() {
		h := max(list.Dy()*list.Dy()/content, 16)
		yy := list.Min.Y + (list.Dy()-h)*d.scroll/max(content-list.Dy(), 1)
		u.Fill(image.Rect(list.Max.X-5, yy, list.Max.X-2, yy+h), u.Theme.ButtonHover)
	}
	switch {
	case enter != "":
		d.setDir(filepath.Join(d.dir, enter))
	case pick >= 0:
		name := d.entries[pick].name
		if d.kind == dlgSaveAs {
			d.name, d.confirm = name, ""
		} else {
			file := filepath.Join(d.dir, name)
			s.closeDialog()
			s.openFile(file)
		}
	}
}

// commitSaveAs writes the document under the typed name, asking before it
// replaces a file.
func (s *App) commitSaveAs() {
	d := s.dlg
	name := strings.TrimSpace(d.name)
	if name == "" || strings.ContainsAny(name, `/\`+"\x00") || name == "." || name == ".." {
		d.err = "The name must be a plain file name."
		return
	}
	if !isVimgFile(name) {
		name += vimg.Ext
	}
	file := filepath.Join(d.dir, name)
	if st, err := os.Lstat(file); err == nil {
		if st.IsDir() || !st.Mode().IsRegular() {
			d.err = name + " exists and is not a file."
			return
		}
		if d.confirm != file && file != s.vimg.path {
			d.confirm = file
			return
		}
	}
	after := d.after
	if s.saveTo(file) {
		s.closeDialog()
		if after != nil {
			after()
		}
		return
	}
	d.err = s.msg
}
