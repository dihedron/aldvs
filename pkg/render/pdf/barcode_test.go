package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func codeBlock(style, data string, attrs map[string]string) *ast.BlockNode {
	b := diagram(style, "", data)
	b.Attributes = attrs
	return b
}

func TestCodesAreDrawnAsVectors(t *testing.T) {
	qr := codeBlock("qrcode", "https://example.org/qr", map[string]string{"xdim": "3"})
	qr.Title = txt("Shop")
	ean := codeBlock("barcode", "4006381333931", map[string]string{"type": "ean13", "width": "40%", "height": "60"})
	ean.Name = "literal"
	inline := &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "Scan "},
		&ast.Barcode{Name: "qrcode", Data: "https://example.org/inline", Attributes: map[string]string{"type": "datamatrix"}},
		&ast.Text{Value: " now."}}}
	bad := codeBlock("barcode", "BAD-DATA", map[string]string{"type": "qr"})
	badInline := &ast.Paragraph{Content: ast.Inlines{&ast.Barcode{Name: "barcode", Data: "NOT-EAN", Attributes: map[string]string{"type": "ean8", "xdim": "x"}}}}
	d := &ast.Document{Blocks: ast.Blocks{qr, ean, inline, bad, badInline}}
	b, diags := renderDiag(t, d)
	var got []string
	for _, dg := range diags {
		got = append(got, dg.Code)
	}
	if strings.Join(got, ",") != "barcode.invalid,barcode.attribute,barcode.invalid" {
		t.Errorf("diagnostics %v", diags)
	}
	text := pdftotext(t, b)
	for _, want := range []string{"Figure 1. Shop", "Scan", "now.", "BAD-DATA", "NOT-EAN"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for _, not := range []string{"example.org", "4006381333931"} {
		if strings.Contains(text, not) {
			t.Errorf("the data of a drawn code shows as text: %q in\n%s", not, text)
		}
	}
	if bytes.Contains(b, []byte("/Image")) {
		t.Error("a code is a bitmap")
	}
}

func TestCodeAlt(t *testing.T) {
	if codeAlt(map[string]string{"alt": "Shop"}, "x") != "Shop" || codeAlt(nil, "x") != "x" {
		t.Error("codeAlt")
	}
}

func TestCodesInTableCells(t *testing.T) {
	cell := func(blk ast.Block) *ast.Cell { return &ast.Cell{Style: "asciidoc", Blocks: ast.Blocks{blk}} }
	tbl := &ast.Table{Format: "psv", Columns: []ast.Column{{Width: 1}, {Width: 1}}, Body: []*ast.Row{{Cells: []*ast.Cell{
		cell(codeBlock("qrcode", "https://example.org/cell", map[string]string{"xdim": "2", "align": "center"})),
		cell(codeBlock("barcode", "CELL-BAD", map[string]string{"type": "ean13"})),
	}}}}
	b, diags := renderDiag(t, &ast.Document{Blocks: ast.Blocks{tbl}})
	if len(diags) == 0 || diags[0].Code != "barcode.invalid" {
		t.Errorf("diagnostics %v", diags)
	}
	text := pdftotext(t, b)
	if strings.Contains(text, "example.org") || !strings.Contains(text, "CELL-BAD") {
		t.Errorf("the code in a cell is not drawn, or the bad one not shown:\n%s", text)
	}
}
