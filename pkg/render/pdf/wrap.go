package pdf

import (
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// floated is a picture with float=left or float=right that waits for the
// paragraph that runs round it.
type floated struct {
	pic   *picture
	box   *node.VList // a table: the box as it is, instead of pic
	alt   string
	title ast.Inlines
	depth int
	right bool
	id    string
	key   string // the key of its caption in the lists of figures and tables
	// stand, for a drop cap, is the height of its letter's box minus the
	// distance from the baseline of the first line down to the last line it
	// spans, so that the letter stands on that one
	stand bag.ScaledPoint
}

// flushFloat sets a floated picture that no paragraph follows as a plain
// figure against its edge.
func (b *builder) flushFloat() error {
	f := b.float
	if f == nil {
		return nil
	}
	b.float = nil
	b.pendingID = f.id
	if f.box != nil {
		x := b.indent(f.depth)
		if f.right {
			x += b.width - b.indent(f.depth) - f.box.Width
		}
		if f.key != "" {
			b.pendingTerms = append(b.pendingTerms, f.key)
		}
		b.add(f.box, 0, b.th.Base.SpaceAfter.SP, x)
		return nil
	}
	side := "left"
	if f.right {
		side = "right"
	}
	return b.figureAligned(f.pic, f.alt, f.title, f.depth, side)
}

// wrapBox is the picture, its border and its caption as one box, w wide.
func (b *builder) wrapBox(f *floated) (*node.VList, error) {
	w := f.pic.w
	head := node.Node(b.framed(f.pic))
	if len(f.title) > 0 {
		label := ast.Inlines{&ast.Text{Value: b.numbered("caption.figure", &b.figures)}}
		f.key = b.register("lof", append(label, f.title...), "")
		cap, err := b.captionBox(append(label, f.title...), w, textAlign(b.th.Caption.Align))
		if err != nil {
			return nil, err
		}
		g := fixedGlue(b.th.Caption.Gap.SP)
		if b.th.Caption.Position == "above" {
			top := node.InsertAfter(cap, cap, g)
			node.InsertAfter(top, g, head)
			head = top
		} else {
			head = node.InsertAfter(head, head, g)
			head = node.InsertAfter(head, g, cap)
		}
	}
	vl := node.Vpack(head)
	vl.Height, vl.Depth = vl.Height+vl.Depth, 0
	return vl, nil
}

// withFloat sets the paragraph items so that its first lines leave room for
// the waiting picture, hangs the picture on the first line and returns the
// paragraph. The rows to indent are as many as the picture is tall; a
// paragraph shorter than that gets the room under it.
func (b *builder) withFloat(items []any, settings frontend.TypesettingSettings, width bag.ScaledPoint) (*node.VList, bag.ScaledPoint, int, error) {
	f := b.float
	b.float = nil
	box := f.box
	if box == nil {
		var err error
		if box, err = b.wrapBox(f); err != nil {
			return nil, 0, 0, err
		}
	}
	if f.key != "" { // the paragraph that carries the picture says where its caption fell
		b.pendingTerms = append(b.pendingTerms, f.key)
	}
	th := b.th
	gap := th.Image.WrapGap.SP
	lead := th.Base.Leading.SP
	rows := int((box.Height + lead - 1) / lead)
	// the first full line stands at least half the gap below the picture; asking for the whole
	// gap leaves up to a line of white that looks like a line left out
	if bag.ScaledPoint(rows)*lead-box.Height < gap/2 {
		rows++
	}
	room := box.Width + gap
	opt := frontend.IndentLeft(room, rows)
	if f.right {
		opt = frontend.IndentRight(room, rows)
	}
	vl, err := b.format(items, settings, th.Base.Font, th.Base.Size.SP, th.Base.Leading.SP, width, b.alignment(), opt)
	if err != nil {
		return nil, 0, 0, err
	}
	var first *node.HList
	lines := 0
	for n := vl.List; n != nil; n = n.Next() {
		if hl, ok := n.(*node.HList); ok {
			if first == nil {
				first = hl
			}
			lines++
		}
	}
	if first != nil {
		box.Shift = first.Height // the box hangs from its origin: put it at the top of the first line
		if f.stand != 0 {
			box.Shift = f.stand - first.Height
		}
		if f.right {
			box.ShiftX = width - box.Width
		}
		holder := node.Hpack(box)
		holder.Width, holder.Height, holder.Depth = 0, 0, 0
		first.List = node.InsertBefore(first.List, first.List, holder)
	}
	missing := box.Height + gap - (vl.Height + vl.Depth)
	return vl, max(missing, 0), rows, nil
}

// keepRows stops a page break inside the lines that run round a picture.
func keepRows(bl *flow.Block, rows int) {
	bl.Orphans = rows
	bl.Widows = 0
}
