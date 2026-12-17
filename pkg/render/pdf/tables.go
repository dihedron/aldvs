package pdf

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/color"
	"github.com/dihedron/aldvs/pkg/typeset/document"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// maxTableCells bounds the cells of one table (rule P-10).
const maxTableCells = 200_000

// rgb makes a colour from "#rrggbb"; the theme has checked it.
func rgb(c Color) *color.Color {
	v, err := strconv.ParseUint(strings.TrimPrefix(string(c), "#"), 16, 32)
	if err != nil {
		return nil
	}
	return &color.Color{Space: color.ColorRGB, R: float64(v>>16&255) / 255, G: float64(v>>8&255) / 255, B: float64(v&255) / 255}
}

// tableEdges says which lines of a table are drawn: the frame (outer edges)
// and the grid (lines between cells) of the attributes of the table.
type tableEdges struct {
	top, bottom, left, right bool // the frame
	rows, cols               bool // the grid
}

func edgesOf(frame, grid string, attrs map[string]string) tableEdges {
	e := tableEdges{top: true, bottom: true, left: true, right: true, rows: true, cols: true}
	if v := attrs["frame"]; v != "" {
		frame = v
	}
	if v := attrs["grid"]; v != "" {
		grid = v
	}
	switch frame {
	case "ends", "topbot":
		e.left, e.right = false, false
	case "sides":
		e.top, e.bottom = false, false
	case "none":
		e.top, e.bottom, e.left, e.right = false, false, false, false
	}
	switch grid {
	case "rows":
		e.cols = false
	case "cols":
		e.rows = false
	case "none":
		e.rows, e.cols = false, false
	}
	return e
}

// table sets a table. Each row is a block of its own, so that the page
// builder can break between rows and repeat the header.
func (b *builder) table(t *ast.Table, depth int) error {
	th := b.th.Table
	avail := b.width - b.indent(depth)
	if err := b.ctx.Err(); err != nil {
		return err
	}
	width := avail
	if s := strings.TrimSuffix(strings.TrimSpace(t.Attributes["width"]), "%"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 && v <= 100 {
			width = bag.ScaledPoint(float64(avail) * v / 100)
		}
	}
	all := slicesConcat(t.Header, t.Body, t.Footer)
	ncol := len(t.Columns)
	cells := 0
	for _, r := range all {
		w := 0
		for _, c := range r.Cells {
			w += max(c.ColSpan, 1)
		}
		ncol = max(ncol, w)
		cells += len(r.Cells)
	}
	if cells == 0 || ncol == 0 {
		return nil
	}
	if cells > maxTableCells {
		b.report(render.SeverityWarning, "pdf.limit", t.Span, "a table of %d cells is left out: the limit is %d", cells, maxTableCells)
		return nil
	}

	tbl := &frontend.Table{
		FontFamily: b.fam[b.partFont(b.th.Table.Font)], FontSize: b.tableSize(), Leading: b.tableLeading(),
		MaxWidth: width, HeaderRows: len(t.Header), FooterRows: len(t.Footer),
	}
	if sum := columnShares(t.Columns, ncol); sum > 0 && !hasOption(t.Options, "autowidth") {
		for i := 0; i < ncol; i++ {
			g := node.NewGlue()
			g.Width = bag.ScaledPoint(float64(width) * float64(share(t.Columns, i)) / float64(sum))
			tbl.ColSpec = append(tbl.ColSpec, frontend.ColSpec{ColumnWidth: g})
		}
	}
	edges := edgesOf(th.Frame, th.Grid, t.Attributes)
	stripes := th.Stripes
	if v := t.Attributes["stripes"]; v != "" {
		stripes = v
	}
	busy := make([]int, ncol) // rows still covered by a cell with a rowspan
	var spans [][][2]int      // per row, the columns and rows each cell covers
	for ri, r := range all {
		row := &frontend.TableRow{}
		spans = append(spans, nil)
		col := 0
		for _, c := range r.Cells {
			for col < ncol && busy[col] > 0 {
				col++
			}
			if col >= ncol {
				break
			}
			cs, rs := max(c.ColSpan, 1), max(c.RowSpan, 1)
			cs = min(cs, ncol-col)
			var def ast.Column
			if col < len(t.Columns) {
				def = t.Columns[col]
			}
			isHeader := ri < len(t.Header)
			cell, err := b.cell(c, def, isHeader)
			if err != nil {
				return err
			}
			cell.ExtraColspan, cell.ExtraRowspan = cs-1, rs-1
			b.edges(cell, edges, ri, col, min(ri+rs-1, len(all)-1), col+cs-1, len(all), ncol)
			switch {
			case isHeader:
				cell.BackgroundColor = rgb(th.HeaderBackground)
			case stripes != "none" && stripe(stripes, ri-len(t.Header)):
				cell.BackgroundColor = rgb(th.StripeBackground)
			}
			row.Cells = append(row.Cells, cell)
			spans[ri] = append(spans[ri], [2]int{cs, rs})
			for k := col; k < col+cs; k++ {
				busy[k] = rs
			}
			col += cs
		}
		for k := range busy {
			busy[k] = max(busy[k]-1, 0)
		}
		tbl.Rows = append(tbl.Rows, row)
	}

	if b.rtl {
		mirrorTable(tbl)
		for _, s := range spans {
			slices.Reverse(s)
		}
	}
	vls, err := b.f.BuildTable(tbl)
	if err != nil {
		return err
	}
	var rows []*node.HList
	var tableW bag.ScaledPoint
	for n := vls[0].List; n != nil; n = n.Next() {
		if hl, ok := n.(*node.HList); ok {
			rows = append(rows, hl)
			tableW = max(tableW, hl.Width)
		}
	}
	align := t.Attributes["align"]
	if align == "" {
		align = th.Align
	}
	if side := t.Attributes["float"]; side == "left" || side == "right" {
		if ok, err := b.floatTable(t, rows, spans, tableW, side, depth); ok || err != nil {
			return err
		}
		align = side // it does not float: it sits against its side
	}
	x := b.indent(depth)
	switch align {
	case "center":
		x += (avail - tableW) / 2
	case "right":
		x += avail - tableW
	}
	var title ast.Inlines
	if len(t.Title) > 0 {
		title = append(ast.Inlines{&ast.Text{Value: b.numbered("caption.table", &b.tables)}}, t.Title...)
		b.listed("lot", title)
		if th.Caption.Position == "above" {
			if err := b.caption(title, depth, true, x, tableW); err != nil {
				return err
			}
		}
	}
	var repeat *flow.Repeat
	if len(t.Header) > 0 {
		if build, ok := vls[0].Attributes["_buildHeaders"].(func() ([]*node.HList, error)); ok {
			hs, err := build()
			if err != nil {
				return err
			}
			repeat = &flow.Repeat{Header: b.rowsList(hs)}
		}
	}
	below := len(title) > 0 && th.Caption.Position == "below"
	if !below {
		b.pendingID = "" // a table without a title has no text to hold its anchor
	}
	table := b.container("Table")
	for i, hl := range rows {
		keep, _ := hl.Attributes["_keepWithNext"].(bool)
		row := hl.Copy().(*node.HList)
		b.tagRow(row, table, i < len(t.Header), spans[i])
		vl := b.rowsList([]*node.HList{row})
		after := bag.ScaledPoint(0)
		if i == len(rows)-1 {
			after = b.th.Base.SpaceAfter.SP
			if below {
				after = b.th.Caption.Gap.SP
			}
		}
		bl := b.add(vl, 0, after, x)
		bl.KeepTogether = true
		bl.KeepWithNext = keep || i < len(t.Header)-1 || (i == len(t.Header)-1 && len(t.Header) > 0) || (below && i == len(rows)-1)
		if i >= len(t.Header) {
			bl.Repeat = repeat
		}
	}
	if below {
		return b.caption(title, depth, false, x, tableW)
	}
	return nil
}

// rowsList stacks rows in a list that paints their borders last.
func (b *builder) rowsList(hs []*node.HList) *node.VList {
	var head, tail node.Node
	for _, h := range hs {
		head = node.InsertAfter(head, tail, h)
		tail = h
	}
	vl := node.Vpack(head)
	vl.Attributes = node.H{"origin": "table", document.PaintLastScope: true}
	return vl
}

func hasOption(opts []string, name string) bool {
	for _, o := range opts {
		if o == name {
			return true
		}
	}
	return false
}

func share(cols []ast.Column, i int) int {
	if i < len(cols) && cols[i].Width > 0 {
		return cols[i].Width
	}
	return 1
}

// columnShares is the sum of the relative widths of ncol columns, or 0 when
// the table asks for none (the columns then take the width their text needs).
func columnShares(cols []ast.Column, ncol int) int {
	any := false
	for _, c := range cols {
		any = any || c.Width > 0
	}
	if !any {
		return 0
	}
	sum := 0
	for i := 0; i < ncol; i++ {
		sum += share(cols, i)
	}
	return sum
}

// stripe says whether the n-th (from 0) body row is shaded.
func stripe(kind string, n int) bool {
	switch kind {
	case "all":
		return true
	case "odd":
		return n%2 == 0
	case "even":
		return n%2 == 1
	}
	return false
}

// edges sets the borders of a cell from the frame and the grid.
func (b *builder) edges(c *frontend.TableCell, e tableEdges, r0, c0, r1, c1, rows, cols int) {
	th := b.th.Table
	line := func(on bool) (bag.ScaledPoint, *color.Color) {
		if !on {
			return 0, nil
		}
		return th.BorderWidth.SP, rgb(th.BorderColor)
	}
	pick := func(edge, frame, grid bool) bool {
		if edge {
			return frame
		}
		return grid
	}
	c.BorderStyle = th.BorderStyle.Style()
	c.BorderTopWidth, c.BorderTopColor = line(pick(r0 == 0, e.top, e.rows))
	c.BorderBottomWidth, c.BorderBottomColor = line(pick(r1 == rows-1, e.bottom, e.rows))
	c.BorderLeftWidth, c.BorderLeftColor = line(pick(c0 == 0, e.left, e.cols))
	c.BorderRightWidth, c.BorderRightColor = line(pick(c1 == cols-1, e.right, e.cols))
}

// cell builds a cell: its blocks become paragraphs, one Text each.
func (b *builder) cell(c *ast.Cell, def ast.Column, header bool) (*frontend.TableCell, error) {
	th := b.th
	pad := th.Table.Padding.SP
	cell := &frontend.TableCell{PaddingTop: pad, PaddingBottom: pad, PaddingLeft: pad, PaddingRight: pad, IsHeader: header,
		CapHeight: bag.ScaledPointFromFloat(capHeight * b.tableSize().ToPT())}
	align, valign, style := c.Align, c.VAlign, c.Style
	if align == "" && header && th.Table.HeaderAlign != "column" {
		align = th.Table.HeaderAlign
	}
	if align == "" {
		align = def.Align
	}
	if valign == "" {
		valign = def.VAlign
	}
	if style == "" {
		style = def.Style
	}
	cell.HAlign = map[string]frontend.HorizontalAlignment{"center": frontend.HAlignCenter, "right": frontend.HAlignRight}[align]
	if cell.HAlign == frontend.HAlignDefault {
		cell.HAlign = frontend.HAlignLeft
	}
	cell.VAlign = map[string]frontend.VerticalAlignment{"middle": frontend.VAlignMiddle, "bottom": frontend.VAlignBottom}[valign]
	if cell.VAlign == frontend.VAlignDefault {
		cell.VAlign = frontend.VAlignTop
	}
	// the settings go on every text: a table with fixed columns does not apply
	// its own font, size and leading to the cells
	ink := th.Base.Color
	if th.Table.Color != "" {
		ink = th.Table.Color
	}
	base := frontend.TypesettingSettings{
		frontend.SettingColor:      string(ink),
		frontend.SettingFontFamily: b.fam[b.partFont(th.Table.Font)],
		frontend.SettingSize:       b.tableSize(),
		frontend.SettingLeading:    b.tableLeading(),
		// the leading is shared above and below the line, so the text sits in the
		// middle of a cell that is centred (the default leaves it all below)
		frontend.SettingHalfLeading: true,
	}
	switch {
	case header || style == "header" || style == "strong":
		base[frontend.SettingFontWeight] = frontend.FontWeight700
		if header && th.Table.HeaderColor != "" {
			base[frontend.SettingColor] = string(th.Table.HeaderColor)
		}
	case style == "emphasis" || style == "verse":
		base[frontend.SettingStyle] = frontend.FontStyleItalic
	case style == "monospaced" || style == "literal":
		base[frontend.SettingFontFamily] = b.fam[th.Code.Font]
	}
	if style == "literal" {
		base[frontend.SettingPreserveWhitespace] = true
	}
	text := func(items []any, extra frontend.TypesettingSettings) {
		if len(items) == 0 {
			return
		}
		t := frontend.NewText()
		for k, v := range base {
			t.Settings[k] = v
		}
		for k, v := range extra {
			t.Settings[k] = v
		}
		if fam, ok := t.Settings[frontend.SettingFontFamily].(*frontend.FontFamily); ok && fam != nil {
			if st := b.stackFor(fam); st != nil {
				t.Settings[frontend.SettingFontFamilyStack] = st
			}
		}
		if b.rtl {
			t.Settings[frontend.SettingDirection] = frontend.DirectionRTL
		}
		t.Items = items
		cell.Contents = append(cell.Contents, t)
	}
	for _, blk := range c.Blocks {
		switch blk := blk.(type) {
		case *ast.Paragraph:
			text(b.inlines(blk.Content), nil)
		case *ast.Macro:
			if blk.Name == "image" {
				cell.Contents = append(cell.Contents, frontend.FormatToVList(func(w bag.ScaledPoint) (*node.VList, error) {
					return b.cellPicture(blk, w, base)
				}))
				continue
			}
			if blk.Name == "signature" {
				if header {
					err := fmt.Errorf("a signature:: macro is not allowed in a repeating table header")
					b.report(render.SeverityError, "signature.in-header", blk.Span, "%v", err)
					return nil, err
				}
				spec, err := b.parseSignature(blk)
				if err != nil {
					return nil, err
				}
				cell.Contents = append(cell.Contents, frontend.FormatToVList(func(w bag.ScaledPoint) (*node.VList, error) {
					return b.buildSignatureBox(spec, b.signatureWidth(spec.Width, w))
				}))
				continue
			}
			text([]any{blocksText(ast.Blocks{blk})}, nil)
		case *ast.BlockNode:
			if blk.Name == "open" && blk.Style == "signatures" {
				b.report(render.SeverityWarning, "signature.unexpected-block", blk.Span, "a [signatures] container is not allowed inside a table cell: use signature:: directly")
				continue
			}
			if isMermaid(blk) {
				cell.Contents = append(cell.Contents, frontend.FormatToVList(func(w bag.ScaledPoint) (*node.VList, error) {
					return b.cellMermaid(blk, w, base)
				}))
				continue
			}
			if isPikchr(blk) {
				cell.Contents = append(cell.Contents, frontend.FormatToVList(func(w bag.ScaledPoint) (*node.VList, error) {
					return b.cellPikchr(blk, w, base)
				}))
				continue
			}
			if barcode.IsBlock(blk.Name, blk.Style) {
				cell.Contents = append(cell.Contents, frontend.FormatToVList(func(w bag.ScaledPoint) (*node.VList, error) {
					return b.cellCode(blk, w, base)
				}))
				continue
			}
			if blk.Lines != "" {
				text([]any{strings.TrimRight(blk.Lines, "\n")}, frontend.TypesettingSettings{
					frontend.SettingPreserveWhitespace: true, frontend.SettingFontFamily: b.fam[th.Code.Font]})
				continue
			}
			text([]any{blocksText(ast.Blocks{blk})}, nil)
		case *ast.List:
			// a list in a cell: one line for each item, with its marker
			for i, it := range blk.Items {
				mark := "• "
				if blk.Variant == "ordered" {
					mark = strconv.Itoa(i+1) + ". "
				}
				var items []any
				for _, ib := range it.Blocks {
					if p, ok := ib.(*ast.Paragraph); ok {
						items = append(items, b.inlines(p.Content)...)
					}
				}
				if len(items) > 0 {
					text(append([]any{mark}, items...), nil)
				}
			}
		default:
			text([]any{blocksText(ast.Blocks{blk})}, nil)
		}
	}
	return cell, nil
}

// cellPicture sets the picture of an image:: macro in a cell w wide: its
// width is a share of the cell, it is never wider, and align=center or
// align=right moves it. A picture that cannot be read leaves its alternative
// text, in the font of the cell.
func (b *builder) cellPicture(m *ast.Macro, w bag.ScaledPoint, base frontend.TypesettingSettings) (*node.VList, error) {
	defer func(old bag.ScaledPoint) { b.width = old }(b.width)
	b.width = w
	pic, err := b.loadImage(m.Target, m.Attributes, w)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.image", m.Span, "the image %q is left out: %v", m.Target, err)
		alt := m.Attributes["alt"]
		if alt == "" {
			alt = m.Target
		}
		return b.format([]any{"[" + alt + "]"}, base, b.partFont(b.th.Table.Font), b.tableSize(), b.tableLeading(), w, frontend.HAlignLeft)
	}
	alt := m.Attributes["alt"]
	if alt == "" {
		alt = m.Target
	}
	return b.cellPlaced(pic, w, m.Attributes["align"], alt), nil
}

// cellCode sets a QR code or barcode block in a cell w wide, as cellPicture
// sets a picture; one that cannot be drawn leaves its data.
func (b *builder) cellCode(blk *ast.BlockNode, w bag.ScaledPoint, base frontend.TypesettingSettings) (*node.VList, error) {
	pic, err := b.codePicture(blk.Style, blk.Lines, blk.Attributes, blk.Span, w)
	if err != nil {
		return b.format([]any{blk.Lines}, base, b.partFont(b.th.Code.Font), b.tableSize(), b.tableLeading(), w, frontend.HAlignLeft)
	}
	return b.cellPlaced(pic, w, blk.Attributes["align"], codeAlt(blk.Attributes, blk.Lines)), nil
}

// cellMermaid sets a Mermaid diagram in a cell w wide, as cellPicture sets
// a picture; one that cannot be drawn leaves its source, reported.
func (b *builder) cellMermaid(blk *ast.BlockNode, w bag.ScaledPoint, base frontend.TypesettingSettings) (*node.VList, error) {
	src := blk.Lines
	var pic *picture
	err := fmt.Errorf("the source is longer than %d KiB", maxMermaidBytes>>10)
	if len(src) <= maxMermaidBytes {
		var svg []byte
		if svg, err = b.renderMermaidCached(src); err == nil {
			pic, err = b.picture("diagram.svg", svg, blk.Attributes, w)
		}
	}
	if err != nil {
		b.report(render.SeverityWarning, "pdf.mermaid", blk.Span, "the diagram is shown as source: %v", err)
		if len(src) > maxMermaidBytes { // too long to draw, and to show
			src = "[diagram]"
		}
		return b.format([]any{src}, base, b.partFont(b.th.Code.Font), b.tableSize(), b.tableLeading(), w, frontend.HAlignLeft)
	}
	return b.cellPlaced(pic, w, blk.Attributes["align"], "Diagram"), nil
}

// cellPikchr sets a Pikchr diagram in a cell w wide, as cellPicture sets a
// picture; one that cannot be drawn leaves its source, reported.
func (b *builder) cellPikchr(blk *ast.BlockNode, w bag.ScaledPoint, base frontend.TypesettingSettings) (*node.VList, error) {
	pic := b.pikchrPicture(blk, w)
	if pic == nil {
		return b.format([]any{blk.Lines}, base, b.partFont(b.th.Code.Font), b.tableSize(), b.tableLeading(), w, frontend.HAlignLeft)
	}
	return b.cellPlaced(pic, w, blk.Attributes["align"], pikchrAlt(blk)), nil
}

// cellPlaced is a picture in a cell w wide, moved by align and tagged as a
// figure.
func (b *builder) cellPlaced(pic *picture, w bag.ScaledPoint, align, alt string) *node.VList {
	line := b.framed(pic)
	if gap := w - pic.w; gap > 0 {
		shift := map[string]bag.ScaledPoint{"center": gap / 2, "right": gap}[align]
		if shift > 0 {
			g := fixedGlue(shift)
			line = node.Hpack(node.InsertAfter(g, g, line))
		}
	}
	vl := node.Vpack(line)
	b.retag(vl, "Figure", alt)
	return vl
}

func (b *builder) tableSize() bag.ScaledPoint {
	if s := b.th.Table.Size.SP; s != 0 {
		return s
	}
	return b.th.Base.Size.SP * 9 / 10
}

func (b *builder) tableLeading() bag.ScaledPoint {
	if l := b.th.Table.Leading.SP; l != 0 {
		return l
	}
	return b.th.Base.Leading.SP * 9 / 10
}

// floatTable sets a table with float=left or float=right as a box that waits
// for the paragraph that runs round it, as a floated picture does; its title
// is on top of it, inside the box. It does not float, and returns false, a
// table that is wider than half the text or taller than half a page, which
// are reported: the box cannot break between pages.
func (b *builder) floatTable(t *ast.Table, rows []*node.HList, spans [][][2]int, w bag.ScaledPoint, side string, depth int) (bool, error) {
	avail := b.width - b.indent(depth)
	var hs []*node.HList
	table := b.container("Table")
	var height bag.ScaledPoint
	for i, hl := range rows {
		row := hl.Copy().(*node.HList)
		b.tagRow(row, table, i < len(t.Header), spans[i])
		hs = append(hs, row)
		height += row.Height + row.Depth
	}
	if w > avail/2 || height > b.areaH/2 {
		b.report(render.SeverityWarning, "pdf.table", t.Span, "the table does not float: it is wider than half the text or taller than half a page; it is set against the %s edge", side)
		return false, nil
	}
	box := node.Node(b.rowsList(hs))
	key := ""
	if len(t.Title) > 0 {
		label := ast.Inlines{&ast.Text{Value: b.numbered("caption.table", &b.tables)}}
		key = b.register("lot", append(label, t.Title...), "")
		cap, err := b.tableCaptionBox(append(label, t.Title...), w)
		if err != nil {
			return false, err
		}
		g := fixedGlue(b.th.Caption.Gap.SP)
		if b.th.Table.Caption.Position == "below" {
			node.InsertAfter(box, box, g)
			node.InsertAfter(box, g, cap)
		} else {
			head := node.InsertAfter(cap, cap, g)
			node.InsertAfter(head, g, box)
			box = head
		}
	}
	vl := node.Vpack(box)
	vl.Height, vl.Depth = vl.Height+vl.Depth, 0
	if b.float != nil {
		if err := b.flushFloat(); err != nil {
			return false, err
		}
	}
	b.float = &floated{box: vl, depth: depth, right: side == "right", id: b.takeID(), key: key}
	return true, nil
}
