package pdf

import (
	"unicode"
	"unicode/utf8"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// capHeight is the height of a capital letter in em, near enough for the
// faces in use.
const capHeight = 0.7

// dropCap takes the first letter off the paragraph in, and has it stand
// as a big floated letter that the paragraph runs round. It returns in as it
// is when the paragraph does not start with a letter.
func (b *builder) dropCap(in ast.Inlines) ast.Inlines {
	if b.float != nil || len(in) == 0 {
		return in
	}
	t, ok := in[0].(*ast.Text)
	if !ok {
		return in
	}
	r, n := utf8.DecodeRuneInString(t.Value)
	if !unicode.IsLetter(r) {
		return in
	}
	th := b.th
	dc := th.DropCap
	lines := dc.Lines
	if lines < 2 {
		lines = 3
	}
	lead := th.Base.Leading.SP
	// the capital stands on the last line it spans and reaches the top of the first
	span := bag.ScaledPoint(lines-1)*lead + bag.ScaledPointFromFloat(b.capHeight(th.Base.Font)*th.Base.Size.SP.ToPT())
	size := bag.ScaledPointFromFloat(span.ToPT() / b.capHeight(b.partFont(dc.Font)))
	col := dc.Color
	if col == "" {
		col = th.Base.Color
	}
	vl, err := b.format([]any{string(r)}, frontend.TypesettingSettings{frontend.SettingColor: string(col)},
		b.partFont(dc.Font), size, size, b.width, frontend.HAlignLeft)
	if err != nil {
		return in
	}
	var line *node.HList
	for e := vl.List; e != nil && line == nil; e = e.Next() {
		line, _ = e.(*node.HList)
	}
	if line == nil {
		return in
	}
	var w bag.ScaledPoint
	for e := line.List; e != nil; e = e.Next() {
		if g, ok := e.(*node.Glue); ok && g.StretchOrder > 0 {
			continue
		}
		ew, _, _ := node.Dimensions(e, e, node.Horizontal)
		w += ew
	}
	gap := dc.Gap.SP
	if gap <= 0 {
		gap = th.Image.WrapGap.SP
	}
	// the box is as tall as the lines it spans, so that exactly those are indented
	letterH := vl.Height
	vl.Width, vl.Height, vl.Depth = w, bag.ScaledPoint(lines)*lead-gap, 0
	b.float = &floated{box: vl, stand: letterH - bag.ScaledPoint(lines-1)*lead}
	out := append(ast.Inlines{}, in...)
	rest := *t
	rest.Value = t.Value[n:]
	out[0] = &rest
	return out
}
