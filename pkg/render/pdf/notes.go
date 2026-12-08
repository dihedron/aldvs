package pdf

import (
	"strconv"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// footnote sets the text of a footnote and keeps it for the block that holds
// the reference: the page builder puts it at the foot of the page.
func (b *builder) footnote(n *ast.Footnote) {
	c := b.th.Footnote
	settings := frontend.TypesettingSettings{frontend.SettingColor: string(b.th.Base.Color)}
	lead := []any{strconv.Itoa(n.Number) + ". "}
	var opts []frontend.TypesettingOption
	if c.Indent.SP > 0 { // the text of the note hangs from the indent, as its later lines do
		lead = []any{strconv.Itoa(n.Number) + ".", "\t"}
		settings[frontend.SettingTabStops] = []frontend.TabStop{{Position: c.Indent.SP}}
		opts = append(opts, frontend.IndentLeft(c.Indent.SP, -1))
	}
	vl, err := b.format(append(lead, b.inlines(n.Content)...), settings,
		b.th.Base.Font, c.Size.SP, c.Leading.SP, b.noteWidth, frontend.HAlignLeft, opts...)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.footnote", n.Span, "a footnote is left out: %v", err)
		return
	}
	b.pending = append(b.pending, vl)
}

// noteSeparator is the short rule above the footnotes of a page.
func (b *builder) noteSeparator(width bag.ScaledPoint) *node.VList {
	r := node.NewRule()
	r.Width, r.Height = width/4, bag.MustSP("0.5pt")
	above, below := fixedGlue(bag.MustSP("6pt")), fixedGlue(bag.MustSP("3pt"))
	rule := node.Hpack(r)
	node.InsertAfter(above, above, rule)
	node.InsertAfter(above, rule, below)
	return node.Vpack(above)
}
