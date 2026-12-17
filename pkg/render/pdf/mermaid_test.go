package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func diagram(style, lang, src string) *ast.BlockNode {
	b := &ast.BlockNode{Name: "listing", Lines: src}
	b.Style = style
	if lang != "" {
		b.Attributes = map[string]string{"language": lang}
	}
	return b
}

func TestMermaidBlocksAreDrawn(t *testing.T) {
	flow := "flowchart LR\n  A[Start] --> B{Decide}\n  B -->|Yes| C[Done]"
	titled := diagram("mermaid", "", flow)
	titled.Title = txt("Flow")
	d := &ast.Document{Blocks: ast.Blocks{titled, diagram("source", "mermaid", "sequenceDiagram\n  Alice->>Bob: Hello")}}
	b, diags := renderDiag(t, d)
	for _, dg := range diags {
		t.Errorf("diagnostic: %v", dg)
	}
	text := pdftotext(t, b)
	for _, want := range []string{"Start", "Decide", "Alice", "Hello", "Figure 1. Flow"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "flowchart") || strings.Count(text, "Flow") != 1 {
		t.Errorf("the source or the title shows twice:\n%s", text)
	}
}

func TestABadDiagramIsShownAsSource(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{diagram("mermaid", "", "this is no diagram"), diagram("mermaid", "", strings.Repeat("x", maxMermaidBytes+1))}}
	b, diags := renderDiag(t, d)
	n := 0
	for _, dg := range diags {
		if dg.Code == "pdf.mermaid" {
			n++
		}
	}
	if n != 2 || !strings.Contains(pdftotext(t, b), "this is no diagram") {
		t.Errorf("%d diagnostics, text:\n%s", n, pdftotext(t, b))
	}
}

func TestOtherListingsAreNotDiagrams(t *testing.T) {
	if isMermaid(diagram("source", "go", "x")) || isMermaid(&ast.BlockNode{Name: "literal", Lines: "x"}) {
		t.Error("a listing of another language is a diagram")
	}
}

func TestCoversAreOnPagesOfTheirOwn(t *testing.T) {
	assets(t)
	attrs := map[string]string{"imagesdir": "img", "front-cover-image": "image:a.png[]", "back-cover-image": "b.jpg"}
	d := &ast.Document{Title: txt("T"), Attributes: attrs, Blocks: ast.Blocks{para("body text")}}
	b, diags := renderDiag(t, d)
	for _, dg := range diags {
		t.Errorf("diagnostic: %v", dg)
	}
	pages := strings.Split(pdftotext(t, b), "\f") // the last element follows the last page
	if len(pages) != 4 || strings.TrimSpace(pages[0]) != "" || strings.TrimSpace(pages[2]) != "" || !strings.Contains(pages[1], "body text") {
		t.Errorf("pages: %q", pages)
	}
	attrs["front-cover-image"] = "missing.png"
	_, diags = renderDiag(t, d)
	if len(diags) != 1 || diags[0].Code != "pdf.image" {
		t.Errorf("diagnostics for a missing cover: %v", diags)
	}
	if coverTarget(" image::x.png[fit=none] ") != "x.png" || coverTarget("y.png") != "y.png" {
		t.Error("coverTarget")
	}
}

// The heads of the neo look are drawn up to the end of the pulled-back edge,
// so each head must touch the box it points at: the inheritance triangle of a
// class diagram and the barb of a state diagram (fork in internal/mermaid,
// see .specs/aldvs-mermaid.md).
func TestMermaidHeadsTouchTheBox(t *testing.T) {
	fs, err := mermaidFonts()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, src, want string }{
		{"extension start", "classDiagram\nA <|-- B", `M1,7 L18,13 L18,1 Z`},
		{"extension end", "classDiagram\nA --|> B", `M9,1 L9,13 L26,7 Z`},
		{"barb end", "stateDiagram-v2\n[*] --> A", `M17,7 L9,14 L11,7 L9,0 Z`},
	} {
		svg, err := mermaidRenderSafe(tc.src, fs)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !strings.Contains(string(svg), tc.want) {
			t.Errorf("%s: %q is not in the SVG", tc.name, tc.want)
		}
	}
}

func TestMermaidInTableCells(t *testing.T) {
	cell := func(blk ast.Block) *ast.Cell { return &ast.Cell{Style: "asciidoc", Blocks: ast.Blocks{blk}} }
	tbl := &ast.Table{Format: "psv", Columns: []ast.Column{{Width: 1}, {Width: 1}, {Width: 1}}, Body: []*ast.Row{{Cells: []*ast.Cell{
		cell(diagram("mermaid", "", "flowchart LR\n  A[CellStart] --> B[CellEnd]")),
		cell(diagram("mermaid", "", "this is no diagram")),
		cell(diagram("source", "mermaid", strings.Repeat("x", maxMermaidBytes+1))),
	}}}}
	b, diags := renderDiag(t, &ast.Document{Blocks: ast.Blocks{tbl}})
	n := 0
	for _, dg := range diags {
		if dg.Code == "pdf.mermaid" {
			n++
		}
	}
	text := pdftotext(t, b)
	if n == 0 || strings.Contains(text, "flowchart") || !strings.Contains(text, "CellStart") || !strings.Contains(text, "this is no diagram") || !strings.Contains(text, "[diagram]") {
		t.Errorf("%d diagnostics, text:\n%s", n, text)
	}
}
