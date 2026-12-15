package pdf

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
)

func TestFrontMatterFoliosAreRoman(t *testing.T) {
	src := "= Book\n:doctype: book\n:toc:\n\n[preface]\n== Foreword\n\ntext\n\n== Alpha\n\ntext\n\n== Beta\n\ntext\n"
	doc, _ := parser.Parse(context.Background(), "b.adoc", []byte(src), parser.Options{})
	theme := func(front string) []byte {
		return []byte("pdf:\n  page:\n    numbering:\n      front: " + front + "\n  footer:\n    recto:\n      center: \"<{page-number}>\"\n    verso:\n      center: \"<{page-number}>\"\n")
	}
	got := pdftotext(t, renderDoc(t, doc, nil, theme("roman")))
	// title page (bare), contents, foreword: front matter; Alpha restarts at 1
	for _, want := range []string{"<i>", "<ii>", "<1>", "<2>"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if !strings.Contains(got, "Foreword . . .") && !strings.Contains(got, "Foreword") {
		t.Errorf("no contents: %q", got)
	}
	none := pdftotext(t, renderDoc(t, doc, nil, theme("none")))
	if strings.Contains(none, "<i>") || !strings.Contains(none, "<1>") || !strings.Contains(none, "<>") {
		t.Errorf("none: %q", none)
	}
	plain := pdftotext(t, renderDoc(t, doc, nil, theme("arabic")))
	if strings.Contains(plain, "<i>") || !strings.Contains(plain, "<3>") {
		t.Errorf("arabic goes on: %q", plain)
	}
	if _, err := load([]byte("pdf:\n  page:\n    numbering:\n      front: greek\n")); err == nil || !strings.Contains(err.Error(), "numbering") {
		t.Errorf("bad style: %v", err)
	}
}
