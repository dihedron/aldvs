package pdf

import (
	"slices"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/color"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// boxStyle is how a block that holds other blocks looks: a background, lines
// on its sides and room inside.
type boxStyle struct {
	background                        *color.Color
	top, bottom, left, right          bag.ScaledPoint // widths of the lines
	topC, bottomC, leftC, rightC      *color.Color
	padTop, padBottom, padLeft, padRt bag.ScaledPoint
	// shape, when set, draws the box with rounded corners instead of the
	// table's lines and background; the padding then includes the line.
	shape *shape
}

// edge gives st the corners and line of a kind of box, after its padding is
// set. A box with square corners keeps the table's lines; a rounded one is
// drawn as a shape, and its line is added to the padding so the text stays
// clear of it.
func (b *builder) edge(st *boxStyle, e Edge, defWidth bag.ScaledPoint, bg *color.Color) {
	bl := b.th.Block
	r, w, c, style := bl.Radius.SP, defWidth, bl.BorderColor, bl.BorderStyle.Style()
	if e.Radius != nil {
		r = e.Radius.SP
	}
	if e.BorderWidth != nil {
		w = e.BorderWidth.SP
	}
	if e.BorderColor != nil {
		c = *e.BorderColor
	}
	if e.BorderStyle != nil {
		style = e.BorderStyle.Style()
	}
	if r == 0 && style <= frontend.BorderStyleSolid {
		st.background = bg
		if w > 0 {
			st.all(w, rgb(c))
		}
		return
	}
	st.shape = &shape{radius: r.ToPT(), border: w.ToPT(), borderC: rgb(c), bg: bg, style: style}
	st.padTop, st.padBottom, st.padLeft, st.padRt = st.padTop+w, st.padBottom+w, st.padLeft+w, st.padRt+w
}

func (s *boxStyle) all(w bag.ScaledPoint, c *color.Color) {
	s.top, s.bottom, s.left, s.right = w, w, w, w
	s.topC, s.bottomC, s.leftC, s.rightC = c, c, c, c
}

func (s *boxStyle) pad(p bag.ScaledPoint) { s.padTop, s.padBottom, s.padLeft, s.padRt = p, p, p, p }

// box sets the blocks that fill makes inside a one-cell table, which draws
// the background and the lines. fill runs on a builder as wide as the room
// inside the box; the box may break between pages.
func (b *builder) box(st boxStyle, depth int, fill func(sub *builder) error) error {
	avail := b.width - b.indent(depth)
	id := b.takeID() // the anchor goes to the first text inside the box
	first := true
	content := frontend.FormatToVList(func(w bag.ScaledPoint) (*node.VList, error) {
		sub := b.fresh(b.pages)
		sub.obs = render.DiagnosticsOnly(b.obs) // the box counts its blocks once, below; its warnings are told at once
		for k := range b.warned {
			sub.warned[k] = true
		}
		sub.figures, sub.tables, sub.caps, sub.prevCaps, sub.chapter = b.figures, b.tables, b.caps, b.prevCaps, b.chapter
		sub.width, sub.pendingID = w, id
		if err := fill(sub); err != nil {
			return nil, err
		}
		if first { // the cell may ask twice; the side effects count once
			first = false
			b.figures, b.tables, b.caps = sub.figures, sub.tables, sub.caps
			b.done += sub.done
			b.pending = append(b.pending, sub.pending...)
			b.pendingTerms = append(b.pendingTerms, sub.pendingTerms...)
			for _, bl := range sub.blocks {
				b.pending = append(b.pending, bl.Notes...)
				if t, ok := bl.Tag.(blockTag); ok {
					b.pendingTerms = append(b.pendingTerms, t.terms...)
				}
			}
			b.diags = append(b.diags, sub.diags...)
			for k := range sub.warned {
				b.warned[k] = true
			}
		}
		return trimLastLeading(stack(sub.blocks)), nil
	})
	if b.rtl { // the bar, the line and the padding of the left side go to the right
		st.left, st.right, st.leftC, st.rightC, st.padLeft, st.padRt = st.right, st.left, st.rightC, st.leftC, st.padRt, st.padLeft
		if st.shape != nil && st.shape.bar != nil {
			bar := *st.shape.bar
			bar.right = true
			sh := *st.shape
			sh.bar = &bar
			st.shape = &sh
		}
	}
	cell := &frontend.TableCell{
		Contents:        []any{content},
		BackgroundColor: st.background,
		BorderTopWidth:  st.top, BorderBottomWidth: st.bottom, BorderLeftWidth: st.left, BorderRightWidth: st.right,
		BorderTopColor: st.topC, BorderBottomColor: st.bottomC, BorderLeftColor: st.leftC, BorderRightColor: st.rightC,
		PaddingTop: st.padTop, PaddingBottom: st.padBottom, PaddingLeft: st.padLeft, PaddingRight: st.padRt,
		HAlign: frontend.HAlignLeft, VAlign: frontend.VAlignTop,
	}
	if st.shape != nil {
		cell.Decorate = st.shape.ops
	}
	tbl := &frontend.Table{
		FontFamily: b.fam[b.th.Base.Font], FontSize: b.th.Base.Size.SP, Leading: b.th.Base.Leading.SP,
		MaxWidth: avail,
		ColSpec:  []frontend.ColSpec{{ColumnWidth: fixedGlue(avail)}},
		Rows:     frontend.TableRows{&frontend.TableRow{Cells: []*frontend.TableCell{cell}, BreakInside: true}},
	}
	vls, err := b.f.BuildTable(tbl)
	if err != nil {
		return err
	}
	b.add(b.rowsList(rowsOf(vls[0])), 0, b.th.Base.SpaceAfter.SP, b.indent(depth))
	return nil
}

func fixedGlue(w bag.ScaledPoint) *node.Glue {
	g := node.NewGlue()
	g.Width = w
	return g
}

// rowsOf takes the rows out of a table's list.
func rowsOf(vl *node.VList) []*node.HList {
	var rows []*node.HList
	for n := vl.List; n != nil; n = n.Next() {
		if hl, ok := n.(*node.HList); ok {
			rows = append(rows, hl.Copy().(*node.HList))
		}
	}
	return rows
}

// trimLastLeading takes the leading off the bottom of a box's contents: the
// last line of a paragraph is followed by the rest of its leading, which is
// room under the text and not above it, and the text would sit high in the
// box.
func trimLastLeading(vl *node.VList) *node.VList {
	dropLastLeading(vl)
	return vl
}

// dropLastLeading removes the glue after the last line of the last block in
// vl, and sets the heights of every list it was in again.
func dropLastLeading(vl *node.VList) {
	if vl == nil || vl.List == nil {
		return
	}
	switch tail := node.Tail(vl.List).(type) {
	case *node.VList:
		dropLastLeading(tail)
	case *node.Glue:
		if tail.Attributes["origin"] != "last lineskip" {
			return
		}
		vl.List = node.DeleteFromList(vl.List, tail)
	default:
		return
	}
	if vl.List == nil {
		vl.Height, vl.Depth = 0, 0
		return
	}
	packed := node.Vpack(vl.List)
	vl.Height, vl.Depth = packed.Height, packed.Depth
}

// stack puts blocks one above the other with the space between them.
func stack(blocks []flow.Block) *node.VList {
	var head, tail node.Node
	var after bag.ScaledPoint
	for i, bl := range blocks {
		if i > 0 {
			if gap := max(after, bl.SpaceBefore); gap > 0 {
				g := fixedGlue(gap)
				head = node.InsertAfter(head, tail, g)
				tail = g
			}
		}
		if bl.KeepWithNext { // the table splitter keeps it with what follows
			if bl.Content.Attributes == nil {
				bl.Content.Attributes = node.H{}
			}
			bl.Content.Attributes["_keepWithNext"] = true
		}
		head = node.InsertAfter(head, tail, bl.Content)
		tail = bl.Content
		after = bl.SpaceAfter
	}
	if head == nil {
		return node.NewVList()
	}
	return node.Vpack(head)
}

// admonitionColor is the colour of the bar and the label of a kind.
func (b *builder) admonitionColor(kind string) Color {
	a := b.th.Admonition
	switch strings.ToUpper(kind) {
	case "TIP":
		return a.Tip
	case "IMPORTANT":
		return a.Important
	case "WARNING":
		return a.Warning
	case "CAUTION":
		return a.Caution
	}
	return a.Note
}

// partFont is the font a part of the theme names, the base font when it names
// none.
func (b *builder) partFont(font string) string {
	if font == "" {
		return b.th.Base.Font
	}
	return font
}

// usingFont sets the font of a part of the theme (admonition.font,
// quote.font) as the font of the text for a while; it returns the function
// that puts the theme back. A part with no font keeps the base font.
func (b *builder) usingFont(font string) func() {
	if font == "" || font == b.th.Base.Font {
		return func() {}
	}
	th, old := *b.th, b.th
	th.Base.Font = font
	b.th = &th
	return func() { b.th = old }
}

func (b *builder) admonition(blk *ast.BlockNode, depth int) error {
	defer b.usingFont(b.th.Admonition.Font)()
	a := b.th.Admonition
	bar := rgb(b.admonitionColor(blk.Style))
	if a.BarColor != nil {
		bar = rgb(*a.BarColor)
	}
	var st boxStyle
	st.pad(a.Padding.SP)
	b.edge(&st, a.Edge, 0, rgb(a.Background))
	if st.shape == nil {
		st.left, st.leftC = a.BarWidth.SP, bar
	} else {
		st.shape.bar = &barShape{color: bar, t: a.BarWidth.SP.ToPT(), g: a.BarInset.SP.ToPT(), arc: a.BarArc}
		st.padLeft += a.BarWidth.SP + a.BarInset.SP
	}
	kind := strings.ToLower(blk.Style)
	if kind == "" {
		kind = "note"
	}
	label := strings.ToUpper(kind) // a style that is no kind of admonition is shown as it is
	if slices.Contains(admonitionKinds, kind) {
		label = b.label("admonition."+kind, b.th.Base.Font)
	}
	label = transform(label, a.LabelTransform, b.labelTag())
	return b.box(st, depth, func(sub *builder) error {
		content := ast.Inlines{&ast.Text{Value: label}}
		if name := b.th.admonitionIcon(kind); name != "" {
			content = append(ast.Inlines{&ast.Icon{Name: name}, &ast.Text{Value: " "}}, content...)
		}
		head := ast.Inlines{&ast.Strong{Content: content}}
		vl, err := sub.format(sub.inlines(head), frontend.TypesettingSettings{
			frontend.SettingColor: string(b.admonitionColor(blk.Style)),
		}, sub.th.Base.Font, sub.th.Base.Size.SP*9/10, sub.th.Base.Leading.SP, sub.width, frontend.HAlignLeft)
		if err != nil {
			return err
		}
		sub.add(vl, 0, sub.th.List.Space.SP, 0).KeepWithNext = true
		if err := sub.sequence(blk.Blocks, 0); err != nil {
			return err
		}
		return nil
	})
}

// titled returns a title line for a block, "" first when it has none.
func (b *builder) titleBlock(sub *builder, in ast.Inlines, prefix string) error {
	if len(in) == 0 {
		return nil
	}
	if prefix != "" {
		in = append(ast.Inlines{&ast.Text{Value: prefix}}, in...)
	}
	vl, err := sub.format(sub.inlines(in), frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700,
	}, sub.th.Base.Font, sub.th.Base.Size.SP, sub.th.Base.Leading.SP, sub.width, frontend.HAlignLeft)
	if err != nil {
		return err
	}
	sub.add(vl, 0, sub.th.List.Space.SP, 0).KeepWithNext = true
	return nil
}

func (b *builder) sidebar(blk *ast.BlockNode, depth int) error {
	defer b.usingFont(b.th.Sidebar.Font)()
	bl := b.th.Block
	var st boxStyle
	st.pad(b.th.sidebarPadding())
	bg := bl.SidebarBackground
	if b.th.Sidebar.Background != nil {
		bg = *b.th.Sidebar.Background
	}
	b.edge(&st, b.th.Sidebar.Edge, 0, rgb(bg))
	return b.box(st, depth, func(sub *builder) error {
		if err := b.titleBlock(sub, blk.Title, ""); err != nil {
			return err
		}
		return sub.sequence(blk.Blocks, 0)
	})
}

func (b *builder) example(blk *ast.BlockNode, depth int) error {
	defer b.usingFont(b.th.Example.Font)()
	bl := b.th.Block
	var st boxStyle
	st.pad(bl.Padding.SP)
	var bg *color.Color
	if b.th.Example.Background != nil {
		bg = rgb(*b.th.Example.Background)
	}
	b.edge(&st, b.th.Example.Edge, bl.BorderWidth.SP, bg)
	prefix := ""
	if len(blk.Title) > 0 {
		prefix = b.numbered("caption.example", &b.examples)
	}
	return b.box(st, depth, func(sub *builder) error {
		if err := b.titleBlock(sub, blk.Title, prefix); err != nil {
			return err
		}
		return sub.sequence(blk.Blocks, 0)
	})
}

// quote sets a quotation with a bar on its left and the attribution under it.
func (b *builder) quote(blk *ast.BlockNode, depth int) error {
	defer b.usingFont(b.th.Quote.Font)()
	bl := b.th.Block
	st := boxStyle{left: bl.QuoteBarWidth.SP, leftC: rgb(bl.QuoteBar), padLeft: bl.Padding.SP + bl.Padding.SP/2, padTop: 2 * bl.QuoteBarWidth.SP, padBottom: 2 * bl.QuoteBarWidth.SP}
	if q := b.th.Quote; q.Background != nil || (q.BorderWidth != nil && q.BorderWidth.SP > 0) {
		// a quote with a line or a fill is a box, not a bar
		st = boxStyle{}
		st.pad(bl.Padding.SP)
		var bg *color.Color
		if q.Background != nil {
			bg = rgb(*q.Background)
		}
		b.edge(&st, q.Edge, 0, bg)
	}
	blocks := blk.Blocks
	if blk.Name == "verse" {
		blocks = verseLines(blocks)
	}
	return b.box(st, depth, func(sub *builder) error {
		if err := b.titleBlock(sub, blk.Title, ""); err != nil {
			return err
		}
		if err := sub.italicSequence(blocks); err != nil {
			return err
		}
		who, from := blk.Attributes["attribution"], blk.Attributes["citetitle"]
		if who == "" && from == "" {
			return nil
		}
		line := "— " + who
		if who != "" && from != "" {
			line += ", "
		}
		line += from
		vl, err := sub.format([]any{line}, frontend.TypesettingSettings{frontend.SettingColor: "#555555"},
			sub.th.Base.Font, sub.th.Base.Size.SP*9/10, sub.th.Base.Leading.SP, sub.width, frontend.HAlignLeft)
		if err != nil {
			return err
		}
		sub.add(vl, 0, 0, 0)
		return nil
	})
}

// italicSequence sets paragraphs in italics, other blocks as they are.
func (b *builder) italicSequence(bs ast.Blocks) error {
	for _, blk := range bs {
		if p, ok := blk.(*ast.Paragraph); ok {
			cp := *p
			cp.Content = ast.Inlines{&ast.Emphasis{Content: p.Content}}
			blk = &cp
		}
		if err := b.block(blk, 0); err != nil {
			return err
		}
	}
	return nil
}

// verseLines turns the line ends of a verse into line breaks.
func verseLines(bs ast.Blocks) ast.Blocks {
	out := make(ast.Blocks, 0, len(bs))
	for _, blk := range bs {
		p, ok := blk.(*ast.Paragraph)
		if !ok {
			out = append(out, blk)
			continue
		}
		cp := *p
		cp.Content = nil
		for _, n := range p.Content {
			t, ok := n.(*ast.Text)
			if !ok || !strings.Contains(t.Value, "\n") {
				cp.Content = append(cp.Content, n)
				continue
			}
			for i, line := range strings.Split(t.Value, "\n") {
				if i > 0 {
					cp.Content = append(cp.Content, &ast.LineBreak{})
				}
				cp.Content = append(cp.Content, &ast.Text{Value: line})
			}
		}
		out = append(out, &cp)
	}
	return out
}

// blockTitle sets the title of a block above it.
func (b *builder) blockTitle(in ast.Inlines, depth int) error {
	vl, err := b.format(b.inlines(in), frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(b.th.Base.Color),
	}, b.th.Base.Font, b.th.Base.Size.SP, b.th.Base.Leading.SP, b.width-b.indent(depth), frontend.HAlignLeft)
	if err != nil {
		return err
	}
	b.add(vl, 0, b.th.List.Space.SP, b.indent(depth)).KeepWithNext = true
	return nil
}
