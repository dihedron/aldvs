package pdf

import (
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render/common"
)

// discrete says that s is a floating title (see common.Discrete).
func discrete(s *ast.Section) bool { return common.Discrete(s) }

// numberSections gives the sections their numbers (see common.NumberSections).
func numberSections(doc *ast.Document, appendixLabel string) map[*ast.Section]string {
	return common.NumberSections(doc, appendixLabel)
}

// sectionTitle is the title of a section with its number in front.
func (b *builder) sectionTitle(s *ast.Section) ast.Inlines {
	if n := b.nums[s]; n != "" {
		return append(ast.Inlines{&ast.Text{Value: n}}, s.Title...)
	}
	return s.Title
}
