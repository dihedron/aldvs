package pdf

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
)

func TestChapterTokensAndHiddenOpenerFoot(t *testing.T) {
	src := "= Book\n:doctype: book\n\n== Alpha\n\ntext\n\n<<<\n\nmore\n\n== Beta\n\ntext\n"
	theme := func(first string) []byte {
		return []byte("pdf:\n  footer:\n    first-page: " + first + "\n    recto:\n      center: \"[{chapter-number}|{chapter-title}|{page-number}]\"\n    verso:\n      center: \"[{chapter-number}|{chapter-title}|{page-number}]\"\n")
	}
	doc, _ := parser.Parse(context.Background(), "b.adoc", []byte(src), parser.Options{})
	shown := pdftotext(t, renderDoc(t, doc, nil, theme("show")))
	for _, want := range []string{"[1|Alpha|1]", "[1|Alpha|2]", "[2|Beta|3]"} {
		if !strings.Contains(shown, want) {
			t.Errorf("show: missing %q in %q", want, shown)
		}
	}
	hidden := pdftotext(t, renderDoc(t, doc, nil, theme("hide")))
	if strings.Contains(hidden, "[1|Alpha|1]") || strings.Contains(hidden, "[2|Beta|3]") || !strings.Contains(hidden, "[1|Alpha|2]") {
		t.Errorf("hide: %q", hidden)
	}
	if _, err := load([]byte("pdf:\n  footer:\n    first-page: never\n")); err == nil || !strings.Contains(err.Error(), "first-page") {
		t.Errorf("bad value: %v", err)
	}
}
