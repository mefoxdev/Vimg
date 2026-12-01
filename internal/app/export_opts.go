package app

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/export"
	"github.com/mefoxdev/vimg/internal/ui"
)

// Export options: what Ctrl+E ("export with the last options") writes, the
// Export dialog that changes them, and the files that come out of it. The
// rendering itself is internal/export (no window needed); this file chooses
// the options, applies the never-overwrite policy and reports.

// exportPrefs are the last export options as kept in vimg.json. Loaded values
// are validated (normalized): anything out of range falls back to the default.
type exportPrefs struct {
	Format  string `json:"format,omitempty"`    // png (default), sheet, gif, apng
	Scale   int    `json:"scale,omitempty"`     // 1..16
	Cols    int    `json:"columns,omitempty"`   // sheet columns, 0 = a single row
	Pad     int    `json:"padding,omitempty"`   // sheet padding 0..16
	Sidecar bool   `json:"sidecar,omitempty"`   // also write <name>.json
	Anim    string `json:"animation,omitempty"` // animated formats: name, "" = all frames
}

const maxAnimNameLen = 200

var orangeText = color.RGBA{0xff, 0x9a, 0x7a, 0xff}

// normalized replaces every invalid value with its default.
func (p exportPrefs) normalized() exportPrefs {
	o := export.Options{Format: export.Format(p.Format), Scale: p.Scale, Cols: p.Cols, Pad: p.Pad}.Normalize()
	p.Format, p.Scale, p.Cols, p.Pad = string(o.Format), o.Scale, o.Cols, o.Pad
	if len(p.Anim) > maxAnimNameLen {
		p.Anim = ""
	}
	return p
}

// options resolves the preferences against a document: the animation is found
// by name. note says what had to be replaced ("" if nothing).
func (p exportPrefs) options(d *vimg.Doc) (o export.Options, note string) {
	p = p.normalized()
	o = export.Options{Format: export.Format(p.Format), Scale: p.Scale, Cols: p.Cols, Pad: p.Pad, Sidecar: p.Sidecar, Anim: -1}
	if o.Format.Animated() && p.Anim != "" {
		if i := animIndex(d, p.Anim); i >= 0 {
			o.Anim = i
		} else {
			note = fmt.Sprintf("Animation %q not found: exporting all frames.", p.Anim)
		}
	}
	return o, note
}

// exportVimgPNG is "export with the last options" (Ctrl+E, the Export
// button): the file of the format chosen in the Export dialog, and its
// sidecar, written next to the .vimg file (or handed to the host app). The
// name is historical: the default format is still PNG.
func (s *App) exportVimgPNG() bool {
	v := &s.vimg
	if !v.open() {
		return false
	}
	v.finishStroke()
	host := s.exporter()
	if v.path == "" && v.uri == "" && host == nil {
		s.Logf("Save the image first: the export is written next to the .vimg file.")
		return false
	}
	o, note := s.vimgPrefs.Export.options(v.ed.Doc)
	res, err := export.Render(v.ed.Doc, o)
	if err != nil {
		s.Logf("Export failed: %v", err)
		return false
	}
	stem := strings.TrimSuffix(v.name(), filepath.Ext(v.name()))
	imageName := stem + res.Ext
	var out string
	if host != nil {
		if !s.exportViaHost(host, imageName, res.What, res.Data) {
			return false
		}
	} else {
		out, err = s.writeExportExt(v.path, res.Ext, res.Data)
		if err != nil {
			s.Logf("Export failed: %v", err)
			return false
		}
		imageName = filepath.Base(out)
		s.Logf("Exported %s (%s) to %s", v.name(), res.What, imageName)
	}
	extra := ""
	if o.Sidecar {
		js, err := export.MetaJSON(res.Meta, imageName)
		if err == nil {
			if host != nil {
				if r := host.ExportPNG(stem+".json", js); strings.HasPrefix(r, exportErrorPrefix) || strings.HasPrefix(r, exportPermissionPrefix) || r == "" {
					err = fmt.Errorf("the host refused it")
				}
			} else {
				var jout string
				jout, err = s.writeExportExt(v.path, ".json", js)
				extra = " and " + filepath.Base(jout)
			}
		}
		if err != nil {
			s.Logf("The image was exported, but the .json failed: %v", err)
			return true
		}
		if host != nil {
			extra = " and " + stem + ".json"
		}
		if host == nil {
			s.Logf("Exported %s (%s) to %s%s", v.name(), res.What, imageName, extra)
		}
	}
	if note == "" {
		note = res.Note
	}
	if note != "" {
		s.Logf("%s %s", s.msg, note)
	}
	return true
}

// ---- the Export dialog ----

// askExport opens the Export dialog with the last options.
func (s *App) askExport() {
	if s.dlg != nil || !s.vimg.open() {
		return
	}
	s.dlg = &dialog{kind: dlgExport, exp: s.vimgPrefs.Export.normalized()}
}

// exportOptionsOf is the dialog's options resolved against the open document.
func (s *App) exportOptionsOf(p exportPrefs) export.Options {
	o, _ := p.options(s.vimg.ed.Doc)
	return o
}

// commitExport remembers the dialog's options and exports with them.
func (s *App) commitExport() {
	d := s.dlg
	if d == nil {
		return
	}
	if _, _, err := export.Plan(s.vimg.ed.Doc, s.exportOptionsOf(d.exp)); err != nil {
		s.Logf("Export failed: %v", err)
		return
	}
	s.vimgPrefs.Export = d.exp.normalized()
	s.saveVimgPrefs()
	s.closeDialog()
	s.exportVimgPNG()
}

// drawExport is the Export options dialog (a page on touch screens).
func (s *App) drawExport(win image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := s.dlg
	doc := v.ed.Doc
	p := &d.exp
	o := s.exportOptionsOf(*p)
	animated, sheet := o.Format.Animated(), o.Format == export.Sheet
	// format, scale, up to two format rows, sidecar, buttons: the same height
	// for every format, so the dialog does not jump when the format changes
	const rows = 6
	rowH := vimgBtnH + 4
	if s.touchMode {
		rowH = dlgBtnH()
	}
	b := box(win, 400, 44+rows*(rowH+6)+2*ui.LineHeight+24)
	body, back := s.dialogFrame(win, b, "Export")
	if back {
		return
	}
	if s.touchMode {
		rowH = max(min(rowH, (body.Dy()-2*ui.LineHeight-24)/rows-6), vimgBtnH)
	}
	y := body.Min.Y + 6
	row := func() image.Rectangle {
		r := image.Rect(body.Min.X+10, y, body.Max.X-10, y+rowH)
		y += rowH + 6
		return r
	}
	// format
	r := row()
	w := (r.Dx() - 3*6) / len(export.Formats)
	for i, f := range export.Formats {
		fr := image.Rect(r.Min.X+i*(w+6), r.Min.Y, r.Min.X+i*(w+6)+w, r.Max.Y)
		if u.Toggle(fr, f.Label(), f == o.Format) {
			p.Format = string(f)
		}
	}
	stepper := func(label string, val int, lo, hi int, show string) int {
		r := row()
		u.Text(image.Rect(r.Min.X, r.Min.Y, r.Min.X+110, r.Max.Y), label, u.Theme.Text)
		bw := rowH + 12
		minus := image.Rect(r.Min.X+110, r.Min.Y, r.Min.X+110+bw, r.Max.Y)
		plus := image.Rect(r.Max.X-bw, r.Min.Y, r.Max.X, r.Max.Y)
		mid := image.Rect(minus.Max.X, r.Min.Y, plus.Min.X, r.Max.Y)
		if u.Button(minus, "-", val > lo) {
			val--
		}
		if u.Button(plus, "+", val < hi) {
			val++
		}
		u.Text(mid.Inset(0), u.FitText(show, float64(mid.Dx())), u.Theme.Text)
		return val
	}
	p.Scale = stepper("Scale", o.Scale, 1, export.MaxScale, fmt.Sprintf("   x%d", o.Scale))
	switch {
	case sheet:
		show := "   row"
		if o.Cols > 0 {
			show = fmt.Sprintf("   %d", o.Cols)
		}
		p.Cols = stepper("Columns", o.Cols, 0, len(doc.Frames), show)
		p.Pad = stepper("Padding", o.Pad, 0, export.MaxPad, fmt.Sprintf("   %d px", o.Pad))
	case animated:
		r := row()
		names := []string{""}
		for _, a := range doc.Anims {
			names = append(names, a.Name)
		}
		cur := 0
		for i, n := range names {
			if n == p.Anim {
				cur = i
			}
		}
		label := "Frames: all frames, 100 ms"
		if cur > 0 {
			a := doc.Anims[cur-1]
			label = fmt.Sprintf("Animation: %s (%d ms)", a.Name, a.DurationMs)
		}
		if u.Button(r, u.FitText(label, float64(r.Dx()-16)), true) {
			p.Anim = names[(cur+1)%len(names)]
		}
	}
	r = row()
	if u.Toggle(r, "Also write <name>.json (frame size, cells, animations)", p.Sidecar) {
		p.Sidecar = !p.Sidecar
	}
	// unused format rows stay empty: the result and the buttons keep their place
	switch {
	case sheet:
	case animated:
		y += rowH + 6
	default:
		y += 2 * (rowH + 6)
	}
	// the result, or why it is not possible
	o = s.exportOptionsOf(*p)
	pw, ph, err := export.Plan(doc, o)
	line := image.Rect(body.Min.X+10, y, body.Max.X-10, y+ui.LineHeight)
	if err != nil {
		msg := err.Error()
		half := len(msg)
		if len(msg) > 48 {
			if cut := strings.LastIndex(msg[:len(msg)/2+8], " "); cut > 0 {
				half = cut
			}
		}
		u.Text(line, u.FitText(msg[:half], float64(line.Dx())), orangeText)
		u.Text(line.Add(image.Pt(0, ui.LineHeight)), u.FitText(strings.TrimSpace(msg[half:]), float64(line.Dx())), orangeText)
	} else {
		info := fmt.Sprintf("Result: %d×%d px", pw, ph)
		if o.Format.Animated() {
			steps, _, _ := export.StepsFor(doc, o.Anim)
			info += fmt.Sprintf(", %d step", len(steps))
			if len(steps) != 1 {
				info += "s"
			}
			info += ", loops forever"
		}
		u.Text(line, u.FitText(info, float64(line.Dx())), u.Theme.TextDim)
		if o.Format == export.GIF {
			u.Text(line.Add(image.Pt(0, ui.LineHeight)), "GIF delay: 1/100 s, at least 2", u.Theme.TextDim)
		}
	}
	y += 2*ui.LineHeight + 8
	r = row()
	half := (r.Dx() - 8) / 2
	if u.Button(image.Rect(r.Min.X, r.Min.Y, r.Min.X+half, r.Max.Y), "Export", err == nil) {
		s.commitExport()
		return
	}
	if u.Button(image.Rect(r.Min.X+half+8, r.Min.Y, r.Max.X, r.Max.Y), "Cancel", true) {
		s.closeDialog()
		return
	}
	if !s.touchMode && u.Pressed && !u.Hover(b) {
		s.closeDialog()
	}
	if s.escape() {
		s.closeDialog()
	}
}
