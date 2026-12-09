package pdf

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/pdf/asciimath"
	"github.com/dihedron/aldvs/pkg/render/pdf/mathtex"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/font"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/frontend/math/mathfont"
	"github.com/dihedron/aldvs/pkg/typeset/frontend/math/mathml"
	"github.com/dihedron/aldvs/pkg/typeset/node"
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
// display math the box of a line to be centred. An error is a formula aldvs
// cannot read or set; the caller shows its source and the error is reported.
func (b *builder) formula(notation, src string, display bool) (*node.HList, error) {
	var mml string
	switch notation {
	case "latexmath":
		var err error
		if mml, err = mathtex.ToMathML(b.eqrefs(src), display, b.texMacros()); err != nil {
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

// texMacros are the TeX commands the document defines: every attribute whose
// name starts with tex-macro holds one \newcommand, for example
// :tex-macro-reals: \newcommand{\R}{\mathbb{R}}. The attribute names are
// lower case, so the command is read from the value. One that cannot be read
// is reported once.
func (b *builder) texMacros() map[string]string {
	if b.macros != nil {
		return b.macros
	}
	b.macros = map[string]string{}
	names := make([]string, 0, len(b.attrs))
	for k := range b.attrs {
		if strings.HasPrefix(k, "tex-macro") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		if name, body, ok := mathtex.Newcommand(b.attrs[k]); ok {
			b.macros[name] = body
		} else {
			b.report(render.SeverityWarning, "pdf.math", ast.Span{}, "the attribute %s is not a \\newcommand{\\name}{definition}: it is ignored", k)
		}
	}
	return b.macros
}

var eqrefRx = regexp.MustCompile(`\\eqref\{([^{}]*)\}`)

// eqrefs replaces \eqref{id} in TeX by the number of the equation with that
// id, (2); an id that names no numbered equation gives (?).
func (b *builder) eqrefs(src string) string {
	return eqrefRx.ReplaceAllStringFunc(src, func(m string) string {
		if n, ok := b.eqID[eqrefRx.FindStringSubmatch(m)[1]]; ok {
			return fmt.Sprintf(`\text{(%d)}`, n)
		}
		return `\text{(?)}`
	})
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
	return breakable(hl)
}

// breakable gives the formula to the paragraph: as one box, or, when it has
// break penalties after its relations and binary operators (an inline
// a = b + c), as its nodes, so that a long one may break across lines there.
func breakable(hl *node.HList) []any {
	var items []any
	hasPenalty := false
	for n := hl.List; n != nil; n = n.Next() {
		if _, ok := n.(*node.Penalty); ok {
			hasPenalty = true
		}
		items = append(items, n)
	}
	if !hasPenalty {
		return []any{hl}
	}
	return items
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
	var vl *node.VList
	if b.hasEquationNumber(blk) {
		if vl, err = b.numberedFormula(hl, avail, b.eqNum[blk]); err != nil {
			return err
		}
	} else {
		if hl.Width < avail {
			x += (avail - hl.Width) / 2
		}
		vl = node.Vpack(hl)
	}
	if b.ua {
		b.tag(vl, "Formula", src)
	}
	gap := b.th.Base.SpaceAfter.SP
	b.add(vl, gap, gap, x)
	return nil
}

// numberEquations numbers the display formulas that carry a number, in the
// order of the document, before the first pass: a reference may come before
// the equation it names.
func (b *builder) numberEquations(bs ast.Blocks) {
	for _, blk := range bs {
		switch blk := blk.(type) {
		case *ast.Section:
			b.numberEquations(blk.Blocks)
		case *ast.BlockNode:
			if blk.Name == "stem" && strings.TrimSpace(blk.Lines) != "" && b.hasEquationNumber(blk) {
				n := len(b.eqNum) + 1
				b.eqNum[blk] = n
				if blk.ID != "" {
					b.eqID[blk.ID] = n
				}
			}
			b.numberEquations(blk.Blocks)
		case *ast.List:
			for _, it := range blk.Items {
				b.numberEquations(it.Blocks)
			}
		case *ast.Table:
			for _, rows := range [][]*ast.Row{blk.Header, blk.Body, blk.Footer} {
				for _, row := range rows {
					for _, c := range row.Cells {
						b.numberEquations(c.Blocks)
					}
				}
			}
		}
	}
}

// equationRef is what an xref to a numbered equation shows: its number in
// parentheses, as long as the author gave no text of their own.
func (b *builder) equationRef(x *ast.Xref) (ast.Inlines, bool) {
	n, ok := b.eqID[x.Ref]
	if !ok || len(x.Content) != 1 {
		return nil, false
	}
	if t, isText := x.Content[0].(*ast.Text); !isText || t.Value != "["+x.Ref+"]" {
		return nil, false
	}
	return ast.Inlines{&ast.Text{Span: x.Span, Value: fmt.Sprintf("(%d)", n)}}, true
}

// hasEquationNumber tells whether a display formula carries an equation number: the
// document sets eqnums (and not to none), or the block has an id.
func (b *builder) hasEquationNumber(blk *ast.BlockNode) bool {
	if v, ok := b.attrs["eqnums"]; ok && v != "none" {
		return true
	}
	return blk.ID != ""
}

// numberedFormula sets a line with the formula centred and its number, (1),
// (2), ..., against the right edge. The number takes room: a wide formula
// moves left of the centre before it would run into it.
func (b *builder) numberedFormula(hl *node.HList, avail bag.ScaledPoint, n int) (*node.VList, error) {
	label := fmt.Sprintf("(%d)", n)
	th := b.th
	// the label is as wide as its text: a margin of two digits and the parentheses
	room := bag.ScaledPoint(float64(th.Base.Size.SP) * 3.2)
	indent := (avail - hl.Width) / 2
	if indent+hl.Width+room > avail {
		indent = max(0, avail-hl.Width-room)
	}
	settings := frontend.TypesettingSettings{
		frontend.SettingColor:    string(th.Base.Color),
		frontend.SettingTabStops: []frontend.TabStop{{Fraction: 1, Align: node.TabAlignRight}},
	}
	return b.format([]any{hl, "\t", label}, settings, th.Base.Font, th.Base.Size.SP, th.Base.Leading.SP, avail,
		frontend.HAlignLeft, frontend.IndentLeft(indent, 1))
}
