package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestPikchrIsDrawnAsVectors(t *testing.T) {
	ok := diagram("pikchr", "", `box "Parser" ; arrow ; box "Writer"`)
	ok.Title = txt("Flow")
	src := diagram("", "pikchr", `circle "Round"`)
	src.Attributes["width"], src.Attributes["align"] = "30%", "right"
	lit := diagram("pikchr", "", `oval "Literal"`)
	lit.Name = "literal"
	bad := diagram("pikchr", "", "box wid nosuchvar")
	d := &ast.Document{Blocks: ast.Blocks{ok, src, lit, bad}}
	b, diags := renderDiag(t, d)
	if len(diags) != 1 || diags[0].Code != "pikchr.invalid" || !strings.Contains(diags[0].Message, "no such variable") {
		t.Errorf("diagnostics %v", diags)
	}
	text := pdftotext(t, b)
	for _, want := range []string{"Parser", "Writer", "Round", "Literal", "Figure 1. Flow", "box wid nosuchvar"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "arrow") {
		t.Errorf("the source of a drawn diagram shows:\n%s", text)
	}
	if bytes.Contains(b, []byte("/Image")) {
		t.Error("a diagram is a bitmap")
	}
}

func TestPikchrInTableCells(t *testing.T) {
	cell := func(blk ast.Block) *ast.Cell { return &ast.Cell{Style: "asciidoc", Blocks: ast.Blocks{blk}} }
	tbl := &ast.Table{Format: "psv", Columns: []ast.Column{{Width: 1}, {Width: 1}}, Body: []*ast.Row{{Cells: []*ast.Cell{
		cell(diagram("pikchr", "", `box "Inside"`)),
		cell(diagram("pikchr", "", "&000")),
	}}}}
	b, diags := renderDiag(t, &ast.Document{Blocks: ast.Blocks{tbl}})
	if len(diags) != 1 || diags[0].Code != "pikchr.panic" {
		t.Errorf("diagnostics %v", diags)
	}
	text := pdftotext(t, b)
	if !strings.Contains(text, "Inside") || !strings.Contains(text, "&000") {
		t.Errorf("the diagram in a cell is not drawn, or the bad one not shown:\n%s", text)
	}
}
