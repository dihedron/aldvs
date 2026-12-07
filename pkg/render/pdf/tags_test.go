package pdf

import (
	"bytes"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func TestFormatOptionsAreChecked(t *testing.T) {
	for _, bad := range []map[string]string{{"pdfa": "1b"}, {"pdfua": "2"}} {
		if _, err := renderTry(t, sampleDoc(1), bad); err == nil {
			t.Errorf("options %v: no error", bad)
		}
	}
	for _, ok := range []map[string]string{{"pdfa": "off", "pdfua": "off"}, {"pdfa": "3b"}, {"pdfua": "1"}} {
		if _, err := renderTry(t, sampleDoc(1), ok); err != nil {
			t.Errorf("options %v: %v", ok, err)
		}
	}
}

func TestPDFAClaimsItsConformance(t *testing.T) {
	b := renderDoc(t, sampleDoc(2), map[string]string{"pdfa": "3b", "compress": "false"}, nil)
	for _, want := range []string{"<pdfaid:part>3</pdfaid:part>", "<pdfaid:conformance>B</pdfaid:conformance>", "/OutputIntents"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("PDF/A file lacks %s", want)
		}
	}
	plain := renderDoc(t, sampleDoc(2), map[string]string{"compress": "false"}, nil)
	if bytes.Contains(plain, []byte("pdfaid:part")) {
		t.Error("a plain file claims PDF/A")
	}
}

func TestPDFUAHasAStructureTree(t *testing.T) {
	assets(t)
	d := imageDoc(map[string]string{"alt": "a red square"}, "A picture")
	d.Title = txt("The title")
	d.Blocks = append(d.Blocks, &ast.Section{Level: 1, Title: txt("Part"), Blocks: ast.Blocks{para("under it")}})
	b := renderDoc(t, d, map[string]string{"pdfua": "1", "compress": "false"}, nil)
	for _, want := range []string{"/StructTreeRoot", "/S /Document", "/S /H1", "/S /H2", "/S /P", "/S /Figure", "a red square", "/Marked true", "pdfuaid:part"} {
		if !bytes.Contains(b, []byte(want)) && !bytes.Contains(b, []byte(want[0:0]+compact(want))) {
			t.Errorf("PDF/UA file lacks %q", want)
		}
	}
	if bytes.Contains(renderDoc(t, d, map[string]string{"compress": "false"}, nil), []byte("/StructTreeRoot")) {
		t.Error("a plain file has a structure tree")
	}
}

// compact is s without spaces: the library writes either form.
func compact(s string) string { return string(bytes.ReplaceAll([]byte(s), []byte(" "), nil)) }

func TestListsAndTablesHaveTheirStructure(t *testing.T) {
	item := func(s string) *ast.ListItem { return &ast.ListItem{Blocks: ast.Blocks{para(s)}} }
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.List{Variant: "ordered", Items: []*ast.ListItem{item("one"), item("two")}},
		&ast.List{Variant: "unordered", Items: []*ast.ListItem{item("a")}},
		&ast.List{Variant: "description", Items: []*ast.ListItem{{Terms: []ast.Inlines{txt("term")}, Blocks: ast.Blocks{para("def")}}}},
		&ast.Table{Header: []*ast.Row{row("H1", "H2")}, Body: []*ast.Row{row("a", "b")}},
	}}
	b := renderDoc(t, d, map[string]string{"pdfua": "1", "compress": "false"}, nil)
	for _, want := range []string{"/S /L", "/S /LI", "/S /LBody", "/S /Lbl", "/S /Table", "/S /TR", "/S /TH", "/S /TD", "/Decimal", "/Disc", "/Scope /Column"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the structure tree lacks %s", want)
		}
	}
}

func TestSpansAreWrittenForTheCells(t *testing.T) {
	wide := &ast.Cell{ColSpan: 2, Blocks: ast.Blocks{para("wide")}}
	tall := &ast.Cell{RowSpan: 2, Blocks: ast.Blocks{para("tall")}}
	tb := &ast.Table{Body: []*ast.Row{
		{Cells: []*ast.Cell{wide, {Blocks: ast.Blocks{para("c")}}}},
		{Cells: []*ast.Cell{tall, {Blocks: ast.Blocks{para("b")}}, {Blocks: ast.Blocks{para("c")}}}},
		row("b", "c"),
	}}
	b := renderDoc(t, tableDoc(tb), map[string]string{"pdfua": "1", "compress": "false"}, nil)
	for _, want := range []string{"/ColSpan 2", "/RowSpan 2"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the structure tree lacks %s", want)
		}
	}
	if n := bytes.Count(b, []byte("/S /TD")); n != 7 {
		t.Errorf("%d cells in the tree, want 7", n)
	}
}
