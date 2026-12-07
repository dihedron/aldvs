package pdf

import (
	"github.com/dihedron/galley/pkg/typeset/document"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// tag marks the content of vl as an element of the structure tree with the
// given role; the library writes the marked content and the tree.
func tag(vl *node.VList, role, alt string) {
	if vl.Attributes == nil {
		vl.Attributes = node.H{}
	}
	vl.Attributes["tag"] = &document.StructureElement{Role: role, Alt: alt}
}

// retag changes the role of a block already added; it does nothing unless
// the file is tagged.
func (b *builder) retag(vl *node.VList, role, alt string) {
	if b.ua {
		tag(vl, role, alt)
	}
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
			if se.Parent == nil && !seen[se] {
				seen[se] = true
				root.AddChild(se)
			}
		}
	}
}
