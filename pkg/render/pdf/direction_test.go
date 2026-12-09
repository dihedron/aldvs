package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

func TestDocumentDirectionFollowsTheLanguageOrTheDirAttribute(t *testing.T) {
	for _, c := range []struct {
		attrs map[string]string
		want  bool
	}{
		{map[string]string{"lang": "ar"}, true},
		{map[string]string{"lang": "fa-IR"}, true},
		{map[string]string{"lang": "he"}, true},
		{map[string]string{"lang": "en"}, false},
		{nil, false},
		{map[string]string{"lang": "ar", "dir": "ltr"}, false},
		{map[string]string{"lang": "en", "dir": "RTL"}, true},
	} {
		if got := documentIsRTL(c.attrs); got != c.want {
			t.Errorf("%v: %v, want %v", c.attrs, got, c.want)
		}
	}
}

func TestMirrorAlignSwapsLeftAndRightOnly(t *testing.T) {
	if mirrorAlign(frontend.HAlignLeft) != frontend.HAlignRight || mirrorAlign(frontend.HAlignRight) != frontend.HAlignLeft ||
		mirrorAlign(frontend.HAlignCenter) != frontend.HAlignCenter || mirrorAlign(frontend.HAlignJustified) != frontend.HAlignJustified {
		t.Error("left and right swap, centre and justified stay")
	}
}

func TestRightToLeftDocumentPutsTheFirstColumnOnTheRight(t *testing.T) {
	tb := &ast.Table{
		Columns: []ast.Column{{Width: 1}, {Width: 1}},
		Body:    []*ast.Row{row("FIRST", "SECOND")},
	}
	order := func(attrs map[string]string) (first, second int) {
		doc := &ast.Document{Attributes: attrs, Blocks: ast.Blocks{tb}}
		out := pdftotext(t, renderDoc(t, doc, nil, nil))
		return strings.Index(out, "FIRST"), strings.Index(out, "SECOND")
	}
	if f, s := order(nil); f > s {
		t.Errorf("left to right: FIRST at %d, SECOND at %d", f, s)
	}
	if f, s := order(map[string]string{"dir": "rtl"}); f < s {
		t.Errorf("right to left: FIRST at %d, SECOND at %d: the first column should be on the right", f, s)
	}
	// a cell over several rows is mirrored with the rest: A (two rows, first column) is on the right of B, and C is under B
	tb.Body = []*ast.Row{{Cells: []*ast.Cell{{Blocks: ast.Blocks{para("AAAA")}, RowSpan: 2}, {Blocks: ast.Blocks{para("BBBB")}}}}, row("CCCC")}
	out := pdftotext(t, renderDoc(t, &ast.Document{Attributes: map[string]string{"dir": "rtl"}, Blocks: ast.Blocks{tb}}, nil, nil))
	col := func(s string) int {
		for _, l := range strings.Split(out, "\n") {
			if i := strings.Index(l, s); i >= 0 {
				return i
			}
		}
		return -1
	}
	if !(col("AAAA") > col("BBBB")) || col("CCCC") != col("BBBB") {
		t.Errorf("AAAA at %d, BBBB at %d, CCCC at %d:\n%s", col("AAAA"), col("BBBB"), col("CCCC"), out)
	}
}

func TestRightToLeftDocumentSetsEveryKindOfBlock(t *testing.T) {
	note := &ast.BlockNode{Name: "open", Form: "delimited", BlockMeta: ast.BlockMeta{ID: "n", Style: "footnote"}, Blocks: ast.Blocks{para("NOTETEXT")}}
	doc := &ast.Document{Attributes: map[string]string{"dir": "rtl"}, Blocks: ast.Blocks{
		para("first"),
		&ast.BlockNode{Name: "admonition", Form: "paragraph", BlockMeta: ast.BlockMeta{Style: "NOTE"}, Blocks: ast.Blocks{para("careful")}},
		&ast.BlockNode{Name: "quote", Form: "delimited", Blocks: ast.Blocks{para("quoted")}},
		&ast.BlockNode{Name: "listing", Form: "delimited", Lines: "code()"},
		stemBlock("latexmath", `a=b`),
		&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "see"}, &ast.Footnote{ID: "n", Number: 1}, &ast.Stem{Notation: "latexmath", Value: `a = b + c`}}},
		note,
	}}
	pdf, diags := renderDocDiag(t, doc)
	for _, d := range diags {
		t.Errorf("unexpected %s: %s", d.Code, d.Message)
	}
	out := pdftotext(t, pdf)
	for _, want := range []string{"first", "careful", "quoted", "code()", "NOTETEXT"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is lost:\n%s", want, out)
		}
	}
}
