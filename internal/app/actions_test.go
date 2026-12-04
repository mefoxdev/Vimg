package app

import (
	"image"
	"strings"
	"testing"

	"github.com/mefoxdev/vimg/internal/layout"
)

func TestExtraActionsAreGrouped(t *testing.T) {
	s := newTestApp(t)
	openNew(t, s, 16, 16)
	want := [numExtraGroups][]string{
		{"select all", "invert selection", "copy", "cut", "paste", "duplicate", "clear layer"},
		{"flip h", "flip v", "rotate right", "rotate left", "view rotate left", "view rotate right", "view rotation reset", "scale image", "resize canvas", "autocrop"},
		{"center", "center h", "center v", "align left", "align right", "align top", "align bottom",
			"nudge left", "nudge right", "nudge up", "nudge down", "wrap draw", "scroll direction"},
		{"grid", "grid settings", "onion", "tile view"},
	}
	for group := extraGroup(0); group < numExtraGroups; group++ {
		items := s.extraActions(group)
		if len(items) != len(want[group]) {
			t.Fatalf("%s: %d actions, want %d", extraNames[group], len(items), len(want[group]))
		}
		for i, a := range items {
			if a.name != want[group][i] {
				t.Errorf("%s action %d: %q, want %q", extraNames[group], i, a.name, want[group][i])
			}
		}
	}
}

func TestTouchInspectorHasTwoRowsAndScrollableTabs(t *testing.T) {
	s := newTouchEditor(t, image.Pt(360, 640), layout.Auto, false)
	v := &s.vimg
	v.ttab = layout.TTInspector
	idleFrames(s, 2)
	for _, button := range []string{"Left", "Right"} {
		rows := map[int]bool{}
		for _, a := range s.targets {
			if a.name == "inspector "+button+" brush smaller" ||
				a.name == "inspector "+button+" brush size" {
				if a.r.Dy() < 44 {
					t.Errorf("%s button is too short: %v", button, a.r)
				}
				rows[a.r.Min.Y] = true
			}
		}
		if len(rows) != 2 {
			t.Errorf("%s inspector has %d visible rows, want 2", button, len(rows))
		}
	}
	v.ttab = layout.TTView
	idleFrames(s, 2)
	if r := find(t, s, "tab View"); r.Dx() < 80 {
		t.Fatalf("last tab is not fully visible: %v", r)
	}
	if v.tabScr.Off == 0 {
		t.Fatal("tab strip did not scroll to the selected last tab")
	}
	bar := s.tl.TabBar
	dragTouch(s, image.Pt(bar.Min.X+20, center(bar).Y), image.Pt(bar.Max.X-20, center(bar).Y), 12)
	settle(s)
	if v.tabScr.Off >= float64(int(layout.NumTTabs)*92-bar.Dx()) {
		t.Fatal("horizontal drag did not move the tab strip")
	}
	v.ttab = layout.TTColor
	idleFrames(s, 2)
	v.tabScr.Set(260, float64(int(layout.NumTTabs)*92-bar.Dx()))
	idleFrames(s, 2)
	tap(s, center(find(t, s, "tab Edit")))
	if v.ttab != layout.TTEdit {
		t.Fatalf("Edit tab not selected: %v", v.ttab)
	}
	if find(t, s, "actions Edit clear layer").Empty() {
		t.Fatal("Clear is missing from Edit")
	}
}

func TestTouchInspectorRowsFitSmallWindows(t *testing.T) {
	for _, size := range []image.Point{{300, 300}, {320, 320}, {360, 640}, {800, 360}} {
		s := newTouchEditor(t, size, layout.Auto, false)
		s.vimg.ttab = layout.TTInspector
		idleFrames(s, 2)
		for _, a := range s.targets {
			if strings.HasPrefix(a.name, "inspector ") && a.r.Dy() < 44 {
				t.Errorf("%v: %s is %d high", size, a.name, a.r.Dy())
			}
		}
	}
}
