// Package common holds what the renderers share: the numbers of the sections
// and the walk over the blocks of a document.
package common

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// unnumbered are the section styles that never get a number.
var unnumbered = map[string]bool{
	"preface": true, "abstract": true, "partintro": true, "dedication": true, "colophon": true,
	"glossary": true, "bibliography": true, "index": true, "synopsis": true,
	"discrete": true, "float": true,
}

// Discrete says that s is a floating title: a heading that is no part of the
// outline, with no number, no line in the table of contents and no bookmark.
func Discrete(s *ast.Section) bool { return s.Style == "discrete" || s.Style == "float" }

// NumberSections gives the sections their numbers where the sectnums attribute
// (or its old name, numbered) is set, see ast.Section.Numbered: 1., 1.1., down to sectnumlevels (3 by
// default), and Appendix A: for an appendix. Parts (level 0) and the special
// sections, with what is inside them, have none.
func NumberSections(doc *ast.Document, appendixLabel string) map[*ast.Section]string {
	depth := 3
	if n, err := strconv.Atoi(doc.Attributes["sectnumlevels"]); err == nil && n >= 0 {
		depth = n
	}
	nums := map[*ast.Section]string{}
	var count [8]int
	appendix := 0
	var walk func(bs ast.Blocks)
	walk = func(bs ast.Blocks) {
		for _, blk := range bs {
			switch blk := blk.(type) {
			case *ast.Section:
				l := blk.Level
				switch {
				case l == 0:
					walk(blk.Blocks)
				case blk.Style == "appendix" && l == 1 && blk.Numbered:
					appendix++
					nums[blk] = AppendixPrefix(appendixLabel, appendix)
				case !blk.Numbered:
					walk(blk.Blocks)
				case l >= 1 && l <= depth && l < len(count) && !unnumbered[blk.Style]:
					count[l]++
					for k := l + 1; k < len(count); k++ {
						count[k] = 0
					}
					parts := make([]string, 0, l)
					for k := 1; k <= l; k++ {
						parts = append(parts, strconv.Itoa(count[k]))
					}
					nums[blk] = strings.Join(parts, ".") + ". "
					walk(blk.Blocks)
				}
				if blk.Style == "appendix" && l == 1 {
					walk(blk.Blocks)
				}
			case *ast.BlockNode:
				walk(blk.Blocks)
			}
		}
	}
	walk(doc.Blocks)
	return nums
}

// AppendixPrefix is "Appendix A: ", or "A. " when there is no label.
func AppendixPrefix(label string, n int) string {
	letter := string(rune('A' + (n-1)%26))
	if label == "" {
		return letter + ". "
	}
	return label + " " + letter + ": "
}

// Walk calls fn for every block of bs and of the blocks inside them, in
// document order.
func Walk(bs ast.Blocks, fn func(ast.Block)) {
	for _, blk := range bs {
		fn(blk)
		switch blk := blk.(type) {
		case *ast.Section:
			Walk(blk.Blocks, fn)
		case *ast.BlockNode:
			Walk(blk.Blocks, fn)
		case *ast.List:
			for _, it := range blk.Items {
				Walk(it.Blocks, fn)
			}
		case *ast.Table:
			for _, rows := range [][]*ast.Row{blk.Header, blk.Body, blk.Footer} {
				for _, row := range rows {
					for _, c := range row.Cells {
						Walk(c.Blocks, fn)
					}
				}
			}
		}
	}
}

// rtlLangs are the languages written right to left: Arabic, Persian, Hebrew,
// Urdu, Pashto, Sindhi, Kurdish (Sorani), Yiddish and Divehi.
var rtlLangs = map[string]bool{"ar": true, "fa": true, "he": true, "iw": true, "ur": true, "ps": true, "sd": true, "ckb": true, "yi": true, "dv": true}

// IsRTLLang tells whether a language tag (ar, ar-EG, fa_IR) is written right to left.
func IsRTLLang(tag string) bool {
	tag = strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(tag, "-_"); i >= 0 {
		tag = tag[:i]
	}
	return rtlLangs[tag]
}

// IsRTL tells whether the document is set right to left: the dir
// attribute says so (rtl or ltr), and without it the language does.
func IsRTL(attrs map[string]string) bool {
	switch strings.ToLower(strings.TrimSpace(attrs["dir"])) {
	case "rtl":
		return true
	case "ltr":
		return false
	}
	return IsRTLLang(attrs["lang"])
}
