package pdf

import (
	"fmt"
	"strconv"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/typeset/document"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// assignIDs gives every section its anchor: the one it has, or a made one.
func (b *builder) assignIDs(bs ast.Blocks) {
	for _, blk := range bs {
		switch blk := blk.(type) {
		case *ast.Section:
			id := blk.ID
			if id == "" {
				b.anon++
				id = fmt.Sprintf("_section_%d", b.anon)
			}
			b.ids[blk] = id
			b.assignIDs(blk.Blocks)
		case *ast.BlockNode:
			b.assignIDs(blk.Blocks)
		}
	}
}

// tocLevels is the deepest section level the contents list.
func (b *builder) tocLevels() int {
	if n, err := strconv.Atoi(b.attrs["toclevels"]); err == nil && n >= 0 && n <= 5 {
		return n
	}
	return 2
}

// toc sets the table of contents: a line for each section, the title, a dot
// leader and the page, all of it a link to the section.
func (b *builder) toc(root ast.Blocks) error {
	th := b.th
	title := b.attrs["toc-title"]
	if title == "" {
		title = "Table of Contents"
	}
	l := th.Heading.Levels[min(1, len(th.Heading.Levels)-1)]
	vl, err := b.format([]any{title}, frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(th.Heading.Color),
	}, th.Heading.Font, l.Size.SP, l.Leading.SP, b.width, frontend.HAlignLeft)
	if err != nil {
		return err
	}
	bl := b.add(vl, l.SpaceBefore.SP, l.SpaceAfter.SP, 0)
	bl.KeepWithNext, bl.KeepTogether = true, true
	var walk func(bs ast.Blocks) error
	walk = func(bs ast.Blocks) error {
		for _, blk := range bs {
			if err := b.ctx.Err(); err != nil {
				return err
			}
			switch blk := blk.(type) {
			case *ast.Section:
				if blk.Level <= b.tocLevels() && !discrete(blk) {
					if err := b.tocLine(blk); err != nil {
						return err
					}
				}
				if err := walk(blk.Blocks); err != nil {
					return err
				}
			case *ast.BlockNode:
				if err := walk(blk.Blocks); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return err
	}
	if n := len(b.blocks); n > 0 {
		b.blocks[n-1].SpaceAfter = th.Base.SpaceAfter.SP * 2
	}
	return nil
}

func (b *builder) tocLine(s *ast.Section) error {
	th := b.th
	id := b.ids[s]
	indent := b.indent(max(s.Level-1, 0))
	items := append(b.inlines(b.sectionTitle(s)), "\t"+strconv.Itoa(b.pages.sections[id]))
	vl, err := b.format(items, frontend.TypesettingSettings{
		frontend.SettingColor:     string(th.Base.Color),
		frontend.SettingHyperlink: document.Hyperlink{Local: id},
		frontend.SettingTabStops:  []frontend.TabStop{{Fraction: 1, Align: node.TabAlignRight, Leader: " . "}},
	}, th.Base.Font, th.Base.Size.SP, th.Base.Leading.SP, b.width-indent, frontend.HAlignLeft)
	if err != nil {
		return err
	}
	b.add(vl, 0, th.List.Space.SP, indent)
	return nil
}
