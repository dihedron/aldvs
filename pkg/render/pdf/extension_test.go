package pdf

import (
	"regexp"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestIndexMacroSetsTheEntriesWhereItStands(t *testing.T) {
	p := &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "words "}, &ast.IndexTerm{Terms: []string{"zebra"}, Visible: false}}}
	out := pdftotext(t, renderDoc(t, formulaDoc(nil, p, &ast.Macro{Name: "index", Extension: true}), nil, nil))
	if !strings.Contains(out, "zebra") {
		t.Errorf("the index entries are not set:\n%s", out)
	}
}

func TestListOfTablesShowsTheCaptionsAndTheirPages(t *testing.T) {
	tb := &ast.Table{
		BlockMeta: ast.BlockMeta{Title: txt("Prices")},
		Columns:   []ast.Column{{Width: 1}},
		Body:      []*ast.Row{row("Apple")},
	}
	lot := &ast.Macro{Name: "lot", Extension: true}
	doc := &ast.Document{Attributes: map[string]string{"lot-title": "Tabelle"}, Blocks: ast.Blocks{lot, tb}}
	out := pdftotext(t, renderDoc(t, doc, nil, nil))
	if !strings.Contains(out, "Tabelle") || strings.Count(out, "Table 1. Prices") != 2 {
		t.Errorf("the list lacks its title or the caption:\n%s", out)
	}
	if !strings.Contains(out, ". 1") && !strings.Contains(out, " 1\n") {
		t.Errorf("no page number:\n%s", out)
	}
	// a list of figures does not list tables
	doc.Blocks = ast.Blocks{&ast.Macro{Name: "lof", Extension: true}, tb}
	if out := pdftotext(t, renderDoc(t, doc, nil, nil)); strings.Count(out, "Table 1. Prices") != 1 {
		t.Errorf("lof lists a table:\n%s", out)
	}
}

func TestPagebreakOddStartsARightHandPage(t *testing.T) {
	para := func(s string) ast.Block { return &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: s}}} }
	odd := func() ast.Block { return &ast.Macro{Name: "pagebreak-odd", Extension: true} }
	// page 1 is odd: the next page is 2, even and left empty, so "chapter" is on page 3
	for name, doc := range map[string]*ast.Document{
		"one":   formulaDoc(nil, para("front"), odd(), para("chapter")),
		"twice": formulaDoc(nil, para("front"), odd(), odd(), para("chapter")), // the second is at the top of an odd page
	} {
		pages := strings.Split(pdftotext(t, renderDoc(t, doc, nil, nil)), "\f")
		if len(pages) < 3 || !strings.Contains(pages[2], "chapter") || strings.Contains(pages[1], "chapter") || strings.TrimSpace(pages[1]) != "" {
			t.Errorf("%s: chapter is not on page 3: %q", name, pages)
		}
	}
}

func TestListsLinkToCaptionsAndListAFloatingTable(t *testing.T) {
	tb := &ast.Table{
		BlockMeta: ast.BlockMeta{Title: txt("Prices"), Attributes: map[string]string{"float": "left", "width": "30%"}},
		Columns:   []ast.Column{{Width: 1}},
		Body:      []*ast.Row{row("Apple")},
	}
	para := &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "text beside the table"}}}
	doc := &ast.Document{Blocks: ast.Blocks{&ast.Macro{Name: "lot", Extension: true}, tb, para, &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "after"}}}, plainTable()}}
	raw := string(renderDoc(t, doc, map[string]string{"compress": "false"}, nil))
	out := pdftotext(t, []byte(raw))
	if strings.Count(out, "Table 1. Prices") != 2 || strings.Count(out, "Table 2. Plain") != 2 {
		t.Errorf("a floating table or the next one is not listed:\n%s", out)
	}
	if !strings.Contains(raw, "_lot-2") {
		t.Error("the entry has no link to its caption")
	}
}

func plainTable() *ast.Table {
	return &ast.Table{BlockMeta: ast.BlockMeta{Title: txt("Plain")}, Columns: []ast.Column{{Width: 1}}, Body: []*ast.Row{row("x")}}
}

func TestFootnoteOfBlocksIsSetAtTheFootWithItsNumber(t *testing.T) {
	note := &ast.BlockNode{Name: "open", Form: "delimited", BlockMeta: ast.BlockMeta{ID: "tbl", Style: "footnote"},
		Blocks: ast.Blocks{
			&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "NOTETEXT first"}}},
			&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "NOTETEXT second"}}},
		}}
	ref := &ast.Footnote{ID: "tbl", Number: 1}
	doc := formulaDoc(nil, &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "body"}, ref, &ast.Text{Value: " and again"}, &ast.Footnote{ID: "tbl", Number: 1}}}, note)
	out := pdftotext(t, renderDoc(t, doc, nil, nil))
	if strings.Count(out, "NOTETEXT first") != 1 || !strings.Contains(out, "NOTETEXT second") {
		t.Errorf("the note is not set once:\n%s", out)
	}
	if !regexp.MustCompile(`(?m)^\s+1\s*$`).MatchString(out) { // raised, so on a line of its own
		t.Errorf("no number on the note:\n%s", out)
	}
	if strings.Index(out, "NOTETEXT") < strings.Index(out, "and again") {
		t.Errorf("the note comes before the text of its page:\n%s", out)
	}
}

func TestFootnoteBlocksFollowTheThemeKeys(t *testing.T) {
	note := &ast.BlockNode{Name: "open", Form: "delimited", BlockMeta: ast.BlockMeta{ID: "n", Style: "footnote"},
		Blocks: ast.Blocks{&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "NOTETEXT"}}}}}
	doc := formulaDoc(nil, &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "body"}, &ast.Footnote{ID: "n", Number: 1}}}, note)
	at := func(theme string) int { // the column of the text on its line: the number comes before it
		for _, l := range strings.Split(pdftotext(t, renderDoc(t, doc, nil, []byte(theme))), "\n") {
			if i := strings.Index(l, "NOTETEXT"); i >= 0 {
				return i
			}
		}
		return -1
	}
	narrow, wide := at("pdf:\n  footnote:\n    block-indent: 14pt\n"), at("pdf:\n  footnote:\n    block-indent: 90pt\n")
	if wide <= narrow {
		t.Errorf("block-indent does not move the blocks: %d, %d", narrow, wide)
	}
	if _, err := renderTry(t, doc, nil, []byte("pdf:\n  footnote:\n    block-gap: -1pt\n")); err == nil {
		t.Error("a negative block-gap is accepted")
	}
}
