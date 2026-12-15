package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// yOf is the top edge of the first word of that text, in points.
func yOf(t *testing.T, ws []boxedWord, text string) float64 {
	t.Helper()
	for _, w := range ws {
		if w.text == text {
			return w.y
		}
	}
	t.Fatalf("no word %q", text)
	return 0
}

func TestTableCaptionAboveOrBelow(t *testing.T) {
	tb := func() *ast.Table {
		return &ast.Table{BlockMeta: ast.BlockMeta{Title: txt("Prices")}, Body: []*ast.Row{row("Apple", "1.20")}}
	}
	d := func() *ast.Document { return &ast.Document{Blocks: ast.Blocks{para("before"), tb(), para("after")}} }
	above := words(t, renderDoc(t, d(), nil, nil))
	if !(yOf(t, above, "Table") < yOf(t, above, "Apple")) {
		t.Error("by default the caption of a table is above it")
	}
	below := words(t, renderDoc(t, d(), nil, []byte("pdf:\n  block:\n    table:\n      caption:\n        position: below\n")))
	if !(yOf(t, below, "Apple") < yOf(t, below, "Table") && yOf(t, below, "Table") < yOf(t, below, "after")) {
		t.Error("position: below puts the caption under the table, before the next block")
	}
	if _, err := load([]byte("pdf:\n  block:\n    table:\n      caption:\n        position: beside\n")); err == nil || !strings.Contains(err.Error(), "position") {
		t.Errorf("bad position: %v", err)
	}
}

func TestFigureCaptionAboveOrBelow(t *testing.T) {
	assets(t)
	d := func() *ast.Document {
		m := &ast.Macro{Name: "image", Target: "a.png", BlockMeta: ast.BlockMeta{Title: txt("Pic"), Attributes: map[string]string{"width": "200"}}}
		return &ast.Document{Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{para("before"), m, para("after")}}
	}
	gap := func(theme string) float64 { // from the caption to the text after the figure
		ws := words(t, renderDoc(t, d(), nil, []byte(theme)))
		return yOf(t, ws, "after") - yOf(t, ws, "Figure")
	}
	below, above := gap(""), gap("pdf:\n  block:\n    image:\n      caption:\n        position: above\n")
	if above < below+50 { // the picture, 100pt tall at 200pt wide, is between the caption and the next text
		t.Errorf("distance from caption to the next text: %.0f below, %.0f above", below, above)
	}
	// a picture that floats takes its caption above too
	float := &ast.Macro{Name: "image", Target: "a.png", BlockMeta: ast.BlockMeta{Title: txt("Wrapped"), Attributes: map[string]string{"float": "left", "width": "30%"}}}
	fd := &ast.Document{Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{float, para(strings.Repeat("round the picture ", 40))}}
	if text := pdftotext(t, renderDoc(t, fd, nil, []byte("pdf:\n  block:\n    image:\n      caption:\n        position: above\n"))); !strings.Contains(text, "Figure 1. Wrapped") {
		t.Errorf("floating figure: %q", text)
	}
	if _, err := load([]byte("pdf:\n  block:\n    image:\n      caption:\n        position: beside\n")); err == nil || !strings.Contains(err.Error(), "position") {
		t.Errorf("bad position: %v", err)
	}
}

func TestFloatingTableTakesItsCaptionBelow(t *testing.T) {
	tb := &ast.Table{BlockMeta: ast.BlockMeta{Title: txt("Prices"), Attributes: map[string]string{"float": "left", "width": "30%"}}, Body: []*ast.Row{row("Apple", "1.20")}}
	d := &ast.Document{Blocks: ast.Blocks{tb, para(strings.Repeat("round the table ", 40))}}
	ws := words(t, renderDoc(t, d, nil, []byte("pdf:\n  block:\n    table:\n      caption:\n        position: below\n")))
	if !(yOf(t, ws, "Apple") < yOf(t, ws, "Table")) {
		t.Error("the caption of a floating table is not below it")
	}
}
