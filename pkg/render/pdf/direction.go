package pdf

import (
	"slices"

	"github.com/dihedron/aldvs/pkg/render/common"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

// isRTLLang tells whether a language tag is written right to left.
func isRTLLang(tag string) bool { return common.IsRTLLang(tag) }

// documentIsRTL tells whether the document is set right to left.
func documentIsRTL(attrs map[string]string) bool { return common.IsRTL(attrs) }

// mirrorAlign swaps left and right: in a right to left document the theme's
// "left" is the start of the line, which is on the right.
func mirrorAlign(a frontend.HorizontalAlignment) frontend.HorizontalAlignment {
	switch a {
	case frontend.HAlignLeft:
		return frontend.HAlignRight
	case frontend.HAlignRight:
		return frontend.HAlignLeft
	}
	return a
}

// mirrorTable puts the columns of a table in the other order, the first on the
// right, with the lines and the alignment of the left side on the right. It
// is done on the table before it is built: the cells of a row are given in
// the reverse order, and the table puts them in the free places from the
// left as it always does, the places that a cell over several rows takes
// being mirrored as well.
func mirrorTable(t *frontend.Table) {
	slices.Reverse(t.ColSpec)
	for _, r := range t.Rows {
		slices.Reverse(r.Cells)
		for _, c := range r.Cells {
			c.BorderLeftWidth, c.BorderRightWidth = c.BorderRightWidth, c.BorderLeftWidth
			c.BorderLeftColor, c.BorderRightColor = c.BorderRightColor, c.BorderLeftColor
			c.PaddingLeft, c.PaddingRight = c.PaddingRight, c.PaddingLeft
			c.HAlign = mirrorAlign(c.HAlign)
		}
	}
}

// stackFor is the fonts a paragraph in the family main may draw with, glyph
// by glyph: main, the fallback font of the theme if it has one, the mono
// font, the built-in symbol font. nil when there is nothing to fall back to.
func (b *builder) stackFor(main *frontend.FontFamily) []*frontend.FontFamily {
	mono, fb := b.fam[fontMono], b.fam[fontFallback]
	st := []*frontend.FontFamily{main}
	if fb != nil && fb != main {
		st = append(st, fb)
	}
	if mono != nil && mono != main {
		st = append(st, mono)
	}
	// the last resort is the built-in mono face, which a theme cannot replace:
	// it has the arrows, the bullets and the boxes that other faces lack
	if sym := b.fam[symbolFont]; sym != nil && sym != main && sym != mono {
		st = append(st, sym)
	}
	if len(st) == 1 {
		return nil
	}
	return st
}
