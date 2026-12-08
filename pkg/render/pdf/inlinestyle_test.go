package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

const roleRed = "0.75 0.22 0.17 rg"

func word() ast.Inlines { return ast.Inlines{&ast.Text{Value: "word"}} }

func TestRolesOnEveryQuote(t *testing.T) {
	for name, mk := range map[string]func(roles ...string) ast.Inline{
		"strong":    func(r ...string) ast.Inline { return &ast.Strong{Roles: r, Content: word()} },
		"emphasis":  func(r ...string) ast.Inline { return &ast.Emphasis{Roles: r, Content: word()} },
		"monospace": func(r ...string) ast.Inline { return &ast.Monospace{Roles: r, Content: word()} },
	} {
		if bytes.Contains(rawPDF(t, inlineDoc(mk()), ""), []byte(roleRed)) {
			t.Errorf("%s: red without a role", name)
		}
		if !bytes.Contains(rawPDF(t, inlineDoc(mk("red")), ""), []byte(roleRed)) {
			t.Errorf("%s: the role red set no colour", name)
		}
	}
}

func TestLinksAndIconsTakeAttributes(t *testing.T) {
	link := func(attrs map[string]string) *ast.Document {
		return inlineDoc(&ast.Link{Target: "https://x.org", Content: word(), Attributes: attrs})
	}
	if bytes.Contains(rawPDF(t, link(nil), ""), []byte(roleRed)) {
		t.Fatal("a plain link is red")
	}
	for name, attrs := range map[string]map[string]string{
		"role": {"role": "red"}, "colour": {"colour": "red"}, "color": {"color": "red"},
	} {
		if !bytes.Contains(rawPDF(t, link(attrs), ""), []byte(roleRed)) {
			t.Errorf("%s: the link is not red", name)
		}
	}
	if !bytes.Contains(rawPDF(t, link(map[string]string{"color": "#ff0000"}), ""), []byte("1 0 0 rg")) {
		t.Error("a colour in hex is not used")
	}
	x := inlineDoc(&ast.Xref{Target: "a", Ref: "a", Content: word(), Attributes: map[string]string{"color": "red"}})
	if !bytes.Contains(rawPDF(t, x, ""), []byte(roleRed)) {
		t.Error("the reference is not red")
	}
	ic := inlineDoc(&ast.Icon{Name: "heart", Attributes: map[string]string{"color": "red"}})
	if !bytes.Contains(rawPDF(t, ic, ""), []byte(roleRed)) {
		t.Error("the icon is not red")
	}
	_, diags := renderDiagTheme(t, link(map[string]string{"color": "crimson", "font": "comic"}), nil)
	n := 0
	for _, d := range diags {
		if d.Code == "pdf.override" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d warnings for a bad colour and a bad font, want 2: %v", n, diags)
	}
}

func TestBlockRolesGiveBoldAndItalic(t *testing.T) {
	th := "pdf:\n  roles:\n    shout: {bold: true, italic: true}\n"
	para := func(roles ...string) *ast.Document {
		return &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{BlockMeta: ast.BlockMeta{Roles: roles}, Content: word()}}}
	}
	if bytes.Contains(rawPDF(t, para(), th), []byte("BoldItalic")) {
		t.Fatal("bold italic without the role")
	}
	if !bytes.Contains(rawPDF(t, para("shout"), th), []byte("BoldItalic")) {
		t.Error("the role gave the paragraph no bold italic")
	}
	// the look ends with the block
	two := &ast.Document{Blocks: ast.Blocks{para("shout").Blocks[0], para().Blocks[0]}}
	if got := pdftotext(t, rawPDF(t, two, th)); !strings.Contains(got, "word") {
		t.Errorf("text lost: %q", got)
	}
}

func TestUnsetCaptionsDropLabelAndNumber(t *testing.T) {
	tb := tableWith(nil).Blocks[0].(*ast.Table)
	tb.Title = word()
	doc := func(unset ...string) *ast.Document {
		d := &ast.Document{Blocks: ast.Blocks{tb}, Unset: unset}
		return d
	}
	if got := pdftotext(t, renderDoc(t, doc(), nil, nil)); !strings.Contains(got, "Table 1. word") {
		t.Fatalf("the caption: %q", got)
	}
	got := pdftotext(t, renderDoc(t, doc("table-caption"), nil, nil))
	if strings.Contains(got, "Table 1") || !strings.Contains(got, "word") {
		t.Errorf("an unset table-caption: %q", got)
	}
}

func TestSectionAttributesOverrideTheHeadingOnly(t *testing.T) {
	sec := func(attrs map[string]string, roles ...string) *ast.Document {
		s := &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Attributes: attrs, Roles: roles, Title: word()},
			Blocks: ast.Blocks{para("body"), &ast.Section{Level: 2, BlockMeta: ast.BlockMeta{Title: word()}}}}
		return &ast.Document{Blocks: ast.Blocks{s}}
	}
	count := func(d *ast.Document) int { return bytes.Count(rawPDF(t, d, ""), []byte("1 0 0 rg")) }
	if count(sec(nil)) != 0 {
		t.Fatal("red without an override")
	}
	if count(sec(map[string]string{"color": "#ff0000"})) != 1 {
		t.Error("the colour of the section is not on its title alone")
	}
	if !bytes.Contains(rawPDF(t, sec(nil, "red"), ""), []byte(roleRed)) {
		t.Error("the role red does not colour the title")
	}
}

func TestBuiltInLineRolesOnBlocksAndQuotes(t *testing.T) {
	plain := rawPDF(t, &ast.Document{Blocks: ast.Blocks{para("word")}}, "")
	block := &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{BlockMeta: ast.BlockMeta{Roles: []string{"underline"}}, Content: word()}}}
	quote := inlineDoc(&ast.Strong{Roles: []string{"line-through"}, Content: word()})
	bold := rawPDF(t, inlineDoc(&ast.Strong{Content: word()}), "")
	for name, c := range map[string]struct {
		d    *ast.Document
		same []byte
	}{"block": {block, plain}, "strong": {quote, bold}} {
		if bytes.Equal(rawPDF(t, c.d, ""), c.same) {
			t.Errorf("%s: the line role changed nothing", name)
		}
	}
}
