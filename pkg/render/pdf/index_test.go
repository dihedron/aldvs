package pdf

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func TestTheIndexNamesThePagesOfItsTerms(t *testing.T) {
	d := &ast.Document{}
	for i := 0; i < 80; i++ {
		d.Blocks = append(d.Blocks, &ast.Paragraph{Content: ast.Inlines{
			&ast.Text{Value: fmt.Sprintf("Paragraph %02d with filler text that takes some room on the page, ", i)},
			&ast.IndexTerm{Terms: []string{fmt.Sprintf("term%02d", i)}},
			&ast.IndexTerm{Terms: []string{"Shared"}},
			&ast.IndexTerm{Terms: []string{"Group", fmt.Sprintf("sub%d", i%3)}},
			&ast.IndexTerm{Terms: []string{"visible word"}, Visible: true},
		}})
	}
	d.Blocks = append(d.Blocks, &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Title: txt("Index"), Style: "index"}})
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	pages := strings.Split(strings.TrimRight(text, "\f"), "\f")
	idx := pages[len(pages)-1]
	for i := 0; i < 80; i++ {
		var at int
		for n, pg := range pages {
			if strings.Contains(pg, fmt.Sprintf("Paragraph %02d ", i)) {
				at = n + 1
			}
		}
		want := regexp.MustCompile(fmt.Sprintf(`(?m)(^|\f)term%02d, %d\s*$`, i, at))
		if !want.MatchString(text) {
			k := strings.Index(text, fmt.Sprintf("term%02d, ", i))
			t.Errorf("term%02d should be listed with page %d; around it: %q", i, at, text[max(k-5, 0):min(k+25, len(text))])
		}
	}
	for _, want := range []string{"\nT\n", "\nS\n", "\nG\n", "Group\n", "   sub0, 1", "visible word, 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("the index lacks %q:\n%s", want, idx)
		}
	}
	// "Shared" is on every page the document has before the index
	m := regexp.MustCompile(`(?m)^Shared, ([0-9, ]+)$`).FindStringSubmatch(text)
	if m == nil || !strings.HasPrefix(m[1], "1, 2") {
		t.Errorf("Shared = %v", m)
	}
}

func TestNoIndexSectionNoIndex(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{Content: ast.Inlines{&ast.IndexTerm{Terms: []string{"x"}}, &ast.Text{Value: "text"}}}}}
	if text := pdftotext(t, renderDoc(t, d, nil, nil)); strings.Contains(text, "x, 1") {
		t.Error("an index without a section")
	}
	// terms in tables, lists and boxes are found; an empty path is ignored
	d = &ast.Document{Blocks: ast.Blocks{
		&ast.List{Variant: "description", Items: []*ast.ListItem{{Terms: []ast.Inlines{{&ast.IndexTerm{Terms: []string{"inlist"}}, &ast.Text{Value: "t"}}}, Blocks: ast.Blocks{para("d")}}}},
		&ast.Table{Body: []*ast.Row{{Cells: []*ast.Cell{{Blocks: ast.Blocks{&ast.Paragraph{Content: ast.Inlines{&ast.Strong{Content: ast.Inlines{&ast.IndexTerm{Terms: []string{"intable"}}, &ast.Text{Value: "c"}}}}}}}}}}},
		block("sidebar", "", "", &ast.Paragraph{Content: ast.Inlines{&ast.IndexTerm{Terms: []string{"inbox"}}, &ast.IndexTerm{}, &ast.Text{Value: "b"}}}),
		&ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Title: txt("Index"), Style: "index"}},
	}}
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	for _, want := range []string{"inlist, 1", "intable, 1", "inbox, 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q:\n%s", want, text)
		}
	}
}
