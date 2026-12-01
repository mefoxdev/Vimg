package editor

import (
	"errors"
	"fmt"
	"image/color"
	"strings"
	"testing"

	"github.com/mefoxdev/vide-formats/vimg"
)

func TestParseGPL(t *testing.T) {
	src := "GIMP Palette\nName: Test\nColumns: 4\n# comment\n\n255   0   0 Red\n  0 128 255\tBlue sky\n0 0 0\n"
	g, err := ParseGPL([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := []color.NRGBA{{255, 0, 0, 255}, {0, 128, 255, 255}, {0, 0, 0, 255}}
	if g.Name != "Test" || len(g.Colors) != 3 {
		t.Fatalf("%+v", g)
	}
	for i, c := range want {
		if g.Colors[i] != c {
			t.Fatalf("%d: %v", i, g.Colors[i])
		}
	}
	// CRLF files
	if _, err := ParseGPL([]byte(strings.ReplaceAll(src, "\n", "\r\n"))); err != nil {
		t.Fatal(err)
	}
}

func TestParseGPLRejects(t *testing.T) {
	long := "GIMP Palette\n" + strings.Repeat("1 2 3\n", 257)
	bad := map[string]string{
		"empty":      "",
		"no header":  "1 2 3\n",
		"wrong head": "GIMP Palette 2\n1 2 3\n",
		"no colors":  "GIMP Palette\nName: x\n",
		"two chans":  "GIMP Palette\n1 2\n",
		"range":      "GIMP Palette\n1 2 256\n",
		"negative":   "GIMP Palette\n-1 2 3\n",
		"text":       "GIMP Palette\nred green blue\n",
		"float":      "GIMP Palette\n1.5 2 3\n",
		"columns":    "GIMP Palette\nColumns: x\n1 2 3\n",
		"nul":        "GIMP Palette\n1 2 3 a\x00b\n",
		"utf8":       "GIMP Palette\n1 2 3 \xff\n",
		"257 colors": long,
		"too big":    "GIMP Palette\n#" + strings.Repeat("x", MaxGPLBytes) + "\n1 2 3\n",
	}
	for name, s := range bad {
		if _, err := ParseGPL([]byte(s)); !errors.Is(err, ErrGPL) {
			t.Errorf("%s: got %v", name, err)
		}
	}
	// exactly 256 is fine
	if g, err := ParseGPL([]byte("GIMP Palette\n" + strings.Repeat("1 2 3\n", 256))); err != nil || len(g.Colors) != 256 {
		t.Fatalf("%v", err)
	}
}

func TestFormatGPLRoundTrip(t *testing.T) {
	e := newEd(t, 1, 1)
	out := FormatGPL(e.Doc, "my\nsprite")
	if !strings.HasPrefix(string(out), "GIMP Palette\nName: mysprite\n") {
		t.Fatalf("%q", out)
	}
	g, err := ParseGPL(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Colors) != len(e.Doc.Palette) {
		t.Fatalf("%d colors", len(g.Colors))
	}
	for i, c := range e.Doc.Palette {
		if g.Colors[i].R != c.R || g.Colors[i].G != c.G || g.Colors[i].B != c.B || g.Colors[i].A != 255 {
			t.Fatalf("%d: %v vs %v", i, g.Colors[i], c)
		}
	}
	if !strings.Contains(string(out), "Color 0 #00000000") {
		t.Fatal("alpha must be named")
	}
}

func TestAppendColors(t *testing.T) {
	e := newEd(t, 1, 1)
	n := len(e.Doc.Palette)
	cs := []color.NRGBA{{1, 2, 3, 255}, {1, 2, 3, 255}, {0, 0, 0, 255}, {9, 9, 9, 255}}
	added, dup, over := e.AppendColors(cs)
	if added != 2 || dup != 2 || over != 0 || len(e.Doc.Palette) != n+2 {
		t.Fatalf("%d %d %d %d", added, dup, over, len(e.Doc.Palette))
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
	if !e.Undo() || len(e.Doc.Palette) != n || !e.Redo() || len(e.Doc.Palette) != n+2 {
		t.Fatal("undo/redo")
	}
	if a, d, o := e.AppendColors(cs); a != 0 || d != 4 || o != 0 {
		t.Fatalf("%d %d %d", a, d, o)
	}
}

func TestAppendColorsStopsAt256(t *testing.T) {
	e := newEd(t, 1, 1)
	var cs []color.NRGBA
	for i := 0; i < 300; i++ {
		cs = append(cs, color.NRGBA{uint8(i), uint8(i >> 8), 7, 255})
	}
	room := vimg.MaxPalette - len(e.Doc.Palette)
	added, dup, over := e.AppendColors(cs)
	if added != room || len(e.Doc.Palette) != vimg.MaxPalette || added+dup+over != 300 || over == 0 {
		t.Fatal(fmt.Sprint(added, dup, over, len(e.Doc.Palette)))
	}
	if err := e.Doc.Validate(); err != nil {
		t.Fatal(err)
	}
}
