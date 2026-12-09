package html

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

var olistStyles = []string{"arabic", "loweralpha", "lowerroman", "upperalpha", "upperroman"}
var olistTypes = map[string]string{"loweralpha": "a", "lowerroman": "i", "upperalpha": "A", "upperroman": "I"}

// list writes a list as Asciidoctor does: a div with the kind of list, and
// the ul, ol or dl inside it.
func (d *doc) list(l *ast.List) {
	switch l.Variant {
	case "description":
		d.dlist(l)
	case "ordered":
		d.olist(l)
	case "callout":
		d.open(l, "colist arabic")
		d.title(l)
		d.w("<ol>\n")
		for _, it := range l.Items {
			d.item(it)
		}
		d.w("</ol>\n</div>\n")
	default:
		d.ulist(l)
	}
}

func (d *doc) ulist(l *ast.List) {
	checklist := false
	for _, it := range l.Items {
		checklist = checklist || it.Checked != nil
	}
	class := classes("ulist", l.Style)
	if checklist {
		class = classes(class, "checklist")
	}
	d.open(l, class)
	d.title(l)
	d.w("<ul" + attrList("class", classes(l.Style, map[bool]string{true: "checklist"}[checklist])) + ">\n")
	for _, it := range l.Items {
		d.item(it)
	}
	d.w("</ul>\n</div>\n")
}

func (d *doc) olist(l *ast.List) {
	style := l.Style
	if style == "" {
		style = olistStyles[min(d.listLvl, len(olistStyles)-1)]
	}
	d.open(l, classes("olist", style))
	d.title(l)
	typ := olistTypes[style]
	start := l.Attributes["start"]
	if _, err := strconv.Atoi(start); err != nil {
		start = ""
	}
	rev := ""
	for _, o := range l.Options {
		if o == "reversed" {
			rev = "reversed"
		}
	}
	d.w("<ol" + attrList("class", style, "type", typ, "start", start) + map[bool]string{true: " reversed"}[rev != ""] + ">\n")
	d.listLvl++
	for _, it := range l.Items {
		d.item(it)
	}
	d.listLvl--
	d.w("</ol>\n</div>\n")
}

// item writes a list item: its first paragraph as the text, and the blocks
// after it.
func (d *doc) item(it *ast.ListItem) {
	rest := it.Blocks
	var first ast.Inlines
	if len(rest) > 0 {
		if p, ok := rest[0].(*ast.Paragraph); ok {
			first, rest = p.Content, rest[1:]
		}
	}
	text := d.inlines(first)
	if it.Checked != nil {
		mark := "&#10063; "
		if *it.Checked {
			mark = "&#10003; "
		}
		text = mark + text
	}
	d.w("<li>\n<p>" + text + "</p>\n")
	_ = d.blocks(rest)
	d.w("</li>\n")
}

func (d *doc) dlist(l *ast.List) {
	qanda := l.Style == "qanda"
	if l.Style == "horizontal" {
		d.open(l, "hdlist")
	} else {
		d.open(l, classes(map[bool]string{true: "qlist", false: "dlist"}[qanda], l.Style))
	}
	d.title(l)
	if qanda {
		d.w("<ol>\n")
		for _, it := range l.Items {
			d.w("<li>\n")
			for _, term := range it.Terms {
				d.w("<p><em>" + d.inlines(term) + "</em></p>\n")
			}
			d.defBody(it)
			d.w("</li>\n")
		}
		d.w("</ol>\n</div>\n")
		return
	}
	if l.Style == "horizontal" {
		d.horizontal(l)
		return
	}
	d.w("<dl>\n")
	for _, it := range l.Items {
		for _, term := range it.Terms {
			d.w(`<dt class="hdlist1">` + d.inlines(term) + "</dt>\n")
		}
		if len(it.Blocks) > 0 {
			d.w("<dd>\n")
			d.defBody(it)
			d.w("</dd>\n")
		}
	}
	d.w("</dl>\n</div>\n")
}

func (d *doc) defBody(it *ast.ListItem) {
	rest := it.Blocks
	if len(rest) > 0 {
		if p, ok := rest[0].(*ast.Paragraph); ok {
			d.w("<p>" + d.inlines(p.Content) + "</p>\n")
			rest = rest[1:]
		}
	}
	_ = d.blocks(rest)
}

var _ = strings.TrimSpace

// horizontal is a description list with the terms in a column on the left.
func (d *doc) horizontal(l *ast.List) {
	d.w("<table>\n")
	if w := l.Attributes["labelwidth"]; w != "" || l.Attributes["itemwidth"] != "" {
		d.w("<colgroup>\n" + `<col` + attrList("style", widthStyle(w)) + ">\n" + `<col` + attrList("style", widthStyle(l.Attributes["itemwidth"])) + ">\n</colgroup>\n")
	}
	for _, it := range l.Items {
		terms := make([]string, len(it.Terms))
		for i, t := range it.Terms {
			terms[i] = d.inlines(t)
		}
		d.w("<tr>\n" + `<td class="hdlist1">` + "\n" + strings.Join(terms, "\n<br>\n") + "\n</td>\n")
		d.w(`<td class="hdlist2">` + "\n")
		d.defBody(it)
		d.w("</td>\n</tr>\n")
	}
	d.w("</table>\n</div>\n")
}

func widthStyle(w string) string {
	if w == "" {
		return ""
	}
	if !strings.HasSuffix(w, "%") {
		w += "%"
	}
	return "width: " + w + ";"
}
