package pdf

import (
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
