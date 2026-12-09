package pdf

import (
	"slices"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

// rtlLangs are the languages written right to left: Arabic, Persian, Hebrew,
// Urdu, Pashto, Sindhi, Kurdish (Sorani), Yiddish and Divehi.
var rtlLangs = map[string]bool{"ar": true, "fa": true, "he": true, "iw": true, "ur": true, "ps": true, "sd": true, "ckb": true, "yi": true, "dv": true}

// isRTLLang tells whether a language tag (ar, ar-EG, fa_IR) is written right to left.
func isRTLLang(tag string) bool {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	return rtlLangs[tag]
}

// documentIsRTL tells whether the document is set right to left: the dir
// attribute says so (rtl or ltr), and without it the language does.
func documentIsRTL(attrs map[string]string) bool {
	switch strings.ToLower(strings.TrimSpace(attrs["dir"])) {
	case "rtl":
		return true
	case "ltr":
		return false
	}
	return isRTLLang(attrs["lang"])
}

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
// is done on the table before it is built, and only when no cell spans
// several rows, where the position of a cell follows from the rows above it.
func mirrorTable(t *frontend.Table, rows []*ast.Row) bool {
	for _, r := range rows {
		for _, c := range r.Cells {
			if c.RowSpan > 1 {
				return false
			}
		}
	}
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
	return true
}

// stackFor is the fonts a paragraph in the family main may draw with, glyph
// by glyph: main, the fallback font of the theme if it has one, the mono
// font. nil when there is nothing to fall back to.
func (b *builder) stackFor(main *frontend.FontFamily) []*frontend.FontFamily {
	mono, fb := b.fam[fontMono], b.fam[fontFallback]
	st := []*frontend.FontFamily{main}
	if fb != nil && fb != main {
		st = append(st, fb)
	}
	if mono != nil && mono != main {
		st = append(st, mono)
	}
	if len(st) == 1 {
		return nil
	}
	return st
}
