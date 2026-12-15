package pdf

import (
	"strconv"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// footnote sets the text of a footnote and keeps it for the block that holds
// the reference: the page builder puts it at the foot of the page.
func (b *builder) footnote(n *ast.Footnote) {
	c := b.th.Footnote
	settings := frontend.TypesettingSettings{frontend.SettingColor: string(b.th.Base.Color)}
	lead := append(b.noteNumber(c.Size.SP, n.Number), " ")
	var opts []frontend.TypesettingOption
	if c.Indent.SP > 0 { // the text of the note hangs from the indent, as its later lines do
		lead = append(b.noteNumber(c.Size.SP, n.Number), "\t")
		settings[frontend.SettingTabStops] = []frontend.TabStop{{Position: c.Indent.SP}}
		opts = append(opts, frontend.IndentLeft(c.Indent.SP, -1))
	}
	vl, err := b.format(append(lead, b.inlines(n.Content)...), settings,
		b.th.Base.Font, c.Size.SP, c.Leading.SP, b.noteWidth, b.alignment(), opts...)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.footnote", n.Span, "a footnote is left out: %v", err)
		return
	}
	b.pending = append(b.pending, vl)
}

// noteNumber is the number that begins a note, raised like the reference to
// it in the text.
func (b *builder) noteNumber(size bag.ScaledPoint, number int) []any {
	return b.span(frontend.TypesettingSettings{
		frontend.SettingSize: size * 7 / 10, frontend.SettingYOffset: size * 35 / 100,
	}, ast.Inlines{&ast.Text{Value: strconv.Itoa(number)}})
}

// noteSeparator is the short rule above the footnotes of a page.
func (b *builder) noteSeparator(width bag.ScaledPoint) *node.VList {
	r := node.NewRule()
	r.Width, r.Height = width/4, bag.MustSP("0.5pt")
	above, below := fixedGlue(bag.MustSP("6pt")), fixedGlue(bag.MustSP("3pt"))
	rule := node.Hpack(r)
	if b.rtl { // the short rule starts at the right edge
		gap := fixedGlue(width - r.Width)
		node.InsertBefore(rule.List, rule.List, gap)
		rule = node.Hpack(gap)
	}
	node.InsertAfter(above, above, rule)
	node.InsertAfter(above, rule, below)
	return node.Vpack(above)
}

// collectBlockNotes finds the [footnote] blocks of a document by id.
func collectBlockNotes(bs ast.Blocks) map[string]*ast.BlockNode {
	notes := map[string]*ast.BlockNode{}
	walkBlocks(bs, func(blk ast.Block) {
		if n, ok := blk.(*ast.BlockNode); ok && n.Name == "open" && n.Style == "footnote" && n.ID != "" {
			notes[n.ID] = n
		}
	})
	return notes
}

// blockNote sets a footnote whose text is blocks: the number hangs in the
// margin of the note and the blocks are set beside it at the size of the
// notes, one above the other. Like any note it goes at the foot of the page
// of the reference and does not split between pages.
func (b *builder) blockNote(n *ast.Footnote, blk *ast.BlockNode) {
	c := b.th.Footnote
	indent := c.BlockIndent.SP
	if indent <= 0 {
		indent = c.Indent.SP
	}
	if indent <= 0 {
		indent = b.th.Base.Size.SP * 3 / 2
	}
	sub := b.fresh(b.pages)
	sub.obs = render.DiagnosticsOnly(b.obs)
	th := *b.th
	th.Base.Size, th.Base.Leading = c.Size, c.Leading
	sub.th = &th
	sub.width = b.noteWidth - indent
	sub.th.Base.SpaceAfter = c.BlockGap // the blocks of the note are this far apart
	sub.blockNotes = nil                // no note inside a note
	if err := sub.sequence(blk.Blocks, 0); err != nil {
		b.report(render.SeverityWarning, "pdf.footnote", n.Span, "a footnote is left out: %v", err)
		return
	}
	b.diags = append(b.diags, sub.diags...)
	b.pendingTerms = append(b.pendingTerms, sub.pendingTerms...)
	if len(sub.blocks) == 0 {
		return
	}
	vl := stack(sub.blocks)
	tail := vl.List
	for tail.Next() != nil {
		tail = tail.Next()
	}
	node.InsertAfter(vl.List, tail, fixedGlue(max(c.BlockGap.SP, sub.blocks[len(sub.blocks)-1].SpaceAfter))) // room before the next note, and for a picture that hangs below the text
	vl = node.Vpack(vl.List)
	vl.ShiftX = indent
	if b.rtl { // the number is in the margin on the right
		vl.ShiftX = 0
	}
	label, err := b.format(b.noteNumber(c.Size.SP, n.Number), frontend.TypesettingSettings{frontend.SettingColor: string(b.th.Base.Color)},
		b.th.Base.Font, c.Size.SP, c.Leading.SP, indent, frontend.HAlignLeft)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.footnote", n.Span, "a footnote is left out: %v", err)
		return
	}
	// the label is a box of no width at the start of the first line, drawn
	// to the left of the text
	if line, lab := firstLine(vl), firstLine(label); line != nil && lab != nil {
		back, fwd := fixedGlue(-indent), fixedGlue(indent-lab.Width)
		if b.rtl { // from the start of the line to the margin at its end, and back
			back, fwd = fixedGlue(sub.width), fixedGlue(-sub.width-lab.Width)
		}
		node.InsertAfter(back, back, lab)
		node.InsertAfter(back, lab, fwd)
		holder := node.Hpack(back)
		holder.Width, holder.Height, holder.Depth = 0, 0, 0
		line.List = node.InsertBefore(line.List, line.List, holder)
	}
	b.pending = append(b.pending, vl)
}

// firstLine is the first line of text of a box: the first HList met going
// down through the boxes inside it.
func firstLine(vl *node.VList) *node.HList {
	for n := vl.List; n != nil; n = n.Next() {
		switch n := n.(type) {
		case *node.HList:
			return n
		case *node.VList:
			if hl := firstLine(n); hl != nil {
				return hl
			}
		}
	}
	return nil
}
