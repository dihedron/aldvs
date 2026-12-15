package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func noteDoc() *ast.Document {
	long := strings.Repeat("a long note that runs over several lines ", 6)
	return &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{Content: ast.Inlines{
		&ast.Text{Value: "text"}, &ast.Footnote{Number: 1, Content: ast.Inlines{&ast.Text{Value: long}}}}}}}
}

func TestFootnoteIndentMovesTheLaterLines(t *testing.T) {
	flush := renderDoc(t, noteDoc(), map[string]string{"creation-date": "2024-01-02T03:04:05Z"}, nil)
	hung := renderDoc(t, noteDoc(), map[string]string{"creation-date": "2024-01-02T03:04:05Z"}, []byte("pdf:\n  footnote:\n    indent: 14pt\n"))
	if string(flush) == string(hung) {
		t.Error("footnote.indent changed nothing")
	}
	if !strings.Contains(pdftotext(t, hung), "a long note that runs over") {
		t.Error("the note is lost")
	}
}

func TestFootnoteIndentCannotBeNegative(t *testing.T) {
	if _, err := load([]byte("pdf:\n  footnote:\n    indent: -2pt\n")); err == nil {
		t.Error("a negative indent was accepted")
	}
}

func TestBlockFootnoteFollowsOrdinaryIndentByDefault(t *testing.T) {
	blk := &ast.BlockNode{
		Name: "open", Form: "delimited",
		BlockMeta: ast.BlockMeta{ID: "b", Style: "footnote"},
		Blocks:    ast.Blocks{&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "BLOCKNOTE"}}}},
	}
	doc := &ast.Document{Blocks: ast.Blocks{
		&ast.Paragraph{Content: ast.Inlines{
			&ast.Text{Value: "one"},
			&ast.Footnote{Number: 1, Content: ast.Inlines{&ast.Text{Value: "PLAINNOTE"}}},
			&ast.Text{Value: " two"},
			&ast.Footnote{ID: "b", Number: 2},
		}},
		blk,
	}}
	out := pdftotext(t, renderDoc(t, doc, nil, []byte("pdf:\n  footnote:\n    indent: 24pt\n")))
	col := func(needle string) int {
		for _, l := range strings.Split(out, "\n") {
			if i := strings.Index(l, needle); i >= 0 {
				return i
			}
		}
		return -1
	}
	plainCol, blockCol := col("PLAINNOTE"), col("BLOCKNOTE")
	if plainCol < 0 || blockCol < 0 || plainCol != blockCol {
		t.Errorf("ordinary and block footnote columns differ: plain=%d block=%d\n%s", plainCol, blockCol, out)
	}
}
