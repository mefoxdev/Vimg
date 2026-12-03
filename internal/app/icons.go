package app

import (
	"embed"
	"fmt"
	"image"
	"image/color"
	_ "image/png"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/mefoxdev/vimg/internal/ui"
)

// Icons of the tool column: PNG files embedded in the binary (iconset/), made
// by iconset/gen.py.txt and mono.py.txt. Three styles: a monochrome 16x16 set
// (white on transparent, tinted by the state of the button), and colored
// 16x16 and 32x32 pixel art.

type vimgIcon int

const (
	iconClearSel vimgIcon = iota + vimgIcon(numVimgTools)
	iconCrop
	iconFilled
	iconCenter
	iconRound   // brush shape: round or square
	iconPerfect // pixel-perfect freehand
	iconSymm    // mirror symmetry: off, vertical, horizontal, both
	iconDither  // shapes filled as a checkerboard
	numVimgIcons
)

// IconStyle is the look of the icons of the tool column.
type iconStyle int

const (
	iconClassic iconStyle = iota // monochrome 16x16, tinted by the state of the button
	iconPixel16                  // colored 16x16 pixel art
	iconPixel32                  // colored 32x32 pixel art
	numIconStyles
)

var iconStyleKeys = [numIconStyles]string{"classic", "pixel16", "pixel32"}
var iconStyleNames = [numIconStyles]string{"Classic", "Pixel 16", "Pixel 32"}

func parseIconStyle(s string) iconStyle {
	for i, k := range iconStyleKeys {
		if k == s {
			return iconStyle(i)
		}
	}
	return iconClassic
}

//go:embed iconset/mono/*.png iconset/16/*.png iconset/32/*.png
var iconFiles embed.FS

// iconFileNames follows the order of vimgIcon (the tools, then the extras).
var iconFileNames = [numVimgIcons]string{"pencil", "eraser", "fill", "pick", "line", "rect", "ellipse", "triangle",
	"selrect", "selellipse", "wand", "selcolor", "movesel", "clearsel", "crop", "filled", "center", "round", "perfect", "symm", "dither"}

// iconBitmap decodes icon i of a style from the embedded files (nil if the
// file is missing or broken).
func iconBitmap(st iconStyle, i vimgIcon) image.Image {
	dir := [numIconStyles]string{"mono", "16", "32"}[st]
	f, err := iconFiles.Open(fmt.Sprintf("iconset/%s/%s.png", dir, iconFileNames[i]))
	if err != nil {
		return nil
	}
	defer f.Close()
	m, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	return m
}

// vimgIcons caches the GPU images of the icons.
type vimgIcons struct {
	img [numIconStyles][numVimgIcons]*ebiten.Image
}

func (c *vimgIcons) get(st iconStyle, i vimgIcon) *ebiten.Image {
	if c.img[st][i] != nil {
		return c.img[st][i]
	}
	var im *ebiten.Image
	if m := iconBitmap(st, i); m != nil {
		im = ebiten.NewImageFromImage(m)
	} else { // cannot happen: the files are embedded
		im = ebiten.NewImage(16, 16)
	}
	c.img[st][i] = im
	return im
}

// draw draws icon i inside r. Classic icons are white and take the color col;
// pixel icons keep their own colors (col only tells a disabled button, which
// is drawn dimmed) and are scaled by a whole factor.
func (c *vimgIcons) draw(dst *ebiten.Image, st iconStyle, i vimgIcon, r image.Rectangle, col color.RGBA, dim bool) {
	img := c.get(st, i)
	n := img.Bounds().Dx()
	k := max(min(r.Dx(), r.Dy())/n, 1) // 16 px icons: x2 in the 32..47 px buttons
	if st != iconClassic {
		k = max((min(r.Dx(), r.Dy())-4)/n, 1)
	}
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterNearest}
	op.GeoM.Scale(float64(k), float64(k))
	op.GeoM.Translate(float64(r.Min.X+(r.Dx()-k*n)/2), float64(r.Min.Y+(r.Dy()-k*n)/2))
	if st == iconClassic {
		op.ColorScale.ScaleWithColor(col)
	} else if dim {
		op.ColorScale.Scale(0.4, 0.4, 0.4, 1)
	}
	ui.Geo(op)
	dst.DrawImage(img, op)
}
