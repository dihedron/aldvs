// Package block is mermaid's block diagram: blocks laid out on a grid of
// columns, composites holding blocks, spaces, block arrows and links
// (blockDiagram, blockRenderer, layout.ts). The blocks are drawn with the
// unified renderer's shapes; the grid is placed here.
package block

import (
	"errors"
	"math"
	"sort"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
)

func init() { diagram.Register("block", Render) }

// Render draws a block diagram.
func Render(code string, ctx *diagram.Context) (*scene.Scene, error) {
	d, err := Parse(code)
	if err != nil {
		return nil, err
	}
	padding := ctx.Config.Num("block.padding", 8)
	data := &render.Data{DiagramType: "block"}
	var blocks []*Block // drawn, in mermaid's insertion order
	var walk func(bs []*Block)
	walk = func(bs []*Block) {
		for _, b := range bs {
			if b.Type != "space" {
				blocks = append(blocks, b)
				data.Nodes = append(data.Nodes, d.node(b, padding))
			}
			walk(b.Children)
		}
	}
	walk(d.Root.Children)
	drawn := map[string]bool{}
	for _, b := range blocks {
		drawn[b.ID] = true
	}
	for _, e := range d.Edges {
		if drawn[e.Start] && drawn[e.End] {
			data.Edges = append(data.Edges, edge(e))
		}
	}
	place := func(nodes []*render.Placed) error {
		byID := make(map[string]*render.Placed, len(nodes))
		for _, n := range nodes {
			byID[n.ID] = n
		}
		var measure func(bs []*Block)
		measure = func(bs []*Block) {
			for _, b := range bs {
				b.size = &size{}
				if n := byID[b.ID]; n != nil && b.Type != "space" {
					b.size.w, b.size.h = n.W, n.H
				}
				measure(b.Children)
			}
		}
		measure(d.Root.Children)
		setSizes(d.Root, 0, 0, padding)
		if err := layoutBlocks(d.Root, padding); err != nil {
			return err
		}
		for _, b := range blocks {
			n := byID[b.ID]
			n.Width, n.Height, n.WrappingWidth = b.size.w, b.size.h, b.size.w
			if b.size.w == 0 {
				n.WrappingWidth = math.Inf(1)
			}
			n.X, n.Y = b.size.x, b.size.y
		}
		return nil
	}
	return render.Render(data, ctx, render.Options{Place: place, Padding: 5})
}

// shapes are getNodeFromBlock's shapes by block type (square, round and
// the others it does not name are rectangles: insertNode draws a "rect"
// with a radius as roundedRect).
var shapes = map[string]string{
	"composite": "composite", "diamond": "question", "hexagon": "hexagon",
	"block_arrow": "block_arrow", "odd": "rect_left_inv_arrow", "lean_right": "lean_right",
	"lean_left": "lean_left", "trapezoid": "trapezoid", "inv_trapezoid": "inv_trapezoid",
	"rect_left_inv_arrow": "rect_left_inv_arrow", "circle": "circle", "stadium": "stadium",
	"subroutine": "subroutine", "cylinder": "cylinder", "doublecircle": "doublecircle",
}

// node is getNodeFromBlock: the block as the renderer draws it, before the
// layout sizes it (its label does not wrap).
func (d *Diagram) node(b *Block, padding float64) *render.Node {
	n := &render.Node{
		ID: b.ID, Label: b.Label, Shape: "rect", Padding: padding,
		CSSStyles: b.Styles, Directions: b.Directions, WidthInColumns: b.span(),
		WrappingWidth: math.Inf(1), ColorIndex: b.ColorIndex,
	}
	if s, ok := shapes[b.Type]; ok {
		n.Shape = s
	}
	switch b.Type {
	case "round":
		n.Rx, n.Ry = 5, 5
	case "composite":
		n.Padding = 0
	}
	for _, c := range b.Classes {
		n.CSSCompiledStyles = append(n.CSSCompiledStyles, d.Classes[c]...)
	}
	return n
}

func edge(e *Block) *render.Edge {
	stroke := "normal"
	switch {
	case e.Thickness == "thick":
		stroke = "thick"
	case e.Pattern == "dotted":
		stroke = "dotted"
	}
	return &render.Edge{
		ID: e.ID, Start: e.Start, End: e.End, Label: e.Label, Stroke: stroke,
		ArrowTypeStart: e.ArrowStart, ArrowTypeEnd: e.ArrowEnd,
	}
}

// setSizes is setBlockSizes: every block of a composite as wide as its
// widest (per column) and as tall as its tallest, the composite around
// its grid, at least as large as its siblings.
func setSizes(b *Block, sibW, sibH, padding float64) {
	if b.size == nil || b.size.w == 0 {
		b.size = &size{w: sibW, h: sibH}
	}
	if len(b.Children) == 0 {
		return
	}
	for _, c := range b.Children {
		setSizes(c, 0, 0, padding)
	}
	maxW, maxH := 0.0, 0.0
	for _, c := range b.Children {
		if c.Type == "space" || c.size == nil {
			continue
		}
		maxW = math.Max(maxW, c.size.w/float64(c.span()))
		maxH = math.Max(maxH, c.size.h)
	}
	for _, c := range b.Children {
		if c.size != nil {
			span := float64(c.span())
			*c.size = size{w: maxW*span + padding*(span-1), h: maxH}
		}
	}
	for _, c := range b.Children {
		setSizes(c, maxW, maxH, padding)
	}
	columns := b.columns()
	items := 0
	for _, c := range b.Children {
		items += c.span()
	}
	xSize := len(b.Children)
	if columns > 0 && columns < items {
		xSize = columns
	}
	ySize := math.Ceil(float64(items) / float64(xSize))
	w := float64(xSize)*(maxW+padding) + padding
	h := ySize*(maxH+padding) + padding
	if w < sibW {
		w, h = sibW, sibH
		cw := (sibW - float64(xSize)*padding - padding) / float64(xSize)
		ch := (sibH - ySize*padding - padding) / ySize
		for _, c := range b.Children {
			if c.size != nil {
				*c.size = size{w: cw, h: ch}
			}
		}
	}
	if w < b.size.w {
		w = b.size.w
		num := len(b.Children)
		if columns > 0 {
			num = min(num, columns)
		}
		cw := (w - float64(num)*padding - padding) / float64(num)
		for _, c := range b.Children {
			if c.size != nil {
				c.size.w = cw
			}
		}
	}
	b.size = &size{w: w, h: h}
}

// position is calculateBlockPosition: the column and row of the grid
// position.
func position(columns, pos int) (int, int, error) {
	switch {
	case columns == 0:
		return 0, 0, errors.New("Columns must be an integer !== 0.")
	case columns < 0:
		return pos, 0, nil
	case columns == 1:
		return 0, pos, nil
	}
	return pos % columns, pos / columns, nil
}

// layoutBlocks places a composite's blocks left to right in rows, each
// row as tall as its tallest block, and the composites' blocks in them.
func layoutBlocks(b *Block, padding float64) error {
	if len(b.Children) == 0 {
		return nil
	}
	columns := b.columns()
	fill := func(span, pos int) int {
		if columns > 0 {
			return min(span, columns-pos%columns)
		}
		return span
	}
	heights := map[int]float64{}
	pos := 0
	for _, c := range b.Children {
		if c.size == nil {
			continue
		}
		_, py, err := position(columns, pos)
		if err != nil {
			return err
		}
		heights[py] = math.Max(heights[py], c.size.h)
		pos += fill(c.span(), pos)
	}
	rows := make([]int, 0, len(heights))
	for r := range heights {
		rows = append(rows, r)
	}
	sort.Ints(rows)
	offsets := map[int]float64{}
	off := 0.0
	for _, r := range rows {
		offsets[r] = off
		off += heights[r] + padding
	}
	startX := func() float64 {
		if b.size.x == 0 {
			return -padding
		}
		return b.size.x - b.size.w/2
	}
	x := startX()
	pos, row := 0, 0
	for _, c := range b.Children {
		if c.size == nil {
			continue
		}
		_, py, err := position(columns, pos)
		if err != nil {
			return err
		}
		if py != row {
			row, x = py, startX()
		}
		half := c.size.w / 2
		c.size.x = x + padding + half
		x = c.size.x + half
		c.size.y = b.size.y - b.size.h/2 + offsets[py] + heights[py]/2 + padding
		if err := layoutBlocks(c, padding); err != nil {
			return err
		}
		pos += fill(c.span(), pos)
	}
	return nil
}
