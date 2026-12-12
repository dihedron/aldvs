package pdf

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
)

const longWords = "Internationalization and the extraordinarily straightforward characteristics of typographical justification require hyphenation otherwise paragraphs in a narrow column show incomprehensibly long words such as electroencephalographically."

func hyphenated(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		if strings.HasSuffix(strings.TrimSpace(l), "-") && len(strings.TrimSpace(l)) > 3 {
			return true
		}
	}
	return false
}

func TestWordsAreHyphenatedByTheLanguageOfTheDocument(t *testing.T) {
	doc := func(attrs map[string]string) *ast.Document {
		return &ast.Document{Attributes: attrs, Blocks: ast.Blocks{para(strings.Repeat(longWords+" ", 3))}}
	}
	if text := pdftotext(t, renderDoc(t, doc(nil), nil, nil)); !hyphenated(text) {
		t.Errorf("English text is not hyphenated:\n%s", text)
	}
	if text := pdftotext(t, renderDoc(t, doc(map[string]string{"lang": "en-AU"}), nil, nil)); !hyphenated(text) {
		t.Error("en-AU does not fall back to en")
	}
	if text := pdftotext(t, renderDoc(t, doc(map[string]string{"lang": "de"}), nil, nil)); !hyphenated(text) {
		t.Error("German is not hyphenated")
	}
	off := renderDoc(t, doc(nil), nil, []byte("pdf:\n  text:\n    hyphenate: false\n"))
	if hyphenated(pdftotext(t, off)) {
		t.Error("hyphenation is off in the theme and words are hyphenated")
	}
}

func TestALanguageWithoutPatternsIsReportedAndNotHyphenated(t *testing.T) {
	d := &ast.Document{Attributes: map[string]string{"lang": "zz"}, Blocks: ast.Blocks{para(strings.Repeat(longWords+" ", 3))}}
	b, diags := renderDiag(t, d)
	if hyphenated(pdftotext(t, b)) {
		t.Error("words were hyphenated without patterns")
	}
	found := false
	for _, dg := range diags {
		found = found || dg.Code == "pdf.lang"
	}
	if !found {
		t.Error("no pdf.lang diagnostic")
	}
}

func TestABlockHasItsOwnHyphenationLanguage(t *testing.T) {
	// words that fit a line once hyphenated: compounds so long that no
	// hyphenation fits them are set loose, without hyphens (B-47)
	german := "Die Versicherungsgesellschaften und Schifffahrtsunternehmen verhandeln über Rechtsschutzbedingungen und Haftpflichtversicherungen. "
	mk := func(lang string) *ast.Document {
		p := para(strings.Repeat(german, 6))
		if lang != "" {
			p.Attributes = map[string]string{"lang": lang}
		}
		return &ast.Document{Blocks: ast.Blocks{p}}
	}
	// the document is English: German words are cut by English patterns, which
	// differ from the German ones; a block with lang=de must differ from one without
	en := pdftotext(t, renderDoc(t, mk(""), nil, nil))
	de := pdftotext(t, renderDoc(t, mk("de"), nil, nil))
	if en == de {
		t.Error("the language of the block changed nothing")
	}
	if !hyphenated(de) {
		t.Error("the German block is not hyphenated")
	}
}

// TestCodeIsNotHyphenated checks that a listing and a code span are never
// hyphenated, as TeX never hyphenates typewriter type: a line of code that is
// too long breaks at its spaces, and words get no hyphen that the source does
// not have (B-49: "de-fault" in a comment, "metadata_cache_ex-piration").
func TestCodeIsNotHyphenated(t *testing.T) {
	comment := strings.Repeat("unique per replica default first label of the hostname ", 4)
	spans := "Raise" + strings.Repeat(" `metadata_cache_expiration` and", 12) + " more."
	for name, src := range map[string]string{
		"listing": "= Doc\n\n----\nreplica_id: \"signer\"   # " + comment + "\n----\n",
		"span":    "= Doc\n\n" + spans + "\n",
		"cell":    "= Doc\n\n[cols=\"1,4\"]\n|===\n|Raise `metadata_cache_expiration` above `fresh_token_timeout` |x\n|===\n",
	} {
		doc, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
		out := pdftotext(t, renderDoc(t, doc, nil, nil))
		if strings.Contains(out, "-") {
			t.Errorf("%s: hyphenated:\n%s", name, out)
		}
	}
}
