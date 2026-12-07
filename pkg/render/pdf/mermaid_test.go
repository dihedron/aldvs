package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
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
