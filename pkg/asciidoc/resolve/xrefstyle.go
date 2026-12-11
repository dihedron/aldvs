package resolve

import (
	"slices"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// StyleXrefs applies :xrefstyle: to the xrefs whose text the resolver made
// (ast.Xref.Auto), as Asciidoctor does:
//
//	basic  the title of the target: what the resolver already wrote
//	short  "Figure 1", "Table 2", "Section 1.2", "Chapter 3", "Appendix A"
//	full   "Figure 1, Caption", "Section 1.2, “Title”"
//
// The numbers are those of the renderers: nums holds the ones of the sections
// (common.NumberSections) and the captions are counted here in document
// order, figures (an image with a title), tables and examples, as the
// renderers do. label gives the word for a key of pkg/locale (caption.figure,
// caption.appendix, signifier.chapter, signifier.part, reference.section); the
// attributes chapter-refsig, section-refsig and so on win over it. A target
// with a reference text of its own, a section with no number and a caption
// with no label (:figure-caption!:) keep the text they have.
func StyleXrefs(doc *ast.Document, nums map[*ast.Section]string, label func(key string) string) {
	style := doc.Attributes["xrefstyle"]
	if style != "short" && style != "full" {
		return
	}
	word := func(refsig, key string) string {
		if v := strings.TrimSpace(doc.Attributes[refsig]); v != "" {
			return v
		}
		return label(key)
	}
	type target struct{ prefix, title string }
	targets := map[string]target{}
	var figures, tables, examples int
	count := func(n *int, unsetAttr string) int {
		if slices.Contains(doc.Unset, unsetAttr) {
			return 0
		}
		*n++
		return *n
	}
	eachBlock(doc.Blocks, func(b ast.Block) {
		m := metaOf(b)
		if m == nil {
			return
		}
		plain := ast.PlainText(m.Title)
		var prefix string
		switch b := b.(type) {
		case *ast.Section:
			num := strings.TrimRight(strings.TrimSpace(nums[b]), ".:")
			switch {
			case num == "":
			case b.Style == "appendix":
				prefix = num // "Appendix A": the label is in the number
			case b.Level == 1 && doc.Attributes["doctype"] == "book":
				prefix = word("chapter-refsig", "signifier.chapter") + " " + num
			default:
				prefix = word("section-refsig", "reference.section") + " " + num
			}
			if prefix != "" && style == "full" {
				plain = "“" + plain + "”"
			}
		case *ast.Table:
			if plain != "" {
				if n := count(&tables, "table-caption"); n > 0 {
					prefix = label("caption.table") + " " + strconv.Itoa(n)
				}
			}
		case *ast.Macro:
			if b.Name == "image" && plain != "" {
				if n := count(&figures, "figure-caption"); n > 0 {
					prefix = label("caption.figure") + " " + strconv.Itoa(n)
				}
			}
		case *ast.BlockNode:
			if b.Name == "example" && plain != "" {
				if n := count(&examples, "example-caption"); n > 0 {
					prefix = label("caption.example") + " " + strconv.Itoa(n)
				}
			}
		}
		if prefix != "" && m.ID != "" && m.Reftext == "" { // every caption counts, only those with an id are named
			targets[m.ID] = target{prefix, plain}
		}
	})
	walkInlines(doc, func(n ast.Inline) {
		x, ok := n.(*ast.Xref)
		if !ok || !x.Auto {
			return
		}
		t, ok := targets[x.Ref]
		if !ok {
			return
		}
		text := t.prefix
		if style == "full" && t.title != "" {
			text += ", " + t.title
		}
		x.Content = ast.Inlines{&ast.Text{Span: x.Span, Value: text}}
	})
}
