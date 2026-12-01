package editor

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mefoxdev/vide-formats/vimg"
)

// GIMP palettes (.gpl): a text format with a "GIMP Palette" line, optional
// "Name:" and "Columns:" lines, comment lines starting with "#", and one line
// per color: three decimal channels 0..255 and an optional name. There is no
// alpha channel, so export drops it and import makes opaque colors.

// MaxGPLBytes limits the size of a .gpl file that is read.
const MaxGPLBytes = 1 << 20

// ErrGPL is the error of a malformed .gpl file.
var ErrGPL = errors.New("not a valid GIMP palette")

// GPL is a parsed palette file.
type GPL struct {
	Name   string
	Colors []color.NRGBA // all opaque
}

// ParseGPL parses a .gpl file strictly: the size is limited to MaxGPLBytes, the
// text must be valid UTF-8 without NUL, the first line must be "GIMP Palette",
// a color line must be three whole numbers 0..255 followed by an optional
// name, any other line that is not blank, a comment or a "Name:" / "Columns:"
// header is an error, and there must be 1..256 colors.
func ParseGPL(data []byte) (*GPL, error) {
	if len(data) > MaxGPLBytes {
		return nil, fmt.Errorf("%w: the file is bigger than %d KiB", ErrGPL, MaxGPLBytes>>10)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("%w: not text", ErrGPL)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 4096), MaxGPLBytes+1)
	g := &GPL{}
	line := 0
	for sc.Scan() {
		line++
		t := strings.TrimSpace(sc.Text())
		if line == 1 {
			if t != "GIMP Palette" {
				return nil, fmt.Errorf("%w: the first line must be \"GIMP Palette\"", ErrGPL)
			}
			continue
		}
		switch {
		case t == "" || strings.HasPrefix(t, "#"):
		case strings.HasPrefix(t, "Name:"):
			g.Name = strings.TrimSpace(strings.TrimPrefix(t, "Name:"))
		case strings.HasPrefix(t, "Columns:"):
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(t, "Columns:"))); err != nil || n < 0 || n > 1024 {
				return nil, fmt.Errorf("%w: line %d: bad Columns", ErrGPL, line)
			}
		default:
			if len(g.Colors) >= vimg.MaxPalette {
				return nil, fmt.Errorf("%w: more than %d colors", ErrGPL, vimg.MaxPalette)
			}
			f := strings.Fields(t)
			if len(f) < 3 {
				return nil, fmt.Errorf("%w: line %d: expected three channels", ErrGPL, line)
			}
			var c [3]uint8
			for k := 0; k < 3; k++ {
				n, err := strconv.Atoi(f[k])
				if err != nil || n < 0 || n > 255 {
					return nil, fmt.Errorf("%w: line %d: channel %q is not 0..255", ErrGPL, line, f[k])
				}
				c[k] = uint8(n)
			}
			g.Colors = append(g.Colors, color.NRGBA{c[0], c[1], c[2], 255})
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrGPL, err)
	}
	if line == 0 {
		return nil, fmt.Errorf("%w: the file is empty", ErrGPL)
	}
	if len(g.Colors) == 0 {
		return nil, fmt.Errorf("%w: no colors", ErrGPL)
	}
	g.Name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, g.Name)
	return g, nil
}

// FormatGPL writes the palette of d as a .gpl file named name. Alpha is not
// part of the format: the name of a color that is not opaque carries its
// #rrggbbaa value, the channels are the color's RGB.
func FormatGPL(d *vimg.Doc, name string) []byte {
	var b bytes.Buffer
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	fmt.Fprintf(&b, "GIMP Palette\nName: %s\nColumns: 16\n#\n", name)
	for i, c := range d.Palette {
		label := fmt.Sprintf("Color %d", i)
		if c.A != 255 {
			label += " " + vimg.FormatColor(c)
		}
		fmt.Fprintf(&b, "%3d %3d %3d\t%s\n", c.R, c.G, c.B, label)
	}
	return b.Bytes()
}

// AppendColors adds the colors that the palette lacks, in order, as one undo
// step, up to 256 entries. added is how many were appended, dup how many were
// already there (or repeated in cs), over how many did not fit.
func (e *Editor) AppendColors(cs []color.NRGBA) (added, dup, over int) {
	have := make(map[color.NRGBA]bool, len(e.Doc.Palette)+len(cs))
	for _, c := range e.Doc.Palette {
		have[c] = true
	}
	n := len(e.Doc.Palette)
	var fresh []color.NRGBA
	for _, c := range cs {
		switch {
		case have[c]:
			dup++
		case n+len(fresh) >= vimg.MaxPalette:
			over++
		default:
			have[c] = true
			fresh = append(fresh, c)
		}
	}
	if len(fresh) == 0 {
		return 0, dup, over
	}
	e.run(func(d *vimg.Doc) { d.Palette = append(d.Palette[:n:n], fresh...) },
		func(d *vimg.Doc) { d.Palette = d.Palette[:n] }, 16*len(fresh)+16)
	return len(fresh), dup, over
}
