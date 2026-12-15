package pdf

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
)

const chapterDoc = `= Book
:doctype: book

== One

.First
|===
|a
|===

.Second
|===
|b
|===

== Two

.Third
|===
|c
|===
`

func chapterText(t *testing.T, theme string) string {
	t.Helper()
	doc, _ := parser.Parse(context.Background(), "b.adoc", []byte(chapterDoc), parser.Options{})
	return pdftotext(t, renderDoc(t, doc, nil, []byte(theme)))
}

func TestCaptionsCountPerChapter(t *testing.T) {
	got := chapterText(t, "pdf:\n  block:\n    image:\n      caption:\n        numbering: chapter\n        separator: \"-\"\n")
	for _, want := range []string{"Table 1-1. First", "Table 1-2. Second", "Table 2-1. Third"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	got = chapterText(t, "")
	if !strings.Contains(got, "Table 3. Third") {
		t.Errorf("document numbering lost: %q", got)
	}
	if _, err := load([]byte("pdf:\n  block:\n    image:\n      caption:\n        numbering: page\n")); err == nil || !strings.Contains(err.Error(), "numbering") {
		t.Errorf("bad numbering: %v", err)
	}
}
