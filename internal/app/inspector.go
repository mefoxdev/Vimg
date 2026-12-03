package app

import "github.com/mefoxdev/vimg/internal/editor"

// toolInspector describes settings that affect the currently selected drawing
// tool. The brush itself remains shared so switching tools does not reset it.
type toolInspector struct {
	size, round, perfect, symmetry, filled, dither bool
}

func inspectorFor(t vimgTool, filled bool, b editor.Brush) toolInspector {
	switch t {
	case toolPencil:
		return toolInspector{size: true, round: true, perfect: b.Size == 1, symmetry: true}
	case toolEraser, toolLine:
		return toolInspector{size: true, round: true, symmetry: true}
	case toolRect, toolEllipse, toolTriangle:
		return toolInspector{
			size: !filled, round: !filled, symmetry: true,
			filled: true, dither: filled,
		}
	default:
		return toolInspector{}
	}
}
