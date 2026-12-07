package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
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
		return pdftotext(t, renderDoc(t, &ast.Document{Attributes: attrs, Blocks: blocks()}, nil, nil))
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
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	if strings.Count(text, "Floating") != 1 || !strings.Contains(text, "2. Two") || strings.Contains(text, "Floating . .") {
		t.Errorf("floating title:\n%s", text)
	}
}
