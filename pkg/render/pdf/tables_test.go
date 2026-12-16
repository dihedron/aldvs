package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func cell(s string) *ast.Cell { return &ast.Cell{Blocks: ast.Blocks{para(s)}} }

func row(cells ...string) *ast.Row {
	r := &ast.Row{}
	for _, c := range cells {
		r.Cells = append(r.Cells, cell(c))
	}
	return r
}

func tableDoc(tb *ast.Table) *ast.Document { return &ast.Document{Blocks: ast.Blocks{tb}} }

func TestATableKeepsItsTextAndTitle(t *testing.T) {
	tb := &ast.Table{
		BlockMeta: ast.BlockMeta{Title: txt("Prices"), Options: []string{"header"}},
		Columns:   []ast.Column{{Width: 2}, {Width: 1, Align: "right"}},
		Header:    []*ast.Row{row("Fruit", "Price")},
		Body:      []*ast.Row{row("Apple", "1.20"), row("Pear", "0.90")},
		Footer:    []*ast.Row{row("Total", "2.10")},
	}
	text := pdftotext(t, renderDoc(t, tableDoc(tb), nil, nil))
	for _, want := range []string{"Table 1. Prices", "Fruit", "Apple", "Pear", "Total", "2.10"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestTheHeaderRepeatsOnEveryPage(t *testing.T) {
	tb := &ast.Table{Header: []*ast.Row{row("HEADCELL", "x")}}
	for i := 0; i < 120; i++ {
		tb.Body = append(tb.Body, row(fmt.Sprintf("row %d", i), "v"))
	}
	b := renderDoc(t, tableDoc(tb), nil, nil)
	text := pdftotext(t, b)
	pages := strings.Count(text, "\f")
	if pages < 3 || strings.Count(text, "HEADCELL") != pages {
		t.Errorf("pages %d, header seen %d times", pages, strings.Count(text, "HEADCELL"))
	}
	if !strings.Contains(text, "row 119") {
		t.Error("the last row is missing")
	}
}

func TestSpansStylesAndEdges(t *testing.T) {
	strong := &ast.Cell{Style: "strong", Blocks: ast.Blocks{para("bold")}}
	lit := &ast.Cell{Style: "literal", ColSpan: 2, Blocks: ast.Blocks{&ast.BlockNode{Name: "listing", Lines: "a  b\n"}}}
	tall := &ast.Cell{RowSpan: 2, VAlign: "middle", Align: "center", Blocks: ast.Blocks{para("tall")}}
	empty := &ast.Cell{}
	for _, attrs := range []map[string]string{nil, {"frame": "ends", "grid": "cols"}, {"frame": "sides", "grid": "rows", "stripes": "odd"}, {"frame": "none", "grid": "none", "stripes": "all", "width": "50%"}, {"width": "bogus"}} {
		tb := &ast.Table{BlockMeta: ast.BlockMeta{Attributes: attrs, Options: []string{"autowidth"}},
			Columns: []ast.Column{{Style: "emphasis"}, {Style: "monospaced", VAlign: "bottom"}, {}},
			Body: []*ast.Row{
				{Cells: []*ast.Cell{strong, cell("two"), tall}},
				{Cells: []*ast.Cell{lit, empty}},
				{Cells: []*ast.Cell{cell("a"), cell("b"), cell("c"), cell("overflow cell is dropped")}},
			}}
		if _, err := renderTry(t, tableDoc(tb), nil); err != nil {
			t.Errorf("%v: %v", attrs, err)
		}
	}
}

func TestEmptyAndHugeTables(t *testing.T) {
	if b := renderDoc(t, tableDoc(&ast.Table{}), nil, nil); !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Error("an empty table broke the document")
	}
	huge := &ast.Table{}
	for i := 0; i <= maxTableCells/10; i++ {
		huge.Body = append(huge.Body, row("a", "b", "c", "d", "e", "f", "g", "h", "i", "j"))
	}
	_, diags := renderDiag(t, tableDoc(huge))
	found := false
	for _, d := range diags {
		found = found || d.Code == "pdf.limit"
	}
	if !found {
		t.Error("no pdf.limit diagnostic for a table over the limit")
	}
}

func TestTableThemeStripesAreChecked(t *testing.T) {
	d, _ := New().CheckTheme(t.Context(), []byte("pdf:\n  block:\n    table:\n      stripes: zebra\n"))
	if len(d) != 1 {
		t.Errorf("diagnostics = %v", d)
	}
}

func TestTableThemeFrameGridAndCaption(t *testing.T) {
	th, err := load([]byte("pdf:\n  block:\n    table:\n      frame: ends\n      grid: rows\n      caption:\n        align: left\n        style: bold\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := edgesOf(th.Table.Frame, th.Table.Grid, nil); got != (tableEdges{top: true, bottom: true, rows: true}) {
		t.Errorf("rules only: %+v", got)
	}
	// the attributes of the table win over the theme
	if got := edgesOf(th.Table.Frame, th.Table.Grid, map[string]string{"frame": "all", "grid": "all"}); got != edgesOf("all", "all", nil) {
		t.Errorf("attributes: %+v", got)
	}
	if th.Table.Caption.Align != "left" || th.Table.Caption.Style != "bold" {
		t.Errorf("caption: %+v", th.Table.Caption)
	}
	def, _ := load(nil)
	if def.Table.Frame != "all" || def.Table.Grid != "all" || def.Table.Caption.Align != "center" || def.Table.Caption.Style != "italic" {
		t.Errorf("defaults: %+v", def.Table)
	}
	for _, in := range []string{"frame: zebra", "grid: zebra", "caption: {align: up}", "caption: {style: loud}"} {
		if _, err := load([]byte("pdf:\n  block:\n    table:\n      " + in + "\n")); err == nil || !strings.Contains(err.Error(), "table") {
			t.Errorf("%q: %v", in, err)
		}
	}
}

func TestTableHeaderAlignFromTheTheme(t *testing.T) {
	tb := func() *ast.Table {
		return &ast.Table{BlockMeta: ast.BlockMeta{Options: []string{"header"}},
			Columns: []ast.Column{{Width: 1}, {Width: 1}},
			Header:  []*ast.Row{row("HEADER", "OTHER")}, Body: []*ast.Row{row("a-long-cell-text-here", "b")}}
	}
	x := func(theme string) float64 { // left edge of the first header word
		for _, w := range words(t, renderDoc(t, tableDoc(tb()), nil, []byte(theme))) {
			if w.text == "HEADER" {
				return w.x
			}
		}
		t.Fatal("no header")
		return 0
	}
	left, centre := x(""), x("pdf:\n  block:\n    table:\n      header-align: center\n")
	if centre < left+20 {
		t.Errorf("the header is at %.0f, and %.0f when centred", left, centre)
	}
	if got := x("pdf:\n  block:\n    table:\n      header-align: column\n"); got != left {
		t.Errorf("column is the default: %.0f %.0f", got, left)
	}
	if _, err := load([]byte("pdf:\n  block:\n    table:\n      header-align: up\n")); err == nil || !strings.Contains(err.Error(), "header-align") {
		t.Errorf("bad value: %v", err)
	}
}

func TestATableCaptionIsAlignedAgainstTheTable(t *testing.T) {
	tb := &ast.Table{
		BlockMeta: ast.BlockMeta{Title: txt("Prices"), Attributes: map[string]string{"width": "40%", "align": "right"}},
		Body:      []*ast.Row{row("Apple", "1.20")},
	}
	pos := func(theme string) (cap, cell float64) {
		for _, w := range words(t, renderDoc(t, tableDoc(tb), nil, []byte(theme))) {
			switch w.text {
			case "Table":
				cap = w.x
			case "Apple":
				cell = w.x
			}
		}
		return
	}
	cap, cell := pos("pdf:\n  block:\n    table:\n      caption: {align: left}\n")
	if cap < 100 || cap > cell+1 {
		t.Errorf("the caption starts at %.1f, the table at %.1f: the caption is not against the table", cap, cell)
	}
}

func TestAnImageInACellStaysInTheCell(t *testing.T) {
	assets(t)
	d := &ast.Document{Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{&ast.Table{
		Body: []*ast.Row{{Cells: []*ast.Cell{{Blocks: ast.Blocks{&ast.Macro{Name: "image", Target: "a.png", Attributes: map[string]string{"width": "100%"}}}}, cell("text")}}},
	}}}
	out, diags := renderDocDiag(t, d)
	if len(diags) != 0 {
		t.Fatalf("diagnostics: %v", diags)
	}
	if !bytes.Contains(out, []byte("/Subtype /Image")) && !bytes.Contains(out, []byte("/Subtype/Image")) {
		t.Error("the picture is not in the page")
	}
}
