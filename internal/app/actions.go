package app

import (
	"fmt"

	"github.com/mefoxdev/vimg/internal/editor"
)

// extraGroup is the page of document and view actions below the tools.
type extraGroup int

const (
	extraEdit extraGroup = iota
	extraTransform
	extraMove
	extraView
	numExtraGroups
)

var extraNames = [...]string{"Edit", "Transform", "Move", "View"}

func (s *App) extraActions(group extraGroup) []tAct {
	v := &s.vimg
	e := v.ed
	op := func(fn func() error) func() {
		return func() {
			v.cancelDrag()
			s.vimgFail(fn())
		}
	}
	switch group {
	case extraEdit:
		return []tAct{
			{"select all", "Sel all", true, false, s.selectAll},
			{"invert selection", "Invert", v.sel != nil, false, s.invertSelection},
			{"copy", "Copy", v.selection() != nil, false, s.copySelection},
			{"cut", "Cut", v.selection() != nil, false, s.cutSelection},
			{"paste", "Paste", v.hasClip(), false, s.pasteClip},
			{"duplicate", "Dupl", v.selection() != nil, false, s.duplicateSelection},
			{"clear layer", "Clear", true, false, op(func() error { return e.Clear(v.frame, v.layer) })},
		}
	case extraTransform:
		return []tAct{
			{"flip h", "Flip H", true, false, op(func() error { return e.FlipH(v.frame, v.layer) })},
			{"flip v", "Flip V", true, false, op(func() error { return e.FlipV(v.frame, v.layer) })},
			{"rotate right", "Rot R", true, false, op(func() error { return e.Rotate90(v.frame, v.layer, true) })},
			{"rotate left", "Rot L", true, false, op(func() error { return e.Rotate90(v.frame, v.layer, false) })},
			{"view rotate left", "-5°", true, false, func() { v.rotateView(-5) }},
			{"view rotate right", "+5°", true, false, func() { v.rotateView(5) }},
			{"view rotation reset", fmt.Sprintf("%d° -> 0°", v.rotation), v.rotation != 0, false, func() { v.rotateView(-v.rotation) }},
			{"scale image", "Scale", true, false, s.askScale},
			{"resize canvas", "Resize", true, false, s.askResize},
			{"autocrop", "Autocrop", true, false, s.autocrop},
		}
	case extraMove:
		return []tAct{
			{"center", "Center", true, false, func() { s.alignOp(editor.AlignCenter, editor.AlignCenter) }},
			{"center h", "Ctr H", true, false, func() { s.alignOp(editor.AlignCenter, editor.AlignKeep) }},
			{"center v", "Ctr V", true, false, func() { s.alignOp(editor.AlignKeep, editor.AlignCenter) }},
			{"align left", "Left", true, false, func() { s.alignOp(editor.AlignMin, editor.AlignKeep) }},
			{"align right", "Right", true, false, func() { s.alignOp(editor.AlignMax, editor.AlignKeep) }},
			{"align top", "Top", true, false, func() { s.alignOp(editor.AlignKeep, editor.AlignMin) }},
			{"align bottom", "Bottom", true, false, func() { s.alignOp(editor.AlignKeep, editor.AlignMax) }},
			{"nudge left", "< 1px", true, false, func() { s.nudge(-1, 0) }},
			{"nudge right", "1px >", true, false, func() { s.nudge(1, 0) }},
			{"nudge up", "^ 1px", true, false, func() { s.nudge(0, -1) }},
			{"nudge down", "v 1px", true, false, func() { s.nudge(0, 1) }},
			{"wrap draw", "Wrap", s.vimgPrefs.WrapDraw, true, s.toggleWrap},
			{"scroll direction", "Scroll", !s.vimgPrefs.NoInvertScroll, true, func() {
				s.vimgPrefs.NoInvertScroll = !s.vimgPrefs.NoInvertScroll
				s.saveVimgPrefs()
			}},
		}
	case extraView:
		return []tAct{
			{"grid", "Grid", v.grid, true, func() { v.grid = !v.grid }},
			{"grid settings", "Grid...", true, false, s.askGrid},
			{"onion", "Onion", v.onion, true, func() { v.onion = !v.onion }},
			{"tile view", "Tile", s.tileOn(), true, s.toggleTile},
		}
	}
	return nil
}
