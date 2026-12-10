package docx

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func orderedList(style string, opts ...string) *ast.List {
	l := &ast.List{Variant: "ordered", Marker: ".", Options: opts}
	l.Style = style
	for _, w := range []string{"one", "two", "three"} {
		l.Items = append(l.Items, &ast.ListItem{Blocks: ast.Blocks{para(w)}})
	}
	return l
}

func TestOrderedListsKeepTheirStyle(t *testing.T) {
	for style, format := range map[string]string{
		"loweralpha": "lowerLetter", "upperalpha": "upperLetter", "lowerroman": "lowerRoman",
		"upperroman": "upperRoman", "arabic": "decimal",
	} {
		parts, _ := convert(t, &ast.Document{Blocks: ast.Blocks{orderedList(style)}}, nil, "")
		doc, num := parts["word/document.xml"], parts["word/numbering.xml"]
		i := strings.Index(doc, `<w:numId w:val="`)
		if i < 0 {
			t.Fatalf("%s: the items have no numbering", style)
		}
		id := doc[i+len(`<w:numId w:val="`) : i+len(`<w:numId w:val="`)+1]
		j := strings.Index(num, `<w:num w:numId="`+id+`"><w:abstractNumId w:val="`)
		abs := num[j+len(`<w:num w:numId="`+id+`"><w:abstractNumId w:val="`):][:1]
		k := strings.Index(num, `<w:abstractNum w:abstractNumId="`+abs+`"`)
		if lvl := num[k:]; !strings.Contains(lvl[:strings.Index(lvl, "</w:lvl>")], `<w:numFmt w:val="`+format+`"/>`) {
			t.Errorf("%s: the first level is not %s", style, format)
		}
	}
}

func TestGreekAndCountdownListsAreWrittenOut(t *testing.T) {
	parts, _ := convert(t, &ast.Document{Blocks: ast.Blocks{orderedList("lowergreek"), orderedList("", "reversed")}}, nil, "")
	doc := parts["word/document.xml"]
	for _, want := range []string{"α.", "β.", "γ.", "3.", "2.", "1."} {
		if !strings.Contains(doc, `>`+want+`</w:t>`) {
			t.Errorf("the marker %q is missing", want)
		}
	}
	if strings.Contains(doc, "<w:numPr>") {
		t.Error("a list that is written out is also numbered by Word")
	}
}

func TestTextIsJustifiedAndHyphenatedLikeThePDF(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{para("some text")}}
	p, _ := convert(t, d, nil, "")
	if !strings.Contains(p["word/document.xml"], `<w:jc w:val="both"/>`) || !strings.Contains(p["word/settings.xml"], "<w:autoHyphenation/>") {
		t.Error("the default look is not justified and hyphenated")
	}
	p, err := convertThemed(t, d, "docx:\n  text: {align: left, hyphenate: false}\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p["word/document.xml"], `<w:jc `) || strings.Contains(p["word/settings.xml"], "autoHyphenation") {
		t.Error("the theme asks for ragged text with no hyphens")
	}
}
