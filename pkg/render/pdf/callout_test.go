package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func TestCalloutMarksAreFoundAtTheEndOfLines(t *testing.T) {
	got := markCallouts("a = 1 # <1>\nb = 2 // <2> <3>\nc <4> d\nx -- <10>")
	want := " \uE001"
	if !strings.Contains(got, "a = 1"+want+"\n") {
		t.Errorf("the comment mark stays: %q", got)
	}
	if !strings.Contains(got, "b = 2 \uE002\uE003\n") {
		t.Errorf("two callouts: %q", got)
	}
	if !strings.Contains(got, "c <4> d") {
		t.Errorf("a mark in the middle of a line is code: %q", got)
	}
	if !strings.HasSuffix(got, "x \uE00A") {
		t.Errorf("two digits: %q", got)
	}
}

func TestCalloutsAreDiscsInTheCodeAndTheList(t *testing.T) {
	code := &ast.BlockNode{Name: "listing", Style: "source", Lines: "x = 1 # <1>\n"}
	code.Attributes = map[string]string{"language": "python"}
	list := &ast.List{Variant: "callout", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("what x is")}}}}
	out := pdftotext(t, renderDoc(t, &ast.Document{Blocks: ast.Blocks{code, list}}, nil, nil))
	if strings.Contains(out, "<1>") {
		t.Errorf("a callout is still written <1>:\n%s", out)
	}
	if !strings.Contains(out, "what x is") {
		t.Errorf("the callout list is lost:\n%s", out)
	}
}
