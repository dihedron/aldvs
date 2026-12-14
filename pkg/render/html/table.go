package html

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// table writes a table with the classes of Asciidoctor: frame-all, grid-all,
// stretch, and halign and valign on each cell.
func (d *doc) table(t *ast.Table) {
	frame := t.Attributes["frame"]
	if frame == "" {
		frame = "all"
	}
	grid := t.Attributes["grid"]
	if grid == "" {
		grid = "all"
	}
	opts := map[string]bool{}
	for _, o := range t.Options {
		opts[o] = true
	}
	width := "stretch"
	style := ""
	switch {
	case opts["autowidth"]:
		width = "fit-content"
	case t.Attributes["width"] != "" && t.Attributes["width"] != "100%":
		width, style = "", "width: "+strings.TrimSpace(t.Attributes["width"])+";"
		if !strings.HasSuffix(style, "%;") {
			style = strings.TrimSuffix(style, ";") + "%;"
		}
	}
	class := classes("tableblock", "frame-"+frame, "grid-"+grid, width, stripes(t.Attributes["stripes"]), floatClass(t.Attributes["float"]))
	id := d.ids[t]
	d.w("<table" + attrList("id", id, "class", classes(class, strings.Join(t.Roles, " ")), "style", style) + ">\n")
	if len(t.Title) > 0 {
		d.w(`<caption class="title">`)
		if !d.isUnset("caption.table") {
			d.tab++
			d.w(esc(d.label("caption.table")) + " " + strconv.Itoa(d.tab) + ". ")
		}
		d.w(d.inlines(t.Title) + "</caption>\n")
	}
	cols := len(t.Columns)
	if cols > 0 && !opts["autowidth"] {
		d.w("<colgroup>\n")
		total := 0
		for _, c := range t.Columns {
			total += max(c.Width, 1)
		}
		for _, c := range t.Columns {
			d.w(`<col style="width: ` + percent(max(c.Width, 1), total) + `%;">` + "\n")
		}
		d.w("</colgroup>\n")
	}
	section := func(tag string, rows []*ast.Row, kind string) {
		if len(rows) == 0 {
			return
		}
		d.w("<" + tag + ">\n")
		for _, r := range rows {
			d.w("<tr>\n")
			for i, c := range r.Cells {
				d.cell(c, t, i, kind)
			}
			d.w("</tr>\n")
		}
		d.w("</" + tag + ">\n")
	}
	section("thead", t.Header, "header")
	section("tbody", t.Body, "body")
	section("tfoot", t.Footer, "footer")
	d.w("</table>\n")
}

func stripes(s string) string {
	if s == "even" || s == "odd" || s == "all" || s == "hover" {
		return "stripes-" + s
	}
	return ""
}

func floatClass(s string) string {
	if s == "left" || s == "right" {
		return "float-" + s
	}
	return ""
}

// percent is part/total as a percentage with at most four decimals.
func percent(part, total int) string {
	s := strconv.FormatFloat(float64(part)*100/float64(total), 'f', 4, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	return s
}

func (d *doc) cell(c *ast.Cell, t *ast.Table, col int, kind string) {
	var col0 ast.Column
	if col < len(t.Columns) {
		col0 = t.Columns[col]
	}
	cstyle := c.Style
	if cstyle == "" {
		cstyle = col0.Style
	}
	align := firstOf(c.Align, col0.Align, "left")
	valign := firstOf(c.VAlign, col0.VAlign, "top")
	tag := "td"
	if kind == "header" || cstyle == "h" || cstyle == "header" {
		tag = "th"
	}
	d.w("<" + tag + attrList("class", "tableblock halign-"+align+" valign-"+valign,
		"colspan", spanAttr(c.ColSpan), "rowspan", spanAttr(c.RowSpan)) + ">")
	prevCell, prevHdr := d.inTableCell, d.inTableHeader
	d.inTableCell = true
	d.inTableHeader = prevHdr || kind == "header"
	defer func() {
		d.inTableCell, d.inTableHeader = prevCell, prevHdr
		d.w("</" + tag + ">\n")
	}()
	switch cstyle {
	case "a", "asciidoc":
		d.w(`<div class="content">` + "\n")
		_ = d.blocks(c.Blocks)
		d.w("</div>")
	case "l", "literal":
		d.w(`<div class="literal"><pre>` + esc(plainOf(c.Blocks)) + "</pre></div>")
	default:
		for _, blk := range c.Blocks {
			p, ok := blk.(*ast.Paragraph)
			if !ok {
				d.block(blk)
				continue
			}
			text := d.inlines(p.Content)
			switch cstyle {
			case "s", "strong":
				text = "<strong>" + text + "</strong>"
			case "e", "emphasis":
				text = "<em>" + text + "</em>"
			case "m", "monospaced":
				text = "<code>" + text + "</code>"
			case "v", "verse":
				text = `<div class="verse">` + text + "</div>"
			}
			if tag == "th" {
				d.w(text)
			} else {
				d.w(`<p class="tableblock">` + text + "</p>")
			}
		}
	}
}

func spanAttr(n int) string {
	if n > 1 {
		return strconv.Itoa(n)
	}
	return ""
}

func firstOf(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// plainOf is the text of the paragraphs of a cell, one after the other.
func plainOf(bs ast.Blocks) string {
	var parts []string
	for _, b := range bs {
		if p, ok := b.(*ast.Paragraph); ok {
			parts = append(parts, ast.PlainText(p.Content))
		}
	}
	return strings.Join(parts, "\n\n")
}
