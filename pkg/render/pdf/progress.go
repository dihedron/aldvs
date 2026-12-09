package pdf

import (
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render/common"
)

// walkBlocks calls fn for every block, in document order, in the blocks of
// sections, compound blocks, list items and table cells.
func walkBlocks(bs ast.Blocks, fn func(ast.Block)) { common.Walk(bs, fn) }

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
