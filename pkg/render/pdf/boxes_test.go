package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func block(name, style string, title string, blocks ...ast.Block) *ast.BlockNode {
	b := &ast.BlockNode{Name: name, Blocks: blocks, BlockMeta: ast.BlockMeta{Style: style}}
	if title != "" {
		b.Title = txt(title)
	}
	return b
}

func TestBoxesKeepTheirTextAndLabels(t *testing.T) {
	quote := block("quote", "", "", para("To be or not to be"))
	quote.Attributes = map[string]string{"attribution": "Shakespeare", "citetitle": "Hamlet"}
	onlyWho := block("quote", "", "", para("x"))
	onlyWho.Attributes = map[string]string{"attribution": "Someone"}
	verse := block("verse", "", "Poem", &ast.Paragraph{Content: txt("line one\nline two")})
	d := &ast.Document{Blocks: ast.Blocks{
		block("admonition", "WARNING", "", para("mind the gap")),
		block("admonition", "", "", para("default kind")),
		block("admonition", "TIP", "", para("t")), block("admonition", "IMPORTANT", "", para("i")), block("admonition", "CAUTION", "", para("c")),
		block("sidebar", "", "Aside", para("side text")),
		block("example", "", "Sample", para("example text")),
		block("example", "", "Another", para("more")),
		block("example", "", "", para("untitled")),
		quote, onlyWho, verse,
		block("open", "", "Open title", para("open text")),
		&ast.Paragraph{BlockMeta: ast.BlockMeta{Title: txt("Para title")}, Content: txt("body")},
		&ast.BlockNode{Name: "listing", BlockMeta: ast.BlockMeta{Title: txt("Code title")}, Lines: "x := 1"},
		&ast.List{BlockMeta: ast.BlockMeta{Title: txt("List title")}, Variant: "unordered", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("li")}}}},
	}}
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	for _, want := range []string{"WARNING", "mind the gap", "NOTE", "TIP", "IMPORTANT", "CAUTION", "Aside", "side text",
		"Example 1. Sample", "Example 2. Another", "untitled", "To be or not to be", "— Shakespeare, Hamlet", "— Someone",
		"Poem", "line one", "line two", "Open title", "open text", "Para title", "Code title", "List title"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q", want)
		}
	}
	if strings.Contains(text, "Example 3") {
		t.Error("an untitled example was numbered")
	}
}

func TestBoxesNestAndKeepTheirSideEffects(t *testing.T) {
	inner := block("example", "", "", &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "inner "}, &ast.Footnote{Number: 7, Content: txt("the note")}}},
		&ast.Macro{Name: "image", Target: "missing.png", BlockMeta: ast.BlockMeta{Title: txt("Lost")}})
	d := &ast.Document{Blocks: ast.Blocks{block("sidebar", "", "", inner)}}
	b, diags := renderDiag(t, d)
	text := pdftotext(t, b)
	if strings.Count(text, "the note") != 1 {
		t.Errorf("the footnote shows %d times:\n%s", strings.Count(text, "the note"), text)
	}
	n := 0
	for _, dg := range diags {
		if dg.Code == "pdf.image" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("pdf.image diagnostics = %d, want 1", n)
	}
}

func TestABoxTallerThanAPageBreaksAcrossPages(t *testing.T) {
	var ps []ast.Block
	for i := 0; i < 90; i++ {
		ps = append(ps, para(fmt.Sprintf("Paragraph number %d with words to fill the line and a little more besides.", i)))
	}
	d := &ast.Document{Blocks: ast.Blocks{block("sidebar", "", "", ps...), para("after the box")}}
	b, diags := renderDiag(t, d)
	text := pdftotext(t, b)
	if strings.Count(text, "Paragraph number") != 90 || !strings.Contains(text, "after the box") {
		t.Errorf("lost text: %d paragraphs", strings.Count(text, "Paragraph number"))
	}
	for _, dg := range diags {
		if dg.Code == "pdf.overflow" {
			t.Error("the box overflowed")
		}
	}
}

func TestThemeColoursOfBoxesAreChecked(t *testing.T) {
	d, _ := New().CheckTheme(t.Context(), []byte("pdf:\n  block:\n    admonition:\n      kinds:\n        note: {colour: crimson}\n"))
	if len(d) != 1 {
		t.Errorf("diagnostics = %v", d)
	}
}

const roundedTheme = `
pdf:
  block:
    radius: 8pt
    admonition: {radius: 12pt, border-width: 0.5pt, bar-arc: 45}
    example: {border-width: 1pt}
    sidebar: {radius: 4pt, background: "#eeeeee"}
    quote: {border-width: 0.5pt}
    code: {radius: 3pt}
`

func TestRoundedBoxesKeepTheirText(t *testing.T) {
	long := make([]ast.Block, 80) // taller than a page: the box splits with open edges
	for i := range long {
		long[i] = para(fmt.Sprintf("line %d of a long note", i))
	}
	d := &ast.Document{Blocks: ast.Blocks{
		block("admonition", "TIP", "", long...),
		block("admonition", "NOTE", "", para("short note")),
		block("example", "", "Ex", para("example text")),
		block("sidebar", "", "", para("side text")),
		block("quote", "", "", para("quoted text")),
		&ast.BlockNode{Name: "listing", Lines: "x := 1"},
	}}
	text := pdftotext(t, renderDoc(t, d, nil, []byte(roundedTheme)))
	for _, want := range []string{"line 79 of a long note", "short note", "example text", "side text", "quoted text", "x := 1"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestThemeRejectsBarArcOutOfRange(t *testing.T) {
	if _, err := load([]byte("pdf: {block: {admonition: {bar-arc: 60}}}")); err == nil {
		t.Error("bar-arc 60 accepted")
	}
	if _, err := load([]byte("pdf: {block: {admonition: {bar-arc: 45}}}")); err != nil {
		t.Errorf("bar-arc 45 refused: %v", err)
	}
}

func TestAdmonitionIcons(t *testing.T) {
	doc := &ast.Document{Blocks: ast.Blocks{block("admonition", "TIP", "", para("tip text")), block("admonition", "NOTE", "", para("note text"))}}
	plain := rawPDF(t, doc, "")
	if bytes.Contains(plain, []byte("FontAwesome")) {
		t.Fatal("no icon is asked for, and the icon font is in the PDF")
	}
	with := rawPDF(t, doc, "pdf:\n  block:\n    admonition:\n      tip-icon: lightbulb\n")
	if !bytes.Contains(with, []byte("FontAwesome")) {
		t.Error("the tip has no icon")
	}
	for in, want := range map[string]string{"nope-icon: lightbulb": "nope-icon", "tip-icon: no-such-icon": "no-such-icon"} {
		if _, err := load([]byte("pdf:\n  block:\n    admonition:\n        " + in + "\n")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
}
