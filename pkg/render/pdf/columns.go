package pdf

import (
	"fmt"
	"slices"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// columnsFit says how many blocks of items, from i, go in a column that is h
// tall, and whether the column breaks there.
func columnEnd(items []flow.Block, i int, h bag.ScaledPoint) int {
	var used bag.ScaledPoint
	var after bag.ScaledPoint
	j := i
	for ; j < len(items); j++ {
		cost := items[j].Content.Height + items[j].Content.Depth
		if j > i {
			cost += max(after, items[j].SpaceBefore)
		}
		if j > i && used+cost > h {
			break
		}
		used += cost
		after = items[j].SpaceAfter
	}
	// a block that keeps with the next one is not left at the foot of a column
	for j < len(items) && j-1 > i && items[j-1].KeepWithNext {
		j--
	}
	return j
}

// packColumns shares items out over pages of n columns. The columns of the
// first page are firstH tall, those of the next pages fullH. A block taller
// than a column gets one to itself.
func packColumns(items []flow.Block, n int, firstH, fullH bag.ScaledPoint) [][][]flow.Block {
	var pages [][][]flow.Block
	for i := 0; i < len(items); {
		h := fullH
		if len(pages) == 0 {
			h = firstH
		}
		var page [][]flow.Block
		for c := 0; c < n && i < len(items); c++ {
			j := columnEnd(items, i, h)
			if j == i {
				j = i + 1
			}
			page = append(page, items[i:j])
			i = j
		}
		pages = append(pages, page)
	}
	return pages
}

// balance sets the columns of the last page to the least height that holds
// its blocks in n columns, so that they are of about the same length.
func balance(pages [][][]flow.Block, n int, firstH, fullH bag.ScaledPoint) {
	if len(pages) == 0 {
		return
	}
	last := len(pages) - 1
	var items []flow.Block
	for _, c := range pages[last] {
		items = append(items, c...)
	}
	hi := fullH
	if last == 0 {
		hi = firstH
	}
	lo := bag.ScaledPoint(0)
	for _, it := range items {
		lo = max(lo, it.Content.Height+it.Content.Depth)
	}
	best := pages[last]
	for k := 0; k < 12 && lo < hi; k++ { // bisection: 12 layouts at most
		mid := (lo + hi) / 2
		if p := packColumns(items, n, mid, mid); len(p) == 1 {
			best, hi = p[0], mid
		} else {
			lo = mid + 1
		}
	}
	pages[last] = best
}

// columnsBlock puts the columns of a page side by side, gap apart, into one
// block, the columns as tall as the tallest.
func columnsBlock(cols [][]flow.Block, gap bag.ScaledPoint, rule struct {
	Width Length `yaml:"width"`
	Color Color  `yaml:"color"`
}, rtl bool) *node.VList {
	boxes := make([]*node.VList, len(cols))
	var tall bag.ScaledPoint
	for i, c := range cols {
		boxes[i] = stack(c)
		tall = max(tall, boxes[i].Height+boxes[i].Depth)
	}
	if rtl { // the first column is on the right
		slices.Reverse(boxes)
	}
	var head, tail node.Node
	for i, bx := range boxes {
		if pad := tall - bx.Height - bx.Depth; pad > 0 { // top alignment: fill up the shorter columns
			g := fixedGlue(pad)
			node.InsertAfter(bx.List, node.Tail(bx.List), g)
			bx = node.Vpack(bx.List)
		}
		if i > 0 {
			g := fixedGlue(gap / 2)
			head = node.InsertAfter(head, tail, g)
			tail = g
			if t := rule.Width.SP; t > 0 { // a line in the middle of the gap, as tall as the columns
				c := rgb(rule.Color)
				r := node.NewRule()
				r.Hide = true
				r.Pre = fmt.Sprintf("q %.4f %.4f %.4f rg %.3f %.3f %.3f %.3f re f Q", c.R, c.G, c.B,
					-t.ToPT()/2, -boxes[0].Depth.ToPT(), t.ToPT(), tall.ToPT())
				r.Width = 0
				head = node.InsertAfter(head, tail, r)
				tail = r
			}
			g = fixedGlue(gap - gap/2)
			head = node.InsertAfter(head, tail, g)
			tail = g
		}
		head = node.InsertAfter(head, tail, bx)
		tail = bx
	}
	return node.Vpack(node.Hpack(head))
}

// indexColumns lays the entries of the index out in the columns of the
// theme, below the heading, which is a block of its own on a page of its own.
func (b *builder) indexColumns(heading *flow.Block, items []flow.Block, colW bag.ScaledPoint) {
	n, gap := b.th.Index.Columns, b.th.Index.ColumnGap.SP
	first := b.areaH
	if heading == nil { // the macro index::[]: the columns begin a page
		b.pageBreak = true
	} else {
		heading.BreakBefore = true
		first -= heading.Content.Height + heading.Content.Depth + heading.SpaceAfter
	}
	if first < b.th.Base.Leading.SP*3 {
		first = b.areaH
	}
	pages := packColumns(items, n, first, b.areaH)
	balance(pages, n, first, b.areaH)
	for i, p := range pages {
		bl := b.add(columnsBlock(p, gap, b.th.Index.ColumnRule, b.rtl), 0, 0, 0)
		bl.BreakBefore = i > 0
	}
}
