package docx

import (
	"strconv"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

const listIndent = 567 // 1 cm: the room of a marker, and the step of a nested list

// list writes a list. Every list is a w:num of its own, so that an ordered
// list starts again at 1 (or at its start attribute); the level of a nested
// list is its depth, which is what gives it its own kind of marker.
func (d *doc) list(l *ast.List) {
	level := d.listDepth
	d.listDepth++
	defer func() { d.listDepth-- }()
	if l.Variant == "description" {
		for _, it := range l.Items {
			for _, term := range it.Terms {
				d.para(pOpts{style: "DescriptionTerm", keepNext: true}, d.runs(term, style{}))
			}
			d.withIndent(listIndent, func() { _ = d.blocks(it.Blocks) })
		}
		return
	}
	abstract := 0
	switch l.Variant {
	case "ordered":
		abstract = 1
	case "callout":
		abstract = 2
	}
	start := 1
	if v, err := strconv.Atoi(l.Attributes["start"]); err == nil && v > 0 {
		start = v
	}
	numID := d.newNum(abstract, level, start)
	for _, it := range l.Items {
		d.item(it, numID, level)
	}
}

func (d *doc) item(it *ast.ListItem, numID, level int) {
	rest := it.Blocks
	var first ast.Inlines
	if len(rest) > 0 {
		if p, ok := rest[0].(*ast.Paragraph); ok {
			first, rest = p.Content, rest[1:]
		}
	}
	o := pOpts{style: "ListParagraph", left: listIndent, hang: listIndent}
	content := d.runs(first, style{})
	if it.Checked != nil {
		mark := "☐ "
		if *it.Checked {
			mark = "☑ "
		}
		content = run("", t(mark)) + content
	} else {
		o.num = `<w:numPr><w:ilvl w:val="` + itoa(level) + `"/><w:numId w:val="` + itoa(numID) + `"/></w:numPr>`
	}
	d.para(o, content)
	d.withIndent(listIndent, func() { _ = d.blocks(rest) })
}
