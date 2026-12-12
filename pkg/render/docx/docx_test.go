package docx

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/xml"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/render"
)

func txt(s string) ast.Inlines { return ast.Inlines{&ast.Text{Value: s}} }
func para(s string) *ast.Paragraph {
	return &ast.Paragraph{Content: txt(s)}
}

// convert renders a document and returns the parts of the package, by name,
// and the diagnostics.
func convert(t *testing.T, d *ast.Document, opts map[string]string, assets string) (map[string]string, []render.Diagnostic) {
	t.Helper()
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: d, Options: opts}, h); err != nil {
		t.Fatal(err)
	}
	return unzip(t, filepath.Join(dest, "document.docx")), h.Diagnostics()
}

func unzip(t *testing.T, file string) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

func wellFormed(t *testing.T, name, s string) {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(s))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return
		} else if err != nil {
			t.Errorf("%s is not well-formed: %v", name, err)
			return
		}
	}
}

func ids(rx, s string) []string {
	var out []string
	for _, m := range regexp.MustCompile(rx).FindAllStringSubmatch(s, -1) {
		out = append(out, m[1])
	}
	return out
}

func set(in []string) map[string]bool {
	m := map[string]bool{}
	for _, s := range in {
		m[s] = true
	}
	return m
}

// check is what makes a package open in Word: the parts are XML, the parts
// that are named exist, and everything the document refers to (a style, a
// list, a footnote, a picture, a bookmark) is defined.
func check(t *testing.T, p map[string]string) {
	t.Helper()
	for name, s := range p {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			wellFormed(t, name, s)
		}
	}
	for _, want := range []string{"[Content_Types].xml", "_rels/.rels", "word/document.xml", "word/styles.xml", "word/numbering.xml", "word/footnotes.xml", "word/settings.xml"} {
		if _, ok := p[want]; !ok {
			t.Errorf("the package has no %s", want)
		}
	}
	types := p["[Content_Types].xml"]
	for _, part := range ids(`PartName="/([^"]+)"`, types) {
		if _, ok := p[part]; !ok {
			t.Errorf("[Content_Types].xml names %s, which is not there", part)
		}
	}
	for name := range p {
		if ext := strings.TrimPrefix(path.Ext(name), "."); ext != "xml" && ext != "rels" && !strings.Contains(types, `Extension="`+ext+`"`) {
			t.Errorf("%s has no content type", name)
		}
	}
	for name, s := range p {
		if !strings.HasSuffix(name, ".rels") || name == "_rels/.rels" {
			continue
		}
		base := path.Dir(path.Dir(name))
		for _, m := range regexp.MustCompile(`Target="([^"]+)"(?: TargetMode="External")?`).FindAllStringSubmatch(s, -1) {
			if strings.Contains(m[0], "External") {
				continue
			}
			if _, ok := p[path.Join(base, m[1])]; !ok {
				t.Errorf("%s points at %s, which is not there", name, m[1])
			}
		}
	}
	for _, c := range []struct{ part, rels string }{{"word/document.xml", "word/_rels/document.xml.rels"}, {"word/footnotes.xml", "word/_rels/footnotes.xml.rels"}, {"word/fontTable.xml", "word/_rels/fontTable.xml.rels"}} {
		have := set(ids(`Id="([^"]+)"`, p[c.rels]))
		for _, id := range ids(`r:(?:id|embed)="([^"]+)"`, p[c.part]) {
			if !have[id] {
				t.Errorf("%s uses the relationship %s, which %s lacks", c.part, id, c.rels)
			}
		}
	}
	styles := set(ids(`w:styleId="([^"]+)"`, p["word/styles.xml"]))
	nums := set(ids(`<w:num w:numId="(\d+)"`, p["word/numbering.xml"]))
	for _, part := range []string{"word/document.xml", "word/footnotes.xml", "word/header1.xml", "word/footer1.xml"} {
		s := p[part]
		for _, id := range ids(`<w:(?:pStyle|rStyle|tblStyle) w:val="([^"]+)"`, s) {
			if !styles[id] {
				t.Errorf("%s uses the style %s, which is not defined", part, id)
			}
		}
		for _, id := range ids(`<w:numId w:val="(\d+)"`, s) {
			if !nums[id] {
				t.Errorf("%s uses the list %s, which is not defined", part, id)
			}
		}
		if b, s2, e := strings.Count(s, `fldCharType="begin"`), strings.Count(s, `fldCharType="separate"`), strings.Count(s, `fldCharType="end"`); s2 > b || b != e {
			t.Errorf("%s: %d field starts, %d separators, %d ends", part, b, s2, e)
		}
	}
	doc := p["word/document.xml"]
	refs := ids(`<w:footnoteReference w:id="(\d+)"`, doc)
	defined := set(ids(`<w:footnote w:id="(\d+)"`, p["word/footnotes.xml"]))
	for _, id := range refs {
		if !defined[id] {
			t.Errorf("the footnote %s is referred to and not defined", id)
		}
	}
	if len(refs) != len(set(refs)) {
		t.Errorf("a footnote is referred to twice: %v", refs)
	}
	names := ids(`<w:bookmarkStart w:id="\d+" w:name="([^"]+)"`, doc+p["word/footnotes.xml"])
	if len(names) != len(set(names)) {
		t.Errorf("two bookmarks have the same name: %v", names)
	}
	for _, n := range names {
		if len([]rune(n)) > 40 {
			t.Errorf("the bookmark %q is longer than 40 characters", n)
		}
	}
	bm := ids(`<w:bookmarkStart w:id="(\d+)"`, doc+p["word/footnotes.xml"])
	if len(bm) != len(set(bm)) {
		t.Errorf("two bookmarks have the same id")
	}
	have := set(names)
	for _, a := range ids(`w:anchor="([^"]+)"`, doc) {
		if !have[a] {
			t.Errorf("a link goes to %s, which is no bookmark", a)
		}
	}
	pics := ids(`<wp:docPr id="(\d+)"`, doc+p["word/footnotes.xml"])
	if len(pics) != len(set(pics)) {
		t.Errorf("two pictures have the same id: %v", pics)
	}
}

func TestShowcasesMakeAConsistentPackage(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "example")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Skip("no showcases here")
	}
	defer func() { _ = root.Close() }()
	for _, name := range []string{"book.adoc", "article.adoc", "article-rtl.adoc"} {
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			doc, _ := parser.Parse(context.Background(), name, src, parser.Options{Root: root})
			resolve.Document(doc)
			p, diags := convert(t, doc, nil, dir)
			check(t, p)
			for _, d := range diags {
				if d.Severity >= render.SeverityWarning {
					t.Errorf("%s: %s", d.Code, d.Message)
				}
			}
			if !strings.Contains(p["word/document.xml"], "<w:t") {
				t.Error("no text")
			}
		})
	}
}

func adoc(t *testing.T, src string) *ast.Document {
	t.Helper()
	doc, diags := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	for _, d := range diags {
		t.Logf("parse: %s %s", d.Code, d.Message)
	}
	resolve.Document(doc)
	return doc
}

func TestHeadingsParagraphsAndMarks(t *testing.T) {
	p, diags := convert(t, adoc(t, `= Title
Jane Doe
:sectnums:

== First

Some *strong*, _emphasis_, `+"`code`"+`, #marked#, H~2~O and x^2^, a https://example.com[link] and a footnote.footnote:[Text of it.]

[discrete]
=== Not numbered

end
`), nil, "")
	check(t, p)
	if len(diags) != 0 {
		t.Errorf("diagnostics: %v", diags)
	}
	d := p["word/document.xml"]
	for _, want := range []string{`<w:pStyle w:val="Title"/>`, `<w:pStyle w:val="Heading1"/>`, "1. </w:t>", `<w:pStyle w:val="Discrete"/>`, "<w:b/>", "<w:i/>",
		`w:val="Code"`, `w:highlight`, `w:val="subscript"`, `w:val="superscript"`, `TargetMode`} {
		if want == "TargetMode" {
			if !strings.Contains(p["word/_rels/document.xml.rels"], want) {
				t.Error("the link is not an external relationship")
			}
			continue
		}
		if !strings.Contains(d, want) {
			t.Errorf("document.xml lacks %s", want)
		}
	}
	if !strings.Contains(p["word/footnotes.xml"], "Text of it.") {
		t.Error("the footnote has no text")
	}
	if !strings.Contains(p["docProps/core.xml"], "<dc:title>Title</dc:title>") {
		t.Error("the title is not in the properties")
	}
}

func TestListsRestartAndNest(t *testing.T) {
	p, _ := convert(t, adoc(t, `. one
. two
** a bullet

. again

[start=4]
. four

* x
- [x] done
`), nil, "")
	check(t, p)
	n := p["word/numbering.xml"]
	if got := strings.Count(n, "<w:num "); got < 3 {
		t.Errorf("%d lists: every list is its own w:num", got)
	}
	if !strings.Contains(n, `<w:startOverride w:val="4"/>`) {
		t.Error("the start attribute is lost")
	}
}

func TestTablesMergeCellsAndRepeatHeaders(t *testing.T) {
	p, _ := convert(t, adoc(t, `.A table
[cols="1,2,1",options="header"]
|===
|H1 |H2 |H3

.2+|tall |b |c
|d |e
2+|wide |f
|===
`), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	for _, want := range []string{`<w:tblHeader/>`, `<w:vMerge w:val="restart"/>`, `<w:vMerge/>`, `<w:gridSpan w:val="2"/>`, ` SEQ Table `} {
		if !strings.Contains(d, want) {
			t.Errorf("no %s", want)
		}
	}
	// every row fills the three columns of the grid
	for _, row := range regexp.MustCompile(`(?s)<w:tr>.*?</w:tr>`).FindAllString(d, -1) {
		cols := 0
		for _, tc := range regexp.MustCompile(`(?s)<w:tc>.*?</w:tc>`).FindAllString(row, -1) {
			cols++
			if m := regexp.MustCompile(`gridSpan w:val="(\d)"`).FindStringSubmatch(tc); m != nil {
				cols += int(m[1][0]-'0') - 1
			}
		}
		if cols != 3 {
			t.Errorf("a row fills %d columns: %s", cols, row)
		}
	}
}

func TestFootnotesThatAreReferredToTwiceAndOfBlocks(t *testing.T) {
	p, diags := convert(t, adoc(t, `Text.footnote:one[First.] Again.footnote:one[] And a block.footnote:blk[]

[footnote#blk]
--
A paragraph.

* and a list
--
`), nil, "")
	check(t, p)
	for _, d := range diags {
		if d.Severity >= render.SeverityWarning {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	if !strings.Contains(p["word/document.xml"], " NOTEREF ") {
		t.Error("the second reference is not a cross-reference")
	}
	f := p["word/footnotes.xml"]
	if !strings.Contains(f, "A paragraph.") || !strings.Contains(f, "and a list") {
		t.Errorf("the blocks of the footnote are not in it:\n%s", f)
	}
	if strings.Count(f, "<w:footnoteRef/>") != 2 {
		t.Error("each footnote starts with its mark")
	}
}

func TestContentsListsAndIndexAreFields(t *testing.T) {
	p, _ := convert(t, adoc(t, `= T
:toc:

== One

.Fig
image::a.png[]

.Tab
|===
|x
|===

Text ((visible)) and (((hidden,sub))).

lof::[]

lot::[]

[index]
== Index
`), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	for _, want := range []string{` TOC \o "1-2" \h \z \u `, ` TOC \h \z \c "Figure" `, ` TOC \h \z \c "Table" `, ` INDEX `, ` XE "hidden:sub" `, ` XE "visible" `} {
		if !strings.Contains(d, esc(want)) && !strings.Contains(d, want) {
			t.Errorf("no field %q", want)
		}
	}
	if !strings.Contains(p["word/settings.xml"], "updateFields") {
		t.Error("Word is not asked to update the fields")
	}
}

func TestPageBreakOddStartsASection(t *testing.T) {
	p, _ := convert(t, adoc(t, "One.\n\npagebreak-odd::[]\n\nTwo.\n"), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	if strings.Count(d, "<w:sectPr>") != 2 || !strings.Contains(d, `<w:type w:val="oddPage"/>`) {
		t.Errorf("the second section does not start on an odd page:\n%s", d)
	}
}

func TestRightToLeftDocument(t *testing.T) {
	p, _ := convert(t, adoc(t, ":lang: ar\n\nمرحبا\n\n|===\n|a |b\n|===\n"), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	for _, want := range []string{"<w:bidi/>", "<w:rtl/>", "<w:bidiVisual/>"} {
		if !strings.Contains(d, want) {
			t.Errorf("no %s", want)
		}
	}
}

func TestFormulasAreOfficeMath(t *testing.T) {
	p, diags := convert(t, adoc(t, `:stem: latexmath

Inline stem:[\frac{a}{b} + \sqrt{x}].

[stem]
++++
\sum_{i=1}^n \left(a_i^2\right) = \begin{pmatrix}a&b\\c&d\end{pmatrix}
++++
`), nil, "")
	check(t, p)
	for _, d := range diags {
		if d.Severity >= render.SeverityWarning {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	d := p["word/document.xml"]
	for _, want := range []string{"<m:oMathPara>", "<m:f>", "<m:rad>", "<m:nary>", "<m:d>", "<m:m>", "<m:sSubSup>"} {
		if !strings.Contains(d, want) {
			t.Errorf("no %s", want)
		}
	}
}

func TestEquationNumbersAndReferences(t *testing.T) {
	p, _ := convert(t, adoc(t, ":stem: latexmath\n:eqnums:\n\nSee <<e1>>.\n\n[[e1]]\n[stem]\n++++\na=b\n++++\n"), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	if !strings.Contains(d, "(1)") {
		t.Error("the equation has no number")
	}
	p, _ = convert(t, adoc(t, ":stem: latexmath\n\nSee stem:[\\eqref{t}].\n\n[[t]]\n[stem]\n++++\na=b \\tag{3a}\n++++\n"), nil, "")
	if d := p["word/document.xml"]; strings.Count(d, "(3a)") != 2 || !strings.Contains(d, `w:anchor=`) {
		t.Error("the tag is not the label of the equation and of its reference")
	}
}

func TestFormulaThatCannotBeReadIsShownAsWritten(t *testing.T) {
	_, diags := convert(t, adoc(t, ":stem: latexmath\n\nBad stem:[\\frac{1}{].\n"), nil, "")
	n := 0
	for _, d := range diags {
		if d.Code == "docx.math" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d docx.math diagnostics: %v", n, diags)
	}
}

func TestImagesAreEmbeddedOnceAndMissingOnesWarn(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x02\x00\x00\x00\x01\x08\x06\x00\x00\x00\x7f\xa1\x18\x1c\x00\x00\x00\x00IEND\xaeB`\x82")
	_ = png
	if err := os.WriteFile(filepath.Join(dir, "bad.png"), []byte("not a picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, diags := convert(t, adoc(t, "image::bad.png[]\n\nimage::missing.png[]\n\nimage::d.svg[]\n"), nil, dir)
	n := 0
	for _, d := range diags {
		if d.Code == "docx.image" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("%d docx.image diagnostics, want 3: %v", n, diags)
	}
}

func TestOutputIsTheSameEveryTime(t *testing.T) {
	src := "= T\n\n== A\n\ntext footnote:[n]\n"
	run := func() string {
		dest := t.TempDir()
		h, _ := render.NewDirHost(dest, "")
		defer func() { _ = h.Close() }()
		if err := render.Run(context.Background(), New(), render.Request{Document: adoc(t, src), Options: map[string]string{"creation-date": "2026-01-02T03:04:05Z"}}, h); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(dest, "document.docx"))
		return string(b)
	}
	if !bytes.Equal([]byte(run()), []byte(run())) {
		t.Error("two runs differ")
	}
}

func TestOptions(t *testing.T) {
	r := New()
	info, _ := r.Info(context.Background())
	if info.Name != "docx" || info.Extensions[0] != ".docx" {
		t.Errorf("%+v", info)
	}
	h, _ := render.NewDirHost(t.TempDir(), "")
	defer func() { _ = h.Close() }()
	for _, o := range []map[string]string{{"page-size": "B5"}, {"creation-date": "yesterday"}} {
		if err := r.Render(context.Background(), render.Request{Document: &ast.Document{}, Options: o}, h); err == nil {
			t.Errorf("accepted %v", o)
		}
	}
	if err := r.Render(context.Background(), render.Request{}, h); err == nil {
		t.Error("accepted no document")
	}
	p, _ := convert(t, &ast.Document{Blocks: ast.Blocks{para("x")}}, map[string]string{"page-size": "Letter"}, "")
	if !strings.Contains(p["word/document.xml"], `w:w="12240" w:h="15840"`) {
		t.Error("the page is not Letter")
	}
}

func TestBlocksOfAllKinds(t *testing.T) {
	p, diags := convert(t, adoc(t, `NOTE: A note.

TIP: With a *tip*.

____
Quoted.
____
[quote, Someone, A Book]
____
Said.
____

[verse]
____
Line one
Line two
____

.Sidebar title
****
Inside.
****

.Example title
====
In example.
====

----
listing	with tab
  and indent
----

'''

<<<

term:: description
  continued

kbd:[Ctrl+C] and btn:[OK] and menu:File[Open]

[%hardbreaks]
a
b
`), nil, "")
	check(t, p)
	for _, d := range diags {
		if d.Severity >= render.SeverityWarning {
			t.Errorf("%s: %s", d.Code, d.Message)
		}
	}
	d := p["word/document.xml"]
	for _, want := range []string{"Note: ", "Tip: ", `w:val="Quote"`, `w:val="QuoteAttribution"`, `w:val="Verse"`, `w:val="Listing"`, `w:val="ThematicBreak"`,
		`w:type="page"`, `w:val="DescriptionTerm"`, ` SEQ Example `, "<w:tab/>"} {
		if !strings.Contains(d, want) {
			t.Errorf("no %s", want)
		}
	}
}

func TestEscapesWhatXMLReserves(t *testing.T) {
	p, _ := convert(t, &ast.Document{Blocks: ast.Blocks{para("a < b & c > \"d\" \x00 \x0b end")}}, nil, "")
	check(t, p)
	if !strings.Contains(p["word/document.xml"], "a &lt; b &amp; c &gt; &quot;d&quot;") {
		t.Error("not escaped")
	}
}

func TestBookmarkNames(t *testing.T) {
	cases := map[string]string{"intro": "intro", "1st": "_1st", "a b-c": "a_b_c", "": "_", strings.Repeat("x", 50): strings.Repeat("x", 40)}
	for in, want := range cases {
		if got := bmName(in); got != want {
			t.Errorf("bmName(%q) = %q, want %q", in, got, want)
		}
	}
	d := &doc{bmByID: map[string]string{}, bmUsed: map[string]bool{}}
	a, b := d.bookmarkOf("a-b"), d.bookmarkOf("a_b")
	if a == b {
		t.Errorf("two ids, one bookmark: %q", a)
	}
}

// TestMathLimitsAreWrappedOnce: an m:e holds the base of a limit once; an m:e
// inside an m:e is not Office Math and Word refuses the file.
func TestMathLimitsAreWrappedOnce(t *testing.T) {
	for _, src := range []string{
		`<math><mover><mi>x</mi><mi>y</mi></mover></math>`,
		`<math><munder><mi>x</mi><mi>y</mi></munder></math>`,
		`<math><munderover><mi>x</mi><mi>a</mi><mi>b</mi></munderover></math>`,
	} {
		got, err := omml(src, "Cambria Math")
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if strings.Contains(got, "<m:e><m:e>") {
			t.Errorf("%s: an m:e inside an m:e: %s", src, got)
		}
	}
}

func TestMathMLToOfficeMath(t *testing.T) {
	cases := map[string][]string{
		`<math><mfrac><mi>a</mi><mi>b</mi></mfrac></math>`:                                                 {"<m:f>", "<m:num>", "<m:den>"},
		`<math><msubsup><mi>x</mi><mn>1</mn><mn>2</mn></msubsup></math>`:                                   {"<m:sSubSup>"},
		`<math><mmultiscripts><mi>C</mi><mprescripts/><none/><mn>14</mn></mmultiscripts></math>`:           {"<m:sPre><m:sub></m:sub><m:sup><m:r>"},
		`<math><mroot><mi>x</mi><mn>3</mn></mroot></math>`:                                                 {"<m:rad>", "<m:deg>"},
		`<math><mover><mi>x</mi><mo>^</mo></mover></math>`:                                                 {"<m:acc>"},
		`<math><mover><mi>x</mi><mi>y</mi></mover></math>`:                                                 {"<m:limUpp>"},
		`<math><munder><mi>x</mi><mi>y</mi></munder></math>`:                                               {"<m:limLow>"},
		`<math><mrow><mo>(</mo><mi>a</mi><mo>)</mo><mo>+</mo><mo>(</mo><mi>b</mi><mo>)</mo></mrow></math>`: {"<m:r>"},
		`<math><mrow><mo>[</mo><mi>a</mi><mo>]</mo></mrow></math>`:                                         {`m:begChr m:val="["`},
		`<math><menclose notation="updiagonalstrike"><mi>w</mi></menclose></math>`:                         {"<m:strikeBLTR"},
		`<math><mi mathvariant="double-struck">R</mi></math>`:                                              {`m:scr m:val="double-struck"`},
		`<math><mtext>if</mtext></math>`:                                                                   {"<m:nor/>"},
		`<math><mo>∫</mo><mi>f</mi></math>`:                                                                {"<m:nary>"},
		`<math><semantics><mi>a</mi><annotation>x</annotation></semantics></math>`:                         {"<m:r>"},
		`<math><mfenced open="{" close="}"><mi>a</mi></mfenced></math>`:                                    {`m:begChr m:val="{"`},
	}
	for src, wants := range cases {
		got, err := omml(src, "Cambria Math")
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		wellFormed(t, src, `<m:oMath xmlns:m="m" xmlns:w="w">`+got+`</m:oMath>`)
		for _, w := range wants {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %s in %s", src, w, got)
			}
		}
	}
	if _, err := omml(``, "x"); err == nil {
		t.Error("an empty formula is accepted")
	}
	// the two sides of a fence that do not match are text
	if got, _ := omml(`<math><mrow><mo>(</mo><mi>a</mi><mo>]</mo></mrow></math>`, "x"); strings.Contains(got, "<m:d>") {
		t.Error("a fence that does not match is a delimiter")
	}
}

func packOf(yamlText string) []render.ThemePack {
	return []render.ThemePack{{Path: "mine-1.0.0", Files: map[string][]byte{"theme.yaml": []byte("name: mine\nversion: 1.0.0\nextends: default\n" + yamlText)}}}
}

func convertThemed(t *testing.T, d *ast.Document, themeYAML string) (map[string]string, error) {
	t.Helper()
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	req := render.Request{Document: d, ThemeRef: "mine", ThemePacks: packOf(themeYAML)}
	if err := render.Run(context.Background(), New(), req, h); err != nil {
		return nil, err
	}
	return unzip(t, filepath.Join(dest, "document.docx")), nil
}

func TestThemeSetsTheLook(t *testing.T) {
	p, err := convertThemed(t, adoc(t, "= T\nJane\n\ntext\n\nNOTE: n\n"), `
colours:
  brand: "#112233"
docx:
  page: {size: Letter, margin: 20mm}
  font: {body: Georgia, heading: Arial, mono: Courier New, size: 12pt}
  colour: {heading: brand, note: "#AABBCC"}
  header: {left: "{author}", right: "{title}"}
  footer: {centre: "Page {page} of {pages}"}
`)
	if err != nil {
		t.Fatal(err)
	}
	check(t, p)
	s, d, h, f := p["word/styles.xml"], p["word/document.xml"], p["word/header1.xml"], p["word/footer1.xml"]
	for _, want := range []string{`w:ascii="Georgia"`, `w:ascii="Arial"`, `w:ascii="Courier New"`, `w:val="112233"`, `w:color="AABBCC"`, `<w:sz w:val="24"/>`} {
		if !strings.Contains(s, want) {
			t.Errorf("styles.xml lacks %s", want)
		}
	}
	if !strings.Contains(d, `w:w="12240" w:h="15840"`) || !strings.Contains(d, `w:left="1134"`) {
		t.Errorf("the page is not Letter with 20 mm margins")
	}
	if !strings.Contains(h, "Jane") || !strings.Contains(h, ">T<") || !strings.Contains(f, "NUMPAGES") || !strings.Contains(f, "Page ") {
		t.Errorf("the running head and foot do not follow the theme:\n%s\n%s", h, f)
	}
}

func TestThemeErrorsSayWhatIsWrong(t *testing.T) {
	for yaml, want := range map[string]string{
		"docx:\n  colour: {heading: nope}":     "is not a colour",
		"docx:\n  page: {size: B5}":            "not a page size",
		"docx:\n  page: {margin: 2}":           "not a length",
		"docx:\n  font: {size: huge}":          "not a size",
		"docx:\n  font: {body: \"\"}":          "name of a font",
		"docx:\n  running: {mirror: maybe}":    "true or false",
		"docx:\n  colour: {sparkle: \"#fff\"}": "not a key",
		"docx:\n  nonsense: 1":                 "not a key",
	} {
		if _, err := convertThemed(t, &ast.Document{}, yaml); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", yaml, err, want)
		}
	}
	if _, err := loadLook("bad ref!", nil); err == nil {
		t.Error("a bad reference is accepted")
	}
}

func TestMirroredAndFirstPageRunningHeads(t *testing.T) {
	p, err := convertThemed(t, adoc(t, "= T\n\ntext\n"), "docx:\n  running: {mirror: true, skip-first-page: true}\n  header: {left: L, right: R}\n")
	if err != nil {
		t.Fatal(err)
	}
	check(t, p)
	d := p["word/document.xml"]
	for _, want := range []string{`w:type="even"`, `w:type="first"`, "<w:titlePg/>"} {
		if !strings.Contains(d, want) {
			t.Errorf("no %s", want)
		}
	}
	if !strings.Contains(p["word/settings.xml"], "evenAndOddHeaders") {
		t.Error("the even and odd heads are not switched on")
	}
	odd, even := p["word/header1.xml"], p["word/header3.xml"]
	if strings.Index(odd, ">L<") > strings.Index(odd, ">R<") || strings.Index(even, ">R<") > strings.Index(even, ">L<") {
		t.Error("the zones are not swapped on even pages")
	}
}

func TestPicturesFloatInATableThatTextRunsRound(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	p, diags := convert(t, adoc(t, ".Caption\n[float=right]\nimage::a.png[]\n\nText that runs round it.\n\n[.left]\nimage::a.png[width=100%]\n\nimage::a.png[]\n"), nil, dir)
	check(t, p)
	for _, d := range diags {
		t.Errorf("%s: %s", d.Code, d.Message)
	}
	d := p["word/document.xml"]
	if strings.Count(d, "<w:tblpPr") != 1 || !strings.Contains(d, `w:tblpXSpec="right"`) {
		t.Errorf("one picture floats at the right:\n%s", d)
	}
	if !strings.Contains(d, " SEQ Figure ") {
		t.Error("the caption of the floating picture is lost")
	}
	if n := strings.Count(p["word/_rels/document.xml.rels"], "media/image1.png"); n != 1 {
		t.Errorf("the picture is related %d times", n)
	}
	if len(p) == 0 || p["word/media/image1.png"] == "" {
		t.Error("the picture is not in the package")
	}
}

func TestOpensInLibreOffice(t *testing.T) {
	soffice := os.Getenv("ALDVS_SOFFICE")
	if soffice == "" {
		t.Skip("ALDVS_SOFFICE names the LibreOffice program; not set")
	}
	dir := filepath.Join("..", "..", "..", "testdata", "example")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Skip("no showcases here")
	}
	defer func() { _ = root.Close() }()
	src, _ := os.ReadFile(filepath.Join(dir, "book.adoc"))
	doc, _ := parser.Parse(context.Background(), "book.adoc", src, parser.Options{Root: root})
	resolve.Document(doc)
	dest := t.TempDir()
	h, _ := render.NewDirHost(dest, dir)
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: doc}, h); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(soffice, "--headless", "--convert-to", "pdf", "--outdir", dest, filepath.Join(dest, "document.docx")).CombinedOutput()
	if err != nil {
		t.Fatalf("LibreOffice: %v\n%s", err, out)
	}
	if st, err := os.Stat(filepath.Join(dest, "document.pdf")); err != nil || st.Size() < 1000 {
		t.Errorf("no PDF from LibreOffice: %v", err)
	}
}

func TestTablesTakeAWidthAndFloat(t *testing.T) {
	p, _ := convert(t, adoc(t, "[width=50%,float=right]\n|===\n|a |b\n|===\n\nAfter.\n"), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	if !strings.Contains(d, `w:tblpXSpec="right"`) || !strings.Contains(d, `<w:tblW w:w="4535"`) {
		t.Errorf("the table does not float at half the width:\n%s", d)
	}
}

func TestSourceCodeIsColoured(t *testing.T) {
	src := "[source,go]\n----\nfunc main() {\n\treturn 1 // done\n}\n----\n\n[source,nosuchlang]\n----\nx\n----\n"
	p, diags := convert(t, adoc(t, src), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	if strings.Count(d, `w:val="Listing"`) != 4 {
		t.Errorf("a paragraph for each line expected")
	}
	if !strings.Contains(d, "<w:color w:val=") || !strings.Contains(d, "<w:tab/>") {
		t.Error("the code has no colour")
	}
	n := 0
	for _, x := range diags {
		if x.Code == "docx.unsupported" && strings.Contains(x.Message, "nosuchlang") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d notes about the unknown language", n)
	}
	p, _ = convert(t, adoc(t, ":source-highlighter: none\n\n"+src), nil, "")
	if strings.Contains(p["word/document.xml"], "<w:color w:val=\"") && strings.Count(p["word/document.xml"], "<w:color") > 0 {
		t.Error("the highlighter is off and the code is coloured")
	}
	p, err := convertThemed(t, adoc(t, src), "docx:\n  code.highlight: monokai\n")
	if err != nil {
		t.Fatal(err)
	}
	check(t, p)
	if _, err := convertThemed(t, adoc(t, src), "docx:\n  code:\n    highlight: nostyle\n"); err == nil || !strings.Contains(err.Error(), "is not a style") {
		t.Errorf("%v", err)
	}
}

const notoSans = "../../theme/builtin/default/fonts/NotoSans-Regular.ttf"

func TestFontInfoAndObfuscation(t *testing.T) {
	data, err := os.ReadFile(notoSans)
	if err != nil {
		t.Skip("no font here")
	}
	family, tt, fsType, err := sfntInfo(data)
	if err != nil || family != "Noto Sans" || !tt || fsType&2 != 0 {
		t.Errorf("%q %v %d %v", family, tt, fsType, err)
	}
	g := guidOf("Noto Sans", 0)
	if !regexp.MustCompile(`^\{[0-9A-F]{8}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{4}-[0-9A-F]{12}\}$`).MatchString(g) || g != guidOf("Noto Sans", 0) || g == guidOf("Noto Sans", 1) {
		t.Errorf("guid %s", g)
	}
	o := obfuscate(data, g)
	if bytes.Equal(o[:32], data[:32]) || !bytes.Equal(o[32:], data[32:]) || !bytes.Equal(obfuscate(o, g), data) {
		t.Error("obfuscation touches more than 32 bytes, or is not its own inverse")
	}
	for _, bad := range [][]byte{nil, []byte("not a font at all, really"), append([]byte("\x00\x01\x00\x00\x00\x05"), make([]byte, 20)...), data[:100]} {
		if _, _, _, err := sfntInfo(bad); err == nil {
			t.Errorf("accepted %q", bad[:min(len(bad), 8)])
		}
	}
	otto := append([]byte("OTTO"), data[4:]...)
	if _, tt, _, _ := sfntInfo(otto); tt {
		t.Error("CFF is taken for TrueType")
	}
}

func TestRestrictedAndCFFFontsAreNotEmbedded(t *testing.T) {
	data, err := os.ReadFile(notoSans)
	if err != nil {
		t.Skip("no font here")
	}
	// set fsType to 2 (restricted licence) in the OS/2 table
	restricted := append([]byte(nil), data...)
	for i := 0; i < int(binary.BigEndian.Uint16(restricted[4:])); i++ {
		if rec := 12 + 16*i; string(restricted[rec:rec+4]) == "OS/2" {
			binary.BigEndian.PutUint16(restricted[int(binary.BigEndian.Uint32(restricted[rec+8:]))+8:], 2)
		}
	}
	for name, f := range map[string][]byte{"restricted": restricted, "cff": append([]byte("OTTO"), data[4:]...)} {
		e, warns, err := readFamily(fstest.MapFS{"fonts/a.ttf": {Data: f}}, [4]string{"a.ttf"})
		if err != nil || len(warns) != 1 || e.files[0] != nil || e.family != "Noto Sans" {
			t.Errorf("%s: %v %v %v", name, e.family, warns, err)
		}
	}
	if _, _, err := readFamily(fstest.MapFS{}, [4]string{"missing.ttf"}); err == nil {
		t.Error("a missing file is accepted")
	}
}

func TestThemeFontsAreEmbedded(t *testing.T) {
	if _, err := os.Stat(notoSans); err != nil {
		t.Skip("no font here")
	}
	p, err := convertThemed(t, adoc(t, "text\n"), "docx:\n  font: {body: default-sans-font, heading: default-serif-font, mono: default-mono-font, embed: true}\n")
	if err != nil {
		t.Fatal(err)
	}
	check(t, p)
	ft, s := p["word/fontTable.xml"], p["word/settings.xml"]
	for _, want := range []string{`w:name="Noto Sans"`, `w:name="Noto Serif"`, `<w:embedRegular `, `<w:embedBold `, `<w:embedItalic `, `<w:embedBoldItalic `} {
		if !strings.Contains(ft, want) {
			t.Errorf("fontTable.xml lacks %s", want)
		}
	}
	if !strings.Contains(s, "<w:embedTrueTypeFonts/>") || !strings.Contains(p["[Content_Types].xml"], `Extension="odttf"`) {
		t.Error("the package does not say it embeds fonts")
	}
	orig, _ := os.ReadFile(notoSans)
	key := regexp.MustCompile(`<w:embedRegular r:id="rId10" w:fontKey="(\{[^}]+\})"`).FindStringSubmatch(ft)
	if key == nil {
		t.Fatalf("no key:\n%s", ft)
	}
	if !bytes.Equal(obfuscate([]byte(p["word/fonts/font1-0.odttf"]), key[1]), orig) {
		t.Error("the embedded font is not the file of the theme")
	}
	if !strings.Contains(p["word/styles.xml"], `w:ascii="Noto Sans"`) {
		t.Error("the styles do not use the family")
	}
	// without embed the family name is used and nothing is carried
	p, _ = convertThemed(t, adoc(t, "text\n"), "docx:\n  font: {body: default-sans-font}\n")
	check(t, p)
	if _, ok := p["word/fonts/font1-0.odttf"]; ok || strings.Contains(p["word/fontTable.xml"], "embedRegular") {
		t.Error("embedded without being asked")
	}
}

func TestEmbeddingAFontThatIsNotInTheThemeWarns(t *testing.T) {
	dest := t.TempDir()
	h, _ := render.NewDirHost(dest, "")
	defer func() { _ = h.Close() }()
	req := render.Request{Document: adoc(t, "x\n"), ThemeRef: "mine", ThemePacks: packOf("docx:\n  font: {body: Georgia, embed: true}\n")}
	if err := render.Run(context.Background(), New(), req, h); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, d := range h.Diagnostics() {
		if d.Code == "docx.font" {
			n++
		}
	}
	if n == 0 {
		t.Error("no warning")
	}
}

func TestSVGIsEmbeddedWithABitmap(t *testing.T) {
	dir := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="60" height="30" viewBox="0 0 60 30"><rect width="30" height="30" fill="#f00"/><text x="1" y="9">t</text></svg>`
	if err := os.WriteFile(filepath.Join(dir, "d.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.svg"), []byte("<svg"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, diags := convert(t, adoc(t, "image::d.svg[]\n\nimage:d.svg[width=50%]\n\nimage::bad.svg[]\n"), nil, dir)
	check(t, p)
	d := p["word/document.xml"]
	if !strings.Contains(d, "asvg:svgBlip") || !strings.Contains(p["[Content_Types].xml"], `Extension="svg"`) {
		t.Error("the drawing is not embedded")
	}
	if p["word/media/image2.svg"] != svg {
		t.Errorf("the drawing is not in the package as it was: %v", keys(p))
	}
	pic, err := png.Decode(strings.NewReader(p["word/media/image1.png"]))
	if err != nil {
		t.Fatal(err)
	}
	if b := pic.Bounds(); b.Dx() != 120 || b.Dy() != 60 {
		t.Errorf("the bitmap is %v: twice the size at 96 dpi expected, 120 by 60", b)
	}
	if strings.Count(d, "<w:drawing>") != 2 {
		t.Errorf("two pictures expected, the bad one is left out")
	}
	var text, bad int
	for _, x := range diags {
		switch {
		case x.Severity == render.SeverityInfo && strings.Contains(x.Message, "text"):
			text++
		case x.Code == "docx.image" && x.Severity == render.SeverityWarning:
			bad++
		}
	}
	if text != 1 || bad != 1 {
		t.Errorf("%d notes about text, %d warnings: %v", text, bad, diags)
	}
}

func keys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// wordTemplate builds a small .dotx: its own Heading1 and Normal, a theme, and
// a section of 20 cm by 25 cm with 30 mm margins.
func wordTemplate(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, body := range map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/styles.xml": `<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">` +
			`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>` +
			`<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:rPr><w:color w:val="CAFE01"/></w:rPr></w:style>` +
			`</w:styles>`,
		"word/theme/theme1.xml": `<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Mine"/>`,
		"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p/>` +
			`<w:sectPr><w:pgSz w:w="11340" w:h="14175"/><w:pgMar w:top="1701" w:right="1701" w:bottom="1701" w:left="1701" w:header="500" w:footer="400" w:gutter="0"/></w:sectPr></w:body></w:document>`,
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	return b.Bytes()
}

func TestWordTemplateStylesWin(t *testing.T) {
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	packs := []render.ThemePack{{Path: "mine-1.0.0", Files: map[string][]byte{
		"theme.yaml": []byte("name: mine\nversion: 1.0.0\nextends: default\ndocx: style.dotx\n"),
		"style.dotx": wordTemplate(t),
	}}}
	req := render.Request{Document: adoc(t, "= T\n\n== H\n\ntext\n\n----\ncode\n----\n"), ThemeRef: "mine", ThemePacks: packs}
	if err := render.Run(context.Background(), New(), req, h); err != nil {
		t.Fatal(err)
	}
	p := unzip(t, filepath.Join(dest, "document.docx"))
	check(t, p)
	s := p["word/styles.xml"]
	if n := strings.Count(s, `w:styleId="Heading1"`); n != 1 || !strings.Contains(s, "CAFE01") {
		t.Errorf("the template's Heading1 must be the only one (%d): %s", n, s)
	}
	if !strings.Contains(s, `w:styleId="Listing"`) || strings.Count(s, `w:styleId="Normal"`) != 1 {
		t.Error("the styles of aldvs that the template lacks are not added, or Normal is doubled")
	}
	d := p["word/document.xml"]
	if !strings.Contains(d, `w:w="11340" w:h="14175"`) || !strings.Contains(d, `w:left="1701"`) || !strings.Contains(d, `w:header="500"`) {
		t.Errorf("the page of the template is not used: %s", d[strings.LastIndex(d, "<w:sectPr"):])
	}
	if p["word/theme/theme1.xml"] == "" || !strings.Contains(p["[Content_Types].xml"], "theme1.xml") || !strings.Contains(p["word/_rels/document.xml.rels"], "theme/theme1.xml") {
		t.Error("the theme of the template is not in the package")
	}
}

func TestWordTemplateErrors(t *testing.T) {
	if _, err := readTemplate([]byte("nope")); err == nil {
		t.Error("a file that is not a zip is a template")
	}
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte("<x/>"))
	_ = zw.Close()
	if _, err := readTemplate(b.Bytes()); err == nil {
		t.Error("a package without styles.xml is a template")
	}
}

// The look set once in theme.yaml and the pdf section reaches Word; the docx
// section wins over it.
func TestSharedLookReachesWord(t *testing.T) {
	const shared = "colours: { default-link-colour: \"#112233\" }\npdf:\n  block: { heading: { colour: \"#445566\" }, sidebar: { background: \"#778899\" } }\n"
	parts, err := convertThemed(t, adoc(t, "= T\n\n== H\n\ntext\n"), shared)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"445566", "112233", "778899"} {
		if !strings.Contains(parts["word/styles.xml"], want) {
			t.Errorf("styles.xml lacks the shared colour %s", want)
		}
	}
	parts, err = convertThemed(t, adoc(t, "= T\n\n== H\n\ntext\n"), shared+"docx:\n  colour: { heading: \"#aabbcc\" }\n")
	if err != nil {
		t.Fatal(err)
	}
	if s := parts["word/styles.xml"]; !strings.Contains(s, "AABBCC") || strings.Contains(s, "445566") {
		t.Error("the docx section does not win over the shared look")
	}
}
