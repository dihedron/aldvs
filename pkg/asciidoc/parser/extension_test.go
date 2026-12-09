package parser

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func codes(ds []Diagnostic) string {
	var c []string
	for _, d := range ds {
		c = append(c, d.Code)
	}
	return strings.Join(c, ",")
}

func TestExtensionMacroIsReadUnlessStrict(t *testing.T) {
	src := "= T\n\nindex::[]\n"
	doc, ds := parse(t, src, Options{})
	m, ok := doc.Blocks[0].(*ast.Macro)
	if !ok || m.Name != "index" || !m.Extension || len(ds) != 0 {
		t.Fatalf("an extension is a macro marked as such: %#v %v", doc.Blocks, ds)
	}
	if doc, _ := parse(t, "image::a.png[]\n", Options{Strict: true}); doc.Blocks[0].(*ast.Macro).Extension {
		t.Error("a core macro is not an extension")
	}
	_, ds = parse(t, src, Options{Strict: true})
	if codes(ds) != "extension.forbidden" || !ds[0].Fatal() || ds[0].Span.Start.Line != 3 {
		t.Errorf("a strict run refuses it at its line: %v", ds)
	}
}

func TestUnknownBlockMacroIsAParagraph(t *testing.T) {
	for _, o := range []Options{{}, {Strict: true}} {
		doc, ds := parse(t, "nothing::[]\n", o)
		if _, ok := doc.Blocks[0].(*ast.Paragraph); !ok || len(ds) != 0 {
			t.Errorf("an unknown name is text, as in AsciiDoc: %#v %v", doc.Blocks, ds)
		}
	}
}

func TestMinimumVersionStopsAnOlderAldvs(t *testing.T) {
	for _, c := range []struct{ need, have, want string }{
		{"0.4.0", "0.3.0", "version.too-old"},
		{"0.4.0", "0.4.0", ""},
		{"0.4.0", "", ""}, // no version to compare with
		{"zz", "0.4.0", "version.invalid"},
		{"zz", "", "version.invalid"},
	} {
		doc, ds := parse(t, "= T\n:aldvs-min-version: "+c.need+"\n\ntext\n", Options{Version: c.have})
		if codes(ds) != c.want {
			t.Errorf("need %q have %q: %q, want %q", c.need, c.have, codes(ds), c.want)
		}
		if c.want != "" && (len(doc.Blocks) != 0 || !ds[0].Fatal()) {
			t.Errorf("need %q have %q: the body is read, or the error is not fatal", c.need, c.have)
		}
	}
}

func TestExtensionNewerThanTheDeclaredMinimumIsReported(t *testing.T) {
	_, ds := parse(t, "= T\n:aldvs-min-version: 0.3.0\n\nindex::[]\n", Options{})
	if codes(ds) != "extension.min-version" || ds[0].Fatal() {
		t.Errorf("a warning, not an error: %v", ds)
	}
	if _, ds = parse(t, "= T\n\nindex::[]\n", Options{}); len(ds) != 0 {
		t.Errorf("no declared minimum, no warning: %v", ds)
	}
}

func TestFootnoteBlockIsAnExtension(t *testing.T) {
	src := "a.footnote:n[]\n\n[footnote#n]\n--\ntext\n--\n"
	doc, ds := parse(t, src, Options{})
	b, ok := doc.Blocks[1].(*ast.BlockNode)
	if !ok || b.Style != "footnote" || b.ID != "n" || len(ds) != 0 {
		t.Fatalf("an open block with the style: %#v %v", doc.Blocks, ds)
	}
	if _, ds = parse(t, src, Options{Strict: true}); codes(ds) != "extension.forbidden" || ds[0].Span.Start.Line != 4 {
		t.Errorf("a strict run refuses it at the line of the block: %v", ds)
	}
	if _, ds = parse(t, "[footnote]\n--\ntext\n--\n", Options{}); codes(ds) != "footnote.id" {
		t.Errorf("a note with no id is told: %v", ds)
	}
	if _, ds = parse(t, "= T\n:aldvs-min-version: 0.4.0\n\n[footnote#n]\n--\ntext\n--\n", Options{}); codes(ds) != "extension.min-version" {
		t.Errorf("an older declared version is told: %v", ds)
	}
}
