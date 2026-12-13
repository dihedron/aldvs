package parser

import (
	"context"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestAUD03ParserPanics(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"attr expanded url", ":x: https\n\n{x}://a.b\n"},
		{"csv attr expanded email", ":u: aaaa\n\n,===\n{u}@b.co\n,===\n"},
		{"csv attr expanded footnote", ":x: footnote\n\n,===\n{x}:[hi]\n,===\n"},
		{"full-row rowspan 3", "|===\n.3+|a\n|b\n|===\n"},
		{"two-col full-row rowspan 3", "[cols=\"1,1\"]\n|===\n2.3+|a\n|b\n|c\n|===\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, diags := Parse(context.Background(), "t.adoc", []byte(tc.src), Options{})
			for _, d := range diags {
				if d.Code == "parser.panic" {
					t.Fatalf("unexpected panic diagnostic: %+v", d)
				}
			}
			if doc == nil || len(doc.Blocks) == 0 {
				t.Fatalf("expected blocks, got %#v", doc)
			}
			if tc.name == "full-row rowspan 3" {
				tbl, ok := doc.Blocks[0].(*ast.Table)
				if !ok || len(tbl.Body) != 4 {
					t.Fatalf("expected 4 body rows for rowspan 3 + b, got %#v", doc.Blocks[0])
				}
			}
		})
	}
}
