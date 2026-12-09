package pdf

import "github.com/dihedron/aldvs/pkg/asciidoc/ast"

// walkBlocks calls fn for every block, in document order, in the blocks of
// sections, compound blocks, list items and table cells.
func walkBlocks(bs ast.Blocks, fn func(ast.Block)) {
	for _, blk := range bs {
		fn(blk)
		switch blk := blk.(type) {
		case *ast.Section:
			walkBlocks(blk.Blocks, fn)
		case *ast.BlockNode:
			walkBlocks(blk.Blocks, fn)
		case *ast.List:
			for _, it := range blk.Items {
				walkBlocks(it.Blocks, fn)
			}
		case *ast.Table:
			for _, rows := range [][]*ast.Row{blk.Header, blk.Body, blk.Footer} {
				for _, row := range rows {
					for _, c := range row.Cells {
						walkBlocks(c.Blocks, fn)
					}
				}
			}
		}
	}
}

// countBlocks is the size of the work for a progress bar: the blocks of the
// document, nested ones included.
func countBlocks(bs ast.Blocks) int {
	n := 0
	walkBlocks(bs, func(ast.Block) { n++ })
	return n
}

// step tells the observer that one more block is built.
func (b *builder) step() {
	b.done++
	b.obs.Step(b.done)
}
