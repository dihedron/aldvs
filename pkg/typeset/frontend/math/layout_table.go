package math

import (
	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend/pdfdraw"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// layoutPhantom lays out the items and keeps only their room.
func layoutPhantom(p *Phantom, style MathStyle, ctx *engineCtx) *node.HList {
	hl := mlistToHlist(p.Items, style, ctx)
	k := node.NewKern()
	k.Kern = hl.Width
	out := node.NewHList()
	out.List = k
	out.Width, out.Height, out.Depth = hl.Width, hl.Height, hl.Depth
	return out
}

// encloseGap is the room between the items and the lines round them, in em.
const encloseGap = 0.3

// layoutEnclose draws the lines of e round its items. The lines are rules of
// the thickness of a fraction bar, set off from the items by encloseGap.
func layoutEnclose(e *Enclose, style MathStyle, ctx *engineCtx) *node.HList {
	body := mlistToHlist(e.Items, style, ctx)
	fnt := ctx.at(style)
	size := fnt.Size
	upem := upemOf(fnt)
	t := fuToSP(ctx.cons.FractionRuleThickness, size, upem)
	if t < 1 {
		t = 1
	}
	pad := bag.ScaledPoint(encloseGap * float64(size))
	box := e.Notation&NotationBox != 0
	top := box || e.Notation&NotationTop != 0
	bottom := box || e.Notation&NotationBottom != 0
	left := box || e.Notation&NotationLeft != 0
	right := box || e.Notation&NotationRight != 0
	strike := e.Notation&NotationHorizontalStrike != 0
	up2, down2 := e.Notation&NotationUpDiagonalStrike != 0, e.Notation&NotationDownDiagonalStrike != 0
	if !top && !bottom && !left && !right && !strike && !up2 && !down2 {
		return body
	}
	var up, down bag.ScaledPoint // what the lines add above and below the body
	if top {
		up = pad + t
	}
	if bottom {
		down = pad + t
	}
	W := body.Width
	var head, tail node.Node
	if left {
		head, tail = appendNode(head, tail, vrule(t, body.Height+up, body.Depth+down))
		head, tail = appendNode(head, tail, kern(pad))
		W += pad + t
	}
	head, tail = appendNode(head, tail, body)
	if strike {
		head, tail = appendNode(head, tail, kern(-body.Width))
		r := node.NewRule()
		r.Width, r.Height = body.Width, t
		w := node.NewHList()
		w.List, w.Width, w.Height = r, body.Width, t
		shiftBoxVertically(w, fuToSP(ctx.cons.AxisHeight, size, upem))
		head, tail = appendNode(head, tail, w)
	}
	for _, d := range []struct {
		on   bool
		down bool
	}{{up2, false}, {down2, true}} {
		if d.on {
			head, tail = appendNode(head, tail, kern(-body.Width))
			head, tail = appendNode(head, tail, diagonal(body, t, d.down))
		}
	}
	if right {
		head, tail = appendNode(head, tail, kern(pad))
		head, _ = appendNode(head, tail, vrule(t, body.Height+up, body.Depth+down))
		W += pad + t
	}
	mid := node.NewHList()
	mid.List, mid.Width, mid.Height, mid.Depth = head, W, body.Height, body.Depth
	if !top && !bottom {
		return mid
	}
	var vh, vt node.Node
	if top {
		vh, vt = appendNode(vh, vt, hrule(W, t))
		vh, vt = appendNode(vh, vt, kern(pad))
	}
	vh, vt = appendNode(vh, vt, mid)
	if bottom {
		vh, vt = appendNode(vh, vt, kern(pad))
		vh, vt = appendNode(vh, vt, hrule(W, t))
	}
	_ = vt
	vl := node.NewVList()
	vl.List, vl.Width, vl.Height, vl.Depth = vh, W, body.Height+up, body.Depth+down
	out := node.NewHList()
	out.List, out.Width, out.Height, out.Depth = vl, W, vl.Height, vl.Depth
	return out
}

func kern(k bag.ScaledPoint) *node.Kern {
	n := node.NewKern()
	n.Kern = k
	return n
}

func vrule(w, h, d bag.ScaledPoint) *node.Rule {
	r := node.NewRule()
	r.Width, r.Height, r.Depth = w, h, d
	return r
}

func hrule(w, t bag.ScaledPoint) *node.Rule {
	r := node.NewRule()
	r.Width, r.Height = w, t
	return r
}

// layoutTable sets the cells of t in columns and rows, centred on the math
// axis. A column is as wide as its widest cell and a row as tall and deep as
// its biggest cell, but no less than a strut, so that rows of small cells
// (digits) keep the pitch of a line of text.
func layoutTable(t *Table, style MathStyle, ctx *engineCtx) *node.HList {
	fnt := ctx.at(style)
	size := fnt.Size
	upem := upemOf(fnt)
	cellStyle := TextStyle
	if t.Display {
		cellStyle = DisplayStyle
	}
	if style.IsCramped() {
		cellStyle = crampify(cellStyle)
	}
	gap := t.Gap
	if gap == 0 {
		gap = 1
	}
	cols := 0
	for _, r := range t.Rows {
		cols = max(cols, len(r))
	}
	cells := make([][]*node.HList, len(t.Rows))
	widths := make([]bag.ScaledPoint, cols)
	for i, r := range t.Rows {
		cells[i] = make([]*node.HList, len(r))
		for j, c := range r {
			cells[i][j] = mlistToHlist(c, cellStyle, ctx)
			widths[j] = max(widths[j], cells[i][j].Width)
		}
	}
	alignOf := func(j int) Align {
		if len(t.Align) == 0 {
			return AlignCenter
		}
		return t.Align[min(j, len(t.Align)-1)]
	}
	strutH, strutD := bag.ScaledPoint(0.7*float64(size)), bag.ScaledPoint(0.3*float64(size))
	rowGap := bag.ScaledPoint(0.25 * float64(size))
	colGap := bag.ScaledPoint(gap * float64(size))

	var head, tail node.Node
	var total, maxW bag.ScaledPoint
	for i, row := range cells {
		var rh, rt node.Node
		h, d := strutH, strutD
		for j, c := range row {
			h, d = max(h, c.Height), max(d, c.Depth)
			if j > 0 {
				rh, rt = appendNode(rh, rt, kern(colGap))
			}
			rh, rt = appendNode(rh, rt, alignInHList(c, widths[j], alignOf(j)))
		}
		var w bag.ScaledPoint
		for j := range widths {
			w += widths[j]
			if j > 0 {
				w += colGap
			}
		}
		// A short row stops early: its box is as wide as the whole table.
		hl := node.NewHList()
		hl.List, hl.Width, hl.Height, hl.Depth = rh, w, h, d
		if i > 0 {
			head, tail = appendNode(head, tail, kern(rowGap))
			total += rowGap
		}
		head, tail = appendNode(head, tail, hl)
		total += h + d
		maxW = max(maxW, w)
	}
	axis := fuToSP(ctx.cons.AxisHeight, size, upem)
	vl := node.NewVList()
	vl.List, vl.Width = head, maxW
	vl.Height = total/2 + axis
	vl.Depth = total - vl.Height
	out := node.NewHList()
	out.List, out.Width, out.Height, out.Depth = vl, maxW, vl.Height, vl.Depth
	return out
}

// alignInHList pads content to width W on the side its alignment asks.
func alignInHList(content *node.HList, W bag.ScaledPoint, a Align) *node.HList {
	switch a {
	case AlignLeft, AlignRight:
		pad := W - content.Width
		if pad <= 0 {
			return content
		}
		out := node.NewHList()
		var head, tail node.Node
		if a == AlignRight {
			head, tail = appendNode(head, tail, kern(pad))
		}
		head, tail = appendNode(head, tail, content)
		if a == AlignLeft {
			head, _ = appendNode(head, tail, kern(pad))
		}
		out.List, out.Width, out.Height, out.Depth = head, W, content.Height, content.Depth
		return out
	}
	return centerInHList(content, W)
}

// diagonal is a line across the box of body, drawn as the path of a rule
// that is not itself painted. The box keeps the width of body, so the
// caller backs up before it as for a horizontal strike.
func diagonal(body *node.HList, t bag.ScaledPoint, down bool) *node.HList {
	r := node.NewRule()
	r.Hide = true
	r.Width, r.Height, r.Depth = body.Width, body.Height, body.Depth
	y0, y1 := -body.Depth, body.Height
	if down {
		y0, y1 = y1, y0
	}
	r.Pre = pdfdraw.New().Save().LineWidth(t).Moveto(0, y0).Lineto(body.Width, y1).Stroke().Restore().String()
	w := node.NewHList()
	w.List, w.Width, w.Height, w.Depth = r, body.Width, body.Height, body.Depth
	return w
}
