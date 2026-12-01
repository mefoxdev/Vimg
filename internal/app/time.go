package app

import (
	"fmt"
	"github.com/mefoxdev/vide-formats/vimg"
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/mefoxdev/vimg/internal/layout"
	"github.com/mefoxdev/vimg/internal/ui"
)

// ---- timeline (frames) and animations ----

// vimgTimeline draws the horizontal layout's timeline: frames and animations.
func (s *App) vimgTimeline(l layout.Layout) {
	u := s.ui
	u.Fill(l.Timeline, u.Theme.Panel)
	u.Fill(image.Rect(l.Timeline.Min.X, l.Timeline.Min.Y, l.Timeline.Max.X, l.Timeline.Min.Y+1), u.Theme.Border)
	u.Fill(image.Rect(l.Anims.Min.X, l.Anims.Min.Y, l.Anims.Min.X+1, l.Anims.Max.Y), u.Theme.Border)
	s.vimgFrames(l.Frames)
	s.vimgAnims(l.Anims)
}

// vimgFrames draws the frame buttons, the playback control and the frame strip
// into r.
func (s *App) vimgFrames(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	x, y := r.Min.X+6, r.Min.Y+5
	b := func(label string, w int, en bool) bool {
		if x+w > r.Max.X-4 && x > r.Min.X+6 { // narrow panel: wrap to the next row
			x, y = r.Min.X+6, y+vimgBtnH+4
		}
		br := image.Rect(x, y, x+w, y+vimgBtnH)
		x += w + 4
		return u.Button(br, label, en)
	}
	if b("+ Frame", 66, len(d.Frames) < vimg.MaxFrames) {
		s.addFrame()
	}
	if b("Dup", 44, len(d.Frames) < vimg.MaxFrames) {
		s.dupFrame()
	}
	if b("Del", 44, len(d.Frames) > 1) {
		s.deleteFrame()
	}
	label := "Play"
	if v.playing {
		label = "Pause"
	}
	if b(label, 56, true) {
		s.vimgTogglePlay()
	}
	x += 6
	if x+130 > r.Max.X-4 && x > r.Min.X+6 {
		x, y = r.Min.X+6, y+vimgBtnH+4
	}
	if t, ok := u.Field(fmt.Sprintf("vimg.fname.%d", v.frame), image.Rect(x, y, x+130, y+vimgBtnH), d.Frames[v.frame].Name, false); ok {
		s.vimgFail(v.ed.RenameFrame(v.frame, strings.TrimSpace(t)))
	}
	x += 138
	if x < r.Max.X-60 {
		u.Text(image.Rect(x, y, r.Max.X-4, y+vimgBtnH),
			u.FitText(fmt.Sprintf("frame %d of %d, %d layers", v.frame, len(d.Frames), len(d.Frames[v.frame].Layers)), float64(r.Max.X-4-x)), u.Theme.TextDim)
	}

	// frame strip
	strip := image.Rect(r.Min.X+4, y+vimgBtnH+6, r.Max.X-4, r.Max.Y-4)
	if strip.Empty() {
		return
	}
	const cellW = 68
	cellH := min(72, max(strip.Dy(), 1))
	total := len(d.Frames) * (cellW + 6)
	if u.Hover(strip) && u.Wheel != 0 {
		v.frameScroll -= int(u.Wheel * 60)
	}
	if sx := v.frame * (cellW + 6); sx < v.frameScroll {
		v.frameScroll = sx
	} else if sx+cellW+6 > v.frameScroll+strip.Dx() {
		v.frameScroll = sx + cellW + 6 - strip.Dx()
	}
	v.frameScroll = min(max(v.frameScroll, 0), max(0, total-strip.Dx()))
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
	for i, f := range d.Frames {
		cell := image.Rect(strip.Min.X+i*(cellW+6)-v.frameScroll, strip.Min.Y, strip.Min.X+i*(cellW+6)-v.frameScroll+cellW, strip.Min.Y+cellH)
		if cell.Max.X <= strip.Min.X || cell.Min.X >= strip.Max.X || cell.Intersect(strip).Empty() {
			continue
		}
		hover := u.Hover(cell) && u.Hover(strip)
		if hover && u.RightPressed {
			v.openReferenceMenu(f, image.Pt(u.MX, u.MY))
		}
		if hover && u.Pressed {
			v.stopPlay()
			v.selectFrame(i)
		}
		sel, play, ina := i == v.frame, i == pf, inAnim[i]
		s.drawFrameCell(cell, cell.Intersect(strip), i, sel, play, ina)
	}
}

func (s *App) vimgAnims(r image.Rectangle) {
	u, v := s.ui, &s.vimg
	d := v.ed.Doc
	x0 := r.Min.X + 8
	u.Text(image.Rect(x0, r.Min.Y+2, r.Max.X, r.Min.Y+20), fmt.Sprintf("Animations (%d/%d)", len(d.Anims), vimg.MaxAnims), u.Theme.TextDim)
	list := image.Rect(x0, r.Min.Y+22, r.Max.X-8, r.Min.Y+22+vimgAnimRows*vimgAnimRowH)
	if u.Hover(list) && u.Wheel != 0 {
		v.animScroll -= int(u.Wheel)
	}
	v.animScroll = min(max(v.animScroll, 0), max(0, len(d.Anims)-vimgAnimRows))
	for k := 0; k < vimgAnimRows; k++ {
		i := v.animScroll + k
		if i >= len(d.Anims) {
			break
		}
		a := d.Anims[i]
		row := image.Rect(list.Min.X, list.Min.Y+k*vimgAnimRowH, list.Max.X, list.Min.Y+(k+1)*vimgAnimRowH)
		hover := u.Hover(row)
		if hover && u.Pressed {
			v.selectAnim(i)
		}
		sel := i == v.animSel
		txt := u.FitText(fmt.Sprintf("%s  %d ms, %d steps", a.Name, a.DurationMs, len(a.Frames)), float64(row.Dx()-10))
		u.Emit(func(dst *ebiten.Image) {
			switch {
			case sel:
				ui.FillRect(dst, row, color.RGBA{0x2f, 0x4a, 0x6e, 0xff})
			case hover:
				ui.FillRect(dst, row, u.Theme.PanelHead)
			}
			u.DrawText(dst, txt, float64(row.Min.X+6), float64(row.Min.Y+(row.Dy()-ui.FontSize)/2-1), u.Theme.Text)
		})
	}
	if v.animFormFor == -2 {
		v.animName, v.animMs, v.animSeq, v.animFormFor = "anim", vimg.DefaultMs, "0", -1
	}
	y := list.Max.Y + 6
	if t, ok := u.Field("vimg.an.name", image.Rect(x0, y, x0+120, y+vimgFieldH), v.animName, false); ok {
		v.animName = strings.TrimSpace(t)
	}
	u.Text(image.Rect(x0+126, y, x0+150, y+vimgFieldH), "ms", u.Theme.TextDim)
	if t, ok := u.Field("vimg.an.ms", image.Rect(x0+150, y, x0+206, y+vimgFieldH), strconv.Itoa(v.animMs), true); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			v.animMs = n
		}
	}
	if u.Button(image.Rect(x0+212, y, x0+292, y+vimgFieldH), "All frames", true) {
		fs := make([]int, len(d.Frames))
		for i := range fs {
			fs[i] = i
		}
		v.animSeq = formatSeq(fs)
	}
	y += vimgFieldH + 4
	u.Text(image.Rect(x0, y, x0+34, y+vimgFieldH), "steps", u.Theme.TextDim)
	if t, ok := u.Field("vimg.an.seq", image.Rect(x0+38, y, r.Max.X-8, y+vimgFieldH), v.animSeq, false); ok {
		v.animSeq = t
	}
	y += vimgFieldH + 4
	form := func() (vimg.Anim, bool) {
		seq, err := parseSeq(v.animSeq)
		if err != nil {
			s.Logf("Vimg: animation steps: %v", err)
			return vimg.Anim{}, false
		}
		return vimg.Anim{Name: v.animName, DurationMs: v.animMs, Frames: seq}, true
	}
	x := x0
	b := func(label string, w int, en bool) bool {
		if x+w > r.Max.X-4 && x > x0 {
			x, y = x0, y+vimgBtnH+4
		}
		br := image.Rect(x, y, x+w, y+vimgBtnH)
		x += w + 4
		return u.Button(br, label, en)
	}
	if b("Add", 50, len(d.Anims) < vimg.MaxAnims) {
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
	if b("Update", 62, v.animSel >= 0) {
		if a, ok := form(); ok {
			if err := v.ed.UpdateAnim(v.animSel, a); err != nil {
				s.vimgFail(err)
			} else {
				v.selectAnim(v.animSel)
			}
		}
	}
	if b("Del", 44, v.animSel >= 0) {
		s.vimgFail(v.ed.RemoveAnim(v.animSel))
		v.animSel = -1
		v.stopPlay()
		v.clamp()
	}
	if b("New from all", 100, len(d.Anims) < vimg.MaxAnims) {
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
	}
	if v.animSel < 0 || v.animSel >= len(d.Anims) {
		return
	}
	a := d.Anims[v.animSel]
	v.animStepSel = min(max(v.animStepSel, 0), len(a.Frames)-1)
	label, strip, controls := desktopAnimStepRects(r, y, vimgBtnH)
	if !controls.In(r) {
		return
	}
	u.Text(label, "Sequence (click a step; repeats allowed)", u.Theme.TextDim)
	const stepW = 48
	per := max((r.Dx()-16)/(stepW+4), 1)
	v.animStepPage = min(max(v.animStepPage, 0), max((len(a.Frames)-1)/per, 0))
	for k := 0; k < per; k++ {
		i := v.animStepPage*per + k
		if i >= len(a.Frames) {
			break
		}
		cell := image.Rect(x0+k*(stepW+4), strip.Min.Y, x0+k*(stepW+4)+stepW, strip.Max.Y)
		if u.Hover(cell) {
			if u.RightPressed {
				v.openReferenceMenu(d.Frames[a.Frames[i]], centerOf(cell))
			} else if u.Pressed {
				v.animStepSel = i
			}
		}
		s.drawFrameCell(cell, cell.Intersect(r), a.Frames[i], i == v.animStepSel, false, false)
	}
	y = controls.Min.Y
	x = x0
	stepButton := func(label string, w int, enabled bool) bool {
		rr := image.Rect(x, y, x+w, y+vimgBtnH)
		x += w + 3
		return rr.Max.X <= r.Max.X && u.Button(rr, label, enabled)
	}
	if stepButton("‹", 24, v.animStepPage > 0) {
		v.animStepPage--
	}
	if stepButton("›", 24, (v.animStepPage+1)*per < len(a.Frames)) {
		v.animStepPage++
	}
	changed := false
	fs := append([]int(nil), a.Frames...)
	if stepButton("+ Current", 72, len(fs) < vimg.MaxAnimSteps) {
		fs = append(fs, v.frame)
		changed = true
	}
	if stepButton("Repeat", 55, len(fs) < vimg.MaxAnimSteps) {
		at := min(v.animStepSel+1, len(fs))
		fs = append(fs[:at], append([]int{fs[min(v.animStepSel, len(fs)-1)]}, fs[at:]...)...)
		changed = true
	}
	if stepButton("←", 24, v.animStepSel > 0) {
		fs[v.animStepSel], fs[v.animStepSel-1] = fs[v.animStepSel-1], fs[v.animStepSel]
		v.animStepSel--
		changed = true
	}
	if stepButton("→", 24, v.animStepSel < len(fs)-1) {
		fs[v.animStepSel], fs[v.animStepSel+1] = fs[v.animStepSel+1], fs[v.animStepSel]
		v.animStepSel++
		changed = true
	}
	if stepButton("−", 24, len(fs) > 1) {
		fs = append(fs[:v.animStepSel], fs[v.animStepSel+1:]...)
		v.animStepSel = min(v.animStepSel, len(fs)-1)
		changed = true
	}
	if changed {
		a.Frames = fs
		s.vimgFail(v.ed.UpdateAnim(v.animSel, a))
		v.selectAnim(v.animSel)
	}
}

// Keep the sequence label, thumbnails and controls together. In particular,
// testing only the thumbnail height would leave the buttons below the panel.
func desktopAnimStepRects(r image.Rectangle, actionsY, buttonH int) (label, strip, controls image.Rectangle) {
	y := actionsY + buttonH + 8
	label = image.Rect(r.Min.X+8, y, r.Max.X, y+18)
	strip = image.Rect(r.Min.X+8, y+19, r.Max.X-8, y+19+48)
	controls = image.Rect(r.Min.X+8, strip.Max.Y+4, r.Max.X-8, strip.Max.Y+4+buttonH)
	return
}
