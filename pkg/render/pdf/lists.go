package pdf

import (
	"fmt"
	"strconv"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/document"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// caption is a numbered figure or table title that lof:: and lot:: list.
type caption struct {
	kind string // "lof" or "lot"
	text ast.Inlines
	key  string // the page the caption fell on is found under this key
	id   string // the destination of the caption, for the link; "" when it has none
}

// register records a numbered caption for the lists and gives the key under
// which the layout will say where it fell.
func (b *builder) register(kind string, text ast.Inlines, id string) string {
	c := caption{kind: kind, text: text, key: fmt.Sprintf("\x00%s%d", kind, len(b.caps)), id: id}
	b.caps = append(b.caps, c)
	return c.key
}

// listed records the caption that is set next, and tags the next block
// added (the caption) with its key. The caption is the destination of the
// link in the list, with the id of the block if it has one.
func (b *builder) listed(kind string, text ast.Inlines) {
	if b.pendingID == "" {
		b.pendingID = fmt.Sprintf("_%s-%d", kind, len(b.caps)+1)
	}
	b.pendingTerms = append(b.pendingTerms, b.register(kind, text, b.pendingID))
}

// hasLists tells whether the document has a lof:: or lot:: macro; like the
// table of contents they need the page numbers of an earlier pass.
func hasLists(bs ast.Blocks) bool {
	found := false
	walkBlocks(bs, func(blk ast.Block) {
		if m, ok := blk.(*ast.Macro); ok && (m.Name == "lof" || m.Name == "lot") {
			found = true
		}
	})
	return found
}

// captionList sets the list of figures or of tables: a line for each
// caption of the pass before, its title, a dot leader and the page.
func (b *builder) captionList(kind, key string) error {
	th := b.th
	title := b.label(key, th.Heading.Font)
	l := th.Heading.Levels[min(1, len(th.Heading.Levels)-1)]
	vl, err := b.format([]any{title}, frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(th.Heading.Color),
	}, th.Heading.Font, l.Size.SP, l.Leading.SP, b.width, frontend.HAlignLeft)
	if err != nil {
		return err
	}
	bl := b.add(vl, l.SpaceBefore.SP, l.SpaceAfter.SP, 0)
	bl.KeepWithNext, bl.KeepTogether = true, true
	for _, c := range b.prevCaps {
		if c.kind != kind {
			continue
		}
		page := ""
		if p := b.pages.terms[c.key]; len(p) > 0 {
			page = strconv.Itoa(p[0])
		}
		settings := frontend.TypesettingSettings{
			frontend.SettingColor:    string(th.Base.Color),
			frontend.SettingTabStops: []frontend.TabStop{{Fraction: 1, Align: node.TabAlignRight, Leader: " . "}},
		}
		if c.id != "" {
			settings[frontend.SettingHyperlink] = document.Hyperlink{Local: c.id}
		}
		vl, err := b.format(append(b.inlines(c.text), "\t"+page), settings, th.Base.Font, th.Base.Size.SP, th.Base.Leading.SP, b.width, frontend.HAlignLeft)
		if err != nil {
			return err
		}
		b.add(vl, 0, th.List.Space.SP, 0)
	}
	if n := len(b.blocks); n > 0 {
		b.blocks[n-1].SpaceAfter = th.Base.SpaceAfter.SP * 2
	}
	return nil
}
