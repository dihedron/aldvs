package pdf

import (
	"strconv"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

// unnumbered are the section styles that never get a number.
var unnumbered = map[string]bool{
	"preface": true, "abstract": true, "partintro": true, "dedication": true, "colophon": true,
	"glossary": true, "bibliography": true, "index": true, "synopsis": true,
	"discrete": true, "float": true,
}

// discrete says that s is a floating title: a heading that is no part of the
// outline, with no number, no line in the table of contents and no bookmark.
func discrete(s *ast.Section) bool { return s.Style == "discrete" || s.Style == "float" }

// numberSections gives the sections their numbers where the sectnums attribute
// (or its old name, numbered) is set, see ast.Section.Numbered: 1., 1.1., down to sectnumlevels (3 by
// default), and Appendix A: for an appendix. Parts (level 0) and the special
// sections, with what is inside them, have none.
func numberSections(doc *ast.Document, appendixLabel string) map[*ast.Section]string {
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
					nums[blk] = appendixPrefix(appendixLabel, appendix)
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

// sectionTitle is the title of a section with its number in front.
func (b *builder) sectionTitle(s *ast.Section) ast.Inlines {
	if n := b.nums[s]; n != "" {
		return append(ast.Inlines{&ast.Text{Value: n}}, s.Title...)
	}
	return s.Title
}

// appendixPrefix is "Appendix A: ", or "A. " when there is no label.
func appendixPrefix(label string, n int) string {
	letter := string(rune('A' + (n-1)%26))
	if label == "" {
		return letter + ". "
	}
	return label + " " + letter + ": "
}
