package resolve

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render/common"
)

const styled = `= Book
:doctype: book
:sectnums:
%s

== First

See <<fig>>, <<tab>>, <<ex>>, <<sec>>, <<app>>, <<plain>> and <<fig,own text>>.

.A figure with no id
image::z.png[]

[[fig]]
.A figure
image::a.png[]

[[tab]]
.A table
|===
|a
|===

[[ex]]
.An example
====
x
====

[[plain]]
.Untitled by number
image::b.png[]

[[sec]]
=== A section

x

[appendix]
[[app]]
== An appendix

x
`

func styledXrefs(t *testing.T, attr string) []string {
	t.Helper()
	doc, _ := resolved(t, strings.Replace(styled, "%s", attr, 1))
	label := func(key string) string {
		return map[string]string{"caption.figure": "Figure", "caption.table": "Table", "caption.example": "Example", "caption.appendix": "Appendix", "signifier.chapter": "Chapter", "reference.section": "Section"}[key]
	}
	styledMap := StyleXrefs(doc, common.NumberSections(doc, "Appendix"), label)
	var out []string
	for _, x := range xrefs(doc) {
		if s, ok := styledMap[x]; ok {
			out = append(out, s)
		} else {
			out = append(out, ast.PlainText(x.Content))
		}
	}
	return out
}

func TestXrefStyleShortAndFull(t *testing.T) {
	for name, tc := range map[string]struct {
		attr string
		want []string
	}{
		"basic": {":xrefstyle: basic", []string{"A figure", "A table", "An example", "A section", "An appendix", "Untitled by number", "own text"}},
		"none":  {"", []string{"A figure", "A table", "An example", "A section", "An appendix", "Untitled by number", "own text"}},
		"short": {":xrefstyle: short", []string{"Figure 2", "Table 1", "Example 1", "Section 1.1", "Appendix A", "Figure 3", "own text"}},
		"full": {":xrefstyle: full", []string{"Figure 2, A figure", "Table 1, A table", "Example 1, An example",
			"Section 1.1, “A section”", "Appendix A, “An appendix”", "Figure 3, Untitled by number", "own text"}},
	} {
		t.Run(name, func(t *testing.T) {
			got := styledXrefs(t, tc.attr)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestXrefStyleChapterAndReftext(t *testing.T) {
	doc, _ := resolved(t, "= Book\n:doctype: book\n:sectnums:\n:xrefstyle: short\n:chapter-refsig: Capitolo\n\n== One\n\nSee <<two>> and <<fig>>.\n\n[[two]]\n== Two\n\nx\n\n[[fig,Fig. A]]\n.Caption\nimage::a.png[]\n")
	styledMap := StyleXrefs(doc, common.NumberSections(doc, "Appendix"), func(string) string { return "Figure" })
	var got []string
	for _, x := range xrefs(doc) {
		if s, ok := styledMap[x]; ok {
			got = append(got, s)
		} else {
			got = append(got, ast.PlainText(x.Content))
		}
	}
	if strings.Join(got, "|") != "Capitolo 2|Fig. A" {
		t.Errorf("got %q: a chapter takes chapter-refsig, an explicit reftext wins", got)
	}
}

func TestXrefStyleUnnumberedAndUnset(t *testing.T) {
	doc, _ := resolved(t, "= T\n:xrefstyle: short\n:figure-caption!:\n\n== One\n\nSee <<One>> and <<fig>>.\n\n[[fig]]\n.A figure\nimage::a.png[]\n")
	styledMap := StyleXrefs(doc, common.NumberSections(doc, "Appendix"), func(string) string { return "Figure" })
	var got []string
	for _, x := range xrefs(doc) {
		if s, ok := styledMap[x]; ok {
			got = append(got, s)
		} else {
			got = append(got, ast.PlainText(x.Content))
		}
	}
	// no sectnums: the title; no figure label: the caption
	if strings.Join(got, "|") != "One|A figure" {
		t.Errorf("got %q", got)
	}
}
