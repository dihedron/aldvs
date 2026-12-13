package ot

import (
	"os"
	"path/filepath"
	"testing"
)

func seedFonts(f *testing.F) {
	for _, pat := range []string{"../testdata/fonts/*", "testdata/*"} {
		files, _ := filepath.Glob(pat)
		for _, p := range files {
			if b, err := os.ReadFile(p); err == nil && len(b) < 1<<20 {
				f.Add(b)
			}
		}
	}
}

// FuzzParseFontAndTables parses hostile font bytes and exercises the parsers
// a renderer reaches: face, cmap, outlines, extents, colour tables.
func FuzzParseFontAndTables(f *testing.F) {
	seedFonts(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		font, err := ParseFont(data, 0)
		if err != nil {
			return
		}
		face, err := NewFace(font)
		if err != nil {
			return
		}
		for gid := GlyphID(0); gid < 16; gid++ {
			face.GlyphOutline(gid)
			face.GlyphExtents(gid)
			face.GlyphHasInk(gid)
			font.GlyphColorSVG(gid)
			font.GlyphColorLayers(gid)
			font.GlyphColorPNG(gid, 64)
		}
		if mathData := tableOrNil(font, TagMATH); len(mathData) > 0 {
			_, _ = ParseMath(mathData)
		}
		if cmap, err := ParseCmap(tableOrNil(font, TagCmap)); err == nil {
			cmap.Lookup('A')
		}
	})
}

// FuzzShape shapes mixed-script text with hostile fonts.
func FuzzShape(f *testing.F) {
	seedFonts(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		font, err := ParseFont(data, 0)
		if err != nil {
			return
		}
		sh, err := NewShaper(font)
		if err != nil {
			return
		}
		for _, s := range []string{"Hello fi office", "שלום", "مرحبا", "नमस्ते"} {
			buf := NewBuffer()
			buf.AddString(s)
			sh.Shape(buf, nil)
		}
	})
}

func tableOrNil(f *Font, tag Tag) []byte {
	b, _ := f.TableData(tag)
	return b
}
