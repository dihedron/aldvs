package pdf

import (
	"github.com/dihedron/galley/pkg/typeset/document"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// tag marks the content of n as an element of the structure tree with the
// given role, a child of the element the builder is inside; the library
// writes the marked content and the tree.
func (b *builder) tag(n interface{ SetAttribute(string, any) }, role, alt string) *document.StructureElement {
	se := &document.StructureElement{Role: role, Alt: alt}
	if b.parent != nil {
		b.parent.AddChild(se)
	}
	n.SetAttribute("tag", se)
	return se
}

// retag changes the role of a block already added; it does nothing unless
// the file is tagged.
func (b *builder) retag(vl *node.VList, role, alt string) {
	if !b.ua {
		return
	}
	if se, ok := vl.Attributes["tag"].(*document.StructureElement); ok {
		se.Role, se.Alt = role, alt
		return
	}
	b.tag(vl, role, alt)
}

// within runs f with se as the parent of the elements it tags.
func (b *builder) within(se *document.StructureElement, f func() error) error {
	saved := b.parent
	b.parent = se
	defer func() { b.parent = saved }()
	return f()
}

// container makes an element that holds others, a child of the current
// parent; it is nil unless the file is tagged.
func (b *builder) container(role string) *document.StructureElement {
	if !b.ua {
		return nil
	}
	se := &document.StructureElement{Role: role}
	if b.parent != nil {
		b.parent.AddChild(se)
	}
	return se
}

// adoptTags puts the elements that were drawn on a page and have no parent
// under the root of the tree, in the order of the pages.
func adoptTags(d *document.PDFDocument) {
	root := d.RootStructureElement
	if root == nil {
		return
	}
	seen := map[*document.StructureElement]bool{root: true}
	for _, pg := range d.Pages {
		for _, se := range pg.StructureElements {
			for se.Parent != nil {
				se = se.Parent
			}
			if !seen[se] {
				seen[se] = true
				root.AddChild(se)
			}
		}
	}
}

// tagRow tags a row of a table as a TR of the table, and the cells in it as
// TH, with the scope of a column, or TD; spans holds the columns and rows
// each cell covers.
func (b *builder) tagRow(hl *node.HList, table *document.StructureElement, header bool, spans [][2]int) {
	if !b.ua {
		return
	}
	tr := &document.StructureElement{Role: "TR"}
	table.AddChild(tr)
	hl.SetAttribute("tag", tr)
	k := 0
	for n := hl.List; n != nil; n = n.Next() {
		cell, ok := n.(*node.VList)
		if !ok || k >= len(spans) { // not a cell, or the place of one covered by a span
			continue
		}
		se := &document.StructureElement{Role: "TD"}
		se.ColSpan, se.RowSpan = spans[k][0], spans[k][1]
		k++
		if header {
			se.Role, se.Scope = "TH", "Column"
		}
		tr.AddChild(se)
		cell.SetAttribute("tag", se)
	}
}
