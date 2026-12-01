package app

import (
	"image"
	"image/color"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
	"github.com/mefoxdev/vimg/internal/layout"
)

func TestDesktopAnimationSequenceFitsAndResponds(t *testing.T) {
	for _, size := range []image.Point{{960, 540}, {1280, 720}, {1920, 1080}} {
		t.Run(size.String(), func(t *testing.T) {
			s := newUIApp(t, size)
			openNew(t, s, 8, 8)
			s.addFrame()
			v := &s.vimg
			if err := v.ed.AddAnim(vimg.Anim{Name: "loop", DurationMs: 100, Frames: []int{0, 1}}); err != nil {
				t.Fatal(err)
			}
			v.selectAnim(0)
			idleFrames(s, 2)
			l := layout.Compute(size, layout.Horizontal, layout.Mouse)
			if s.lay.Anims != l.Anims {
				t.Fatalf("wrong animation panel: %v vs %v", s.lay.Anims, l.Anims)
			}
			// The production form has two rows (name/ms and steps) after
			// the list. At AnimsW=310 its action buttons fit on one row.
			actionsY := l.Anims.Min.Y + 22 + vimgAnimRows*vimgAnimRowH + 6 + 2*(vimgFieldH+4)
			label, strip, controls := desktopAnimStepRects(l.Anims, actionsY, vimgBtnH)
			for _, r := range []image.Rectangle{label, strip, controls} {
				if r.Empty() || !r.In(l.Anims) {
					t.Fatalf("%v: visual sequence rect %v outside %v", size, r, l.Anims)
				}
			}
			if label.Overlaps(strip) || strip.Overlaps(controls) || controls.Max.Y > l.Anims.Max.Y-8 {
				t.Fatalf("%v: sequence lacks room below its controls", size)
			}
			// Repeat is the fourth control, following ‹, › and + Current.
			x := l.Anims.Min.X + 8 + (24+3)*2 + (72 + 3) + 55/2
			s.ui.Clear()
			s.ui.MX, s.ui.MY, s.ui.Pressed = x, controls.Min.Y+vimgBtnH/2, true
			s.frame()
			if len(v.ed.Doc.Anims[0].Frames) != 3 {
				t.Fatalf("%v: Repeat is not clickable inside the timeline", size)
			}
		})
	}
}

func TestThumbnailCacheKeepsUnchangedFrames(t *testing.T) {
	s := newUIApp(t, image.Pt(1000, 700))
	openNew(t, s, 8, 8)
	v := &s.vimg
	s.addFrame()
	d := v.ed.Doc
	first := d.Frames[0]
	im := v.thumbnail(0)
	original := v.thumbs[first]

	st, err := v.ed.BeginStroke(1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	st.Set(0, 0, 1)
	st.Commit()
	if d.Rev() == original.rev {
		t.Fatal("test edit did not change document revision")
	}
	if got := v.thumbnail(0); got != im || v.thumbs[first].content != original.content || v.thumbs[first].rev != d.Rev() {
		t.Fatal("an edit in another frame invalidated the unchanged thumbnail")
	}
	if err := v.ed.RenameFrame(0, "Renamed"); err != nil {
		t.Fatal(err)
	}
	if got := v.thumbnail(0); got != im || v.thumbs[first].content != original.content {
		t.Fatal("renaming a frame invalidated its image")
	}
	if err := v.ed.SetColor(1, color.NRGBA{255, 0, 0, 255}); err != nil {
		t.Fatal(err)
	}
	v.thumbnail(0)
	if v.thumbs[first].content == original.content {
		t.Fatal("palette change did not invalidate thumbnail content")
	}
}
