package pdf

import (
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/render/pdf/asciimath"
	"github.com/dihedron/galley/pkg/render/pdf/mathtex"
	"github.com/dihedron/galley/pkg/typeset/font"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/frontend/math/mathfont"
	"github.com/dihedron/galley/pkg/typeset/frontend/math/mathml"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// mathFont is the math font at the size of the text, loaded on the first
// formula.
func (b *builder) mathFont() (*font.Font, error) {
	if b.mathFnt == nil {
		face, err := b.f.LoadFace(&frontend.FontSource{Name: mathfont.Name, Data: mathfont.Data()})
		if err != nil {
			return nil, err
		}
		b.mathFnt = font.NewFont(face, b.th.Base.Size.SP)
	}
	return b.mathFnt, nil
}

// notation is the notation of a formula: the one it names, else the stem
// attribute of the document, else asciimath, as in AsciiDoc.
func (b *builder) notation(n string) string {
	if n != "" {
		return n
	}
	switch b.attrs["stem"] {
	case "latexmath", "tex", "latex":
		return "latexmath"
	}
	return "asciimath"
}

// formula sets a formula in the math font: a box on the baseline, or for
// display math the box of a line to be centred. An error is a formula galley
// cannot read or set; the caller shows its source and the error is reported.
func (b *builder) formula(notation, src string, display bool) (*node.HList, error) {
	var mml string
	switch notation {
	case "latexmath":
		var err error
		if mml, err = mathtex.ToMathML(src, display); err != nil {
			return nil, err
		}
	case "asciimath":
		var err error
		if mml, err = asciimath.ToMathML(src, display); err != nil {
			return nil, err
		}
	default:
		return nil, errNotation(notation)
	}
	fnt, err := b.mathFont()
	if err != nil {
		return nil, err
	}
	return mathml.Render([]byte(mml), fnt)
}

type errNotation string

func (e errNotation) Error() string { return "the notation " + string(e) + " is not supported yet" }

// inlineFormula is stem:[...] in a paragraph.
func (b *builder) inlineFormula(n *ast.Stem) []any {
	hl, err := b.formula(b.notation(n.Notation), n.Value, false)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.math", n.Span, "the formula %q is shown as it was written: %v", n.Value, err)
		return []any{n.Value}
	}
	return []any{hl}
}

// formulaBlock is a [stem] block: display math centred between paragraphs,
// tagged Formula with its source as the alternative text.
func (b *builder) formulaBlock(blk *ast.BlockNode, depth int) error {
	src := strings.TrimSpace(blk.Lines)
	if src == "" {
		return nil
	}
	hl, err := b.formula(b.notation(blk.Attributes["notation"]), src, true)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.math", blk.Span, "the formula is shown as it was written: %v", err)
		return b.code(blk.Lines, "", blk.Span, depth)
	}
	avail := b.width - b.indent(depth)
	x := b.indent(depth)
	if hl.Width < avail {
		x += (avail - hl.Width) / 2
	}
	vl := node.Vpack(hl)
	if b.ua {
		b.tag(vl, "Formula", src)
	}
	gap := b.th.Base.SpaceAfter.SP
	b.add(vl, gap, gap, x)
	return nil
}
