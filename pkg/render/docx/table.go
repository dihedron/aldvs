package docx

import (
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// width is the width the content has, in twips: the text, less the margins
// and the frames, or the cell it is in.
func (d *doc) width() int {
	if d.cell > 0 {
		return d.cell
	}
	return max(d.textW-d.indent-d.rind, 720)
}

func (d *doc) table(tb *ast.Table) {
	if len(tb.Title) > 0 {
		d.captionPara("caption.table", "Table", &d.tab, tb.Title, "Caption", "", true)
	}
	ncols := len(tb.Columns)
	if ncols == 0 {
		for _, rows := range [][]*ast.Row{tb.Header, tb.Body, tb.Footer} {
			for _, r := range rows {
				n := 0
				for _, c := range r.Cells {
					n += max(c.ColSpan, 1)
				}
				ncols = max(ncols, n)
			}
		}
	}
	if ncols == 0 {
		return
	}
	total := d.width()
	weights := make([]int, ncols)
	sum := 0
	for i := range weights {
		weights[i] = 1
		if i < len(tb.Columns) && tb.Columns[i].Width > 0 {
			weights[i] = tb.Columns[i].Width
		}
		sum += weights[i]
	}
	grid := make([]int, ncols)
	for i := range grid {
		grid[i] = total * weights[i] / sum
	}
	tstyle := "AsciiDocTable"
	if tb.Attributes["frame"] == "none" || tb.Attributes["grid"] == "none" {
		tstyle = "AsciiDocTableBare"
	}
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr><w:tblStyle w:val="` + tstyle + `"/>`)
	if d.rtl {
		b.WriteString(`<w:bidiVisual/>`)
	}
	b.WriteString(`<w:tblW w:w="` + itoa(total) + `" w:type="dxa"/>`)
	if d.indent > 0 && d.cell == 0 {
		b.WriteString(`<w:tblInd w:w="` + itoa(d.indent) + `" w:type="dxa"/>`)
	}
	b.WriteString(`<w:tblLayout w:type="fixed"/><w:tblLook w:val="04A0" w:firstRow="1" w:lastRow="0" w:firstColumn="0" w:lastColumn="0" w:noHBand="0" w:noVBand="1"/></w:tblPr><w:tblGrid>`)
	for _, g := range grid {
		b.WriteString(`<w:gridCol w:w="` + itoa(g) + `"/>`)
	}
	b.WriteString(`</w:tblGrid>`)

	pending := make([]int, ncols) // rows still to cover below a cell with a rowspan
	spans := make([]int, ncols)
	section := func(rows []*ast.Row, kind string) {
		for _, r := range rows {
			b.WriteString(d.row(r, kind, tb, grid, pending, spans))
		}
	}
	section(tb.Header, "header")
	section(tb.Body, "body")
	section(tb.Footer, "footer")
	b.WriteString(`</w:tbl>`)
	d.pending = ""
	d.emit(b.String())
	if d.cell == 0 {
		d.emit(`<w:p><w:pPr><w:spacing w:after="0" w:line="120" w:lineRule="exact"/></w:pPr></w:p>`)
	}
}

func (d *doc) row(r *ast.Row, kind string, tb *ast.Table, grid, pending, spans []int) string {
	var b strings.Builder
	b.WriteString(`<w:tr><w:trPr><w:cantSplit/>`)
	if kind == "header" {
		b.WriteString(`<w:tblHeader/>`)
	}
	b.WriteString(`</w:trPr>`)
	col := 0
	cover := func() { // the cells that rows above cover
		for col < len(grid) && pending[col] > 0 {
			span := max(spans[col], 1)
			b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(sum(grid, col, span)) + `" w:type="dxa"/>`)
			if span > 1 {
				b.WriteString(`<w:gridSpan w:val="` + itoa(span) + `"/>`)
			}
			b.WriteString(`<w:vMerge/></w:tcPr><w:p/></w:tc>`)
			for i := col; i < col+span && i < len(grid); i++ {
				pending[i]--
			}
			col += span
		}
	}
	for _, c := range r.Cells {
		cover()
		if col >= len(grid) {
			break
		}
		span := min(max(c.ColSpan, 1), len(grid)-col)
		b.WriteString(d.cellXML(c, kind, tb, col, span, sum(grid, col, span)))
		if c.RowSpan > 1 {
			for i := col; i < col+span; i++ {
				pending[i], spans[i] = c.RowSpan-1, 0
			}
			spans[col] = span
		}
		col += span
	}
	cover()
	b.WriteString(`</w:tr>`)
	return b.String()
}

func sum(grid []int, from, n int) int {
	s := 0
	for i := from; i < from+n && i < len(grid); i++ {
		s += grid[i]
	}
	return s
}

var valigns = map[string]string{"top": "top", "middle": "center", "bottom": "bottom"}

func (d *doc) cellXML(c *ast.Cell, kind string, tb *ast.Table, col, span, width int) string {
	var col0 ast.Column
	if col < len(tb.Columns) {
		col0 = tb.Columns[col]
	}
	cstyle := c.Style
	if cstyle == "" {
		cstyle = col0.Style
	}
	align := c.Align
	if align == "" {
		align = col0.Align
	}
	valign := c.VAlign
	if valign == "" {
		valign = col0.VAlign
	}
	var tc strings.Builder
	tc.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(width) + `" w:type="dxa"/>`)
	if span > 1 {
		tc.WriteString(`<w:gridSpan w:val="` + itoa(span) + `"/>`)
	}
	if c.RowSpan > 1 {
		tc.WriteString(`<w:vMerge w:val="restart"/>`)
	}
	if kind == "header" {
		tc.WriteString(shade("F2F2F2"))
	}
	if v, ok := valigns[valign]; ok {
		tc.WriteString(`<w:vAlign w:val="` + v + `"/>`)
	}
	tc.WriteString(`</w:tcPr>`)

	st := style{}
	switch {
	case kind != "body" || cstyle == "h" || cstyle == "header":
		st.bold = true
	case cstyle == "s" || cstyle == "strong":
		st.bold = true
	case cstyle == "e" || cstyle == "emphasis":
		st.italic = true
	case cstyle == "m" || cstyle == "monospaced" || cstyle == "l" || cstyle == "literal":
		st.mono = true
	}
	jc := map[string]string{"left": "left", "center": "center", "right": "right"}[align]

	out, cell, indent, rind, box, pd, base, calign, pend := d.out, d.cell, d.indent, d.rind, d.box, d.pdefault, d.base, d.cellAlign, d.pending
	d.out = &strings.Builder{}
	d.cell, d.indent, d.rind, d.box = max(width-216, 360), 0, 0, nil
	d.pdefault, d.base, d.cellAlign, d.pending = "TableText", st, jc, ""
	_ = d.blocks(c.Blocks)
	body := d.out.String()
	d.out, d.cell, d.indent, d.rind, d.box = out, cell, indent, rind, box
	d.pdefault, d.base, d.cellAlign, d.pending = pd, base, calign, pend
	if body == "" || strings.HasSuffix(body, "</w:tbl>") {
		body += `<w:p/>`
	}
	tc.WriteString(body + `</w:tc>`)
	return tc.String()
}
