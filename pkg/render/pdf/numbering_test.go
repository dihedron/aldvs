package pdf

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/asciidoc/parser"
)

func sec(level int, title, style string, in ...ast.Block) *ast.Section {
	s := &ast.Section{Level: level, Title: txt(title), Blocks: in}
	s.Style = style
	return s
}

func TestSectionsAreNumberedOnRequest(t *testing.T) {
	blocks := func() ast.Blocks {
		return ast.Blocks{
			sec(1, "Pre", "preface", para("p")),
			sec(1, "First", "", sec(2, "Inner", "", sec(3, "Deep", "", sec(4, "TooDeep", ""))), sec(2, "Second", "")),
			sec(1, "Next", ""),
			sec(1, "Extra", "appendix"),
			sec(1, "More", "appendix"),
		}
	}
	text := func(attrs map[string]string) string {
		bs := blocks()
		if _, on := attrs["sectnums"]; on {
			markNumbered(bs)
		} else if _, on := attrs["numbered"]; on {
			markNumbered(bs)
		}
		return pdftotext(t, renderDoc(t, &ast.Document{Attributes: attrs, Blocks: bs}, nil, nil))
	}
	plain := text(nil)
	if strings.Contains(plain, "1. First") {
		t.Errorf("numbers without a request:\n%s", plain)
	}
	for _, attrs := range []map[string]string{{"sectnums": ""}, {"numbered": ""}} {
		got := text(attrs)
		for _, want := range []string{"1. First", "1.1. Inner", "1.1.1. Deep", "1.2. Second", "2. Next", "Appendix A: Extra", "Appendix B: More"} {
			if !strings.Contains(got, want) {
				t.Errorf("%v: no %q in\n%s", attrs, want, got)
			}
		}
		if strings.Contains(got, "Pre\n") && strings.Contains(got, ". Pre") || strings.Contains(got, "1.1.1.1.") {
			t.Errorf("%v: the preface is numbered or the fourth level is:\n%s", attrs, got)
		}
	}
	if got := text(map[string]string{"sectnums": "", "sectnumlevels": "1"}); strings.Contains(got, "1.1. Inner") {
		t.Errorf("sectnumlevels 1 numbers the second level:\n%s", got)
	}
}

func TestAFloatingTitleHasNoNumberNorContentsLine(t *testing.T) {
	d := &ast.Document{Attributes: map[string]string{"sectnums": "", "toc": ""}, Blocks: ast.Blocks{
		sec(1, "One", ""), sec(1, "Floating", "discrete"), sec(1, "Two", ""),
	}}
	markNumbered(d.Blocks)
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	if strings.Count(text, "Floating") != 1 || !strings.Contains(text, "2. Two") || strings.Contains(text, "Floating . .") {
		t.Errorf("floating title:\n%s", text)
	}
}

// markNumbered is what the parser does where sectnums is set.
func markNumbered(bs ast.Blocks) {
	for _, b := range bs {
		if s, ok := b.(*ast.Section); ok {
			s.Numbered = true
			markNumbered(s.Blocks)
		}
	}
}

func TestNumberingFollowsTheEntriesInTheBody(t *testing.T) {
	src := "= T\n:sectnums:\n\n== One\n\n== Two\n\n:sectnums!:\n\n== Three\n\n:sectnums:\n\n== Four\n"
	doc, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	text := pdftotext(t, renderDoc(t, doc, nil, nil))
	for _, want := range []string{"1. One", "2. Two", "Three", "3. Four"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "3. Three") || strings.Contains(text, ". Three") {
		t.Errorf("Three is numbered:\n%s", text)
	}
}
