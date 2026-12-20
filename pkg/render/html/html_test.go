package html

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/rendertest"
)

func adoc(t *testing.T, src string) *ast.Document {
	t.Helper()
	doc, diags := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	for _, d := range diags {
		t.Logf("parse: %s %s", d.Code, d.Message)
	}
	resolve.Document(doc)
	return doc
}

// run renders a document and returns the files written, by name, and the diagnostics.
func run(t *testing.T, doc *ast.Document, opts map[string]string, assets string, req ...func(*render.Request)) (map[string]string, []render.Diagnostic) {
	t.Helper()
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	r := render.Request{Document: doc, Options: opts}
	for _, f := range req {
		f(&r)
	}
	if err := render.Run(context.Background(), New(), r, h); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	_ = filepath.WalkDir(dest, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dest, p)
			files[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	return files, h.Diagnostics()
}

func page(t *testing.T, src string, opts map[string]string) string {
	t.Helper()
	files, _ := run(t, adoc(t, src), opts, "")
	return files["document.html"]
}

var tagRx = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)\b[^>]*?(/?)>`)
var voids = map[string]bool{"meta": true, "link": true, "br": true, "hr": true, "img": true, "input": true, "col": true, "source": true}

// balanced checks that every element is closed in order, as an HTML parser
// would have it: the page is not broken by what is in it.
func balanced(t *testing.T, s string) {
	t.Helper()
	s = regexp.MustCompile(`(?s)<style>.*?</style>`).ReplaceAllString(s, "")
	s = regexp.MustCompile(`(?s)<script.*?</script>`).ReplaceAllString(s, "")
	var stack []string
	for _, m := range tagRx.FindAllStringSubmatch(s, -1) {
		name := strings.ToLower(m[2])
		switch {
		case voids[name] || m[3] == "/":
		case m[1] == "/":
			if len(stack) == 0 || stack[len(stack)-1] != name {
				t.Fatalf("</%s> closes %v", name, stack)
			}
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, name)
		}
	}
	if len(stack) != 0 {
		t.Fatalf("not closed: %v", stack)
	}
}

// body is the page without its stylesheet, which is long and says nothing about a failure.
func body(s string) string {
	if i := strings.Index(s, "</style>"); i >= 0 {
		return s[i:]
	}
	return s
}

func has(t *testing.T, s string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(s, w) {
			t.Errorf("no %q in:\n%s", w, body(s))
		}
	}
}

func lacks(t *testing.T, s string, bad ...string) {
	t.Helper()
	for _, w := range bad {
		if strings.Contains(s, w) {
			t.Errorf("found %q in:\n%s", w, body(s))
		}
	}
}

func TestConformance(t *testing.T) {
	rendertest.Run(t, func() render.Renderer { return New() })
}

func TestStructureOfAPage(t *testing.T) {
	s := page(t, `= Title
Jane Doe
:revnumber: 1.0
:revdate: 2026-01-02
:description: A page

Preamble text.

== First

Some *strong*, _em_, `+"`code`"+`, #marked#, H~2~O, x^2^ and a https://example.com[link].

=== Deeper

[.lead]
Lead text.

== Second

NOTE: Mind the gap.
`, nil)
	balanced(t, s)
	has(t, s, "<!DOCTYPE html>", `<html lang="en">`, `<meta charset="UTF-8">`, "<title>Title</title>", `<meta name="description" content="A page">`,
		`<body class="article">`, `<div id="header">`, "<h1>Title</h1>", `<span id="author" class="author">Jane Doe</span>`, `<span id="revnumber">version 1.0,</span>`,
		`<div id="content">`, `<div id="preamble">`, `<div class="sect1">`, `<h2 id="_first">First</h2>`, `<div class="sectionbody">`,
		`<div class="sect2">`, `<h3 id="_deeper">Deeper</h3>`, `<div class="paragraph lead">`,
		"<strong>strong</strong>", "<em>em</em>", "<code>code</code>", "<mark>marked</mark>", "H<sub>2</sub>O", "x<sup>2</sup>",
		`<a href="https://example.com">link</a>`, `<div class="admonitionblock note">`, `<td class="icon">`, `<div class="title">Note</div>`,
		`<td class="content">`, `<div id="footer">`)
	if !strings.Contains(s, "<style>") || !strings.Contains(s, ".admonitionblock") {
		t.Error("the default stylesheet is not in the page")
	}
}

func TestEmbedded(t *testing.T) {
	s := page(t, "= Title\n\ntext\n", map[string]string{"embedded": "true"})
	lacks(t, s, "<html", "<head", "<body", `id="header"`, `id="footer"`, "<h1>")
	has(t, s, `<div class="paragraph">`)
	s = page(t, "= Title\n:showtitle:\n\ntext\n", map[string]string{"embedded": "true"})
	has(t, s, "<h1>Title</h1>")
}

func TestListsAndTables(t *testing.T) {
	s := page(t, `* one
** nested
* two

. a
. b
.. inner

term:: definition

* [x] done
* [ ] todo

[cols="1,3",options="header"]
|===
|Name |Value
|a |b
2+|span
|===
`, nil)
	balanced(t, s)
	has(t, s, `<div class="ulist">`, "<ul>", `<div class="olist arabic">`, `<ol class="arabic">`, `<ol class="loweralpha" type="a">`,
		`<div class="dlist">`, `<dt class="hdlist1">term</dt>`, "<dd>", `<div class="ulist checklist">`, "&#10003; done", "&#10063; todo",
		`<table class="tableblock frame-all grid-all stretch">`, "<colgroup>", `<col style="width: 25%;">`, `<col style="width: 75%;">`,
		"<thead>", `<th class="tableblock halign-left valign-top">Name</th>`, `<td class="tableblock halign-left valign-top"><p class="tableblock">a</p></td>`, `colspan="2"`)
}

func TestBlocks(t *testing.T) {
	s := page(t, `.A listing
[source,go]
----
func main() {} // <1>
----
<1> The entry point.

....
literal <b>
....

[quote,Someone,A Book]
____
Said.
____


.Ex
====
An example.
====

.Side
****
In a sidebar.
****

[verse]
____
Roses
are red
____

'''

<<<
`, nil)
	balanced(t, s)
	has(t, s, `<div class="listingblock">`, `<div class="title">A listing</div>`, `<pre class="highlight chroma"><code class="language-go" data-lang="go">`,
		`<span class="kd">func</span>`, `<b class="conum">(1)</b>`, `<div class="colist arabic">`,
		`<div class="literalblock">`, "literal &lt;b&gt;", `<div class="quoteblock">`, "<blockquote>", `<div class="attribution">`, "&#8212; Someone", "<cite>A Book</cite>",
		`<div class="exampleblock">`, "Example 1. Ex", `<div class="sidebarblock">`, `<div class="verseblock">`, `<pre class="content">`, "<hr>", `class="page-break"`)
	if !strings.Contains(s, ".chroma") {
		t.Error("the stylesheet of the highlighter is not in the page")
	}
}

func TestEverythingIsEscaped(t *testing.T) {
	s := page(t, "= A <script>alert(1)</script> title\n:author: Eve <b>\n\n"+
		"<script>x</script> & \"quotes\" and a link:javascript:alert(1)[click] and https://e.com/\"onmouseover=\"x[hover]\n\n"+
		"image::pic.png[alt=\"\"><script>\",width=\"1\" onerror=\"x\"]\n\n"+
		"[source,\"go\\\"><script>\"]\n----\n<script>y</script>\n----\n", nil)
	balanced(t, s)
	lacks(t, s, "<script>alert", "<script>x", "<script>y", "javascript:", `onerror="x"`, `"onmouseover=`)
	has(t, s, "&lt;script&gt;")
}

func TestPassthroughIsTheAuthorsOwn(t *testing.T) {
	s := page(t, "++++\n<div class=\"mine\">raw</div>\n++++\n\ninline pass:[<b>bold</b>] text\n", nil)
	has(t, s, `<div class="mine">raw</div>`, "<b>bold</b>")
}

func TestLinksAndXrefs(t *testing.T) {
	s := page(t, "[#anchor]\n== A section\n\nSee <<anchor>> and <<anchor,the text>> and xref:other.adoc#x[other] and https://x.org.\n", nil)
	has(t, s, `<a href="#anchor">A section</a>`, `<a href="#anchor">the text</a>`, `href="other.html#x"`, `<a href="https://x.org" class="bare">https://x.org</a>`, `<h2 id="anchor">`)
}

func TestFootnotes(t *testing.T) {
	s := page(t, "A.footnote:[One.] B.footnote:n[Two.] C.footnote:n[]\n", nil)
	balanced(t, s)
	has(t, s, `<sup class="footnote" id="_footnoteref_1">`, `<sup class="footnoteref">[<a class="footnote" href="#_footnotedef_2"`,
		`<div id="footnotes">`, `<div class="footnote" id="_footnotedef_1">`, "One.", "Two.")
	if strings.Count(s, `id="_footnotedef_`) != 2 {
		t.Errorf("a repeated footnote must not be written twice")
	}
}

func TestTableOfContentsAndNumbers(t *testing.T) {
	src := "= T\n:toc:\n:sectnums:\n:toclevels: 2\n\n== One\n\n=== Sub\n\n==== Deep\n\n== Two\n"
	s := page(t, src, nil)
	balanced(t, s)
	has(t, s, `<div id="toc" class="toc">`, `<div id="toctitle">`, `<ul class="sectlevel1">`, `<ul class="sectlevel2">`, `<a href="#_one">1. One</a>`, `<a href="#_sub">1.1. Sub</a>`, `<a href="#_two">2. Two</a>`)
	lacks(t, s, `href="#_deep"`)
	s = page(t, "= T\n:toc: left\n\n== One\n", nil)
	has(t, s, `class="article toc2 toc-left"`, `<div id="toc" class="toc2">`)
	s = page(t, "= T\n:toc: macro\n\ntoc::[]\n\n== One\n", nil)
	i, j := strings.Index(s, `id="toc"`), strings.Index(s, `id="content"`)
	if i < j {
		t.Errorf("the toc of a macro goes in the content")
	}
}

func TestHeaderAndFooterSwitches(t *testing.T) {
	has(t, page(t, "= T\n:revnumber: 2\n\nx\n", nil), `id="footer-text"`, "Version 2")
	s := page(t, "= T\n:noheader:\n:nofooter:\n:revnumber: 2\n\nx\n", nil)
	lacks(t, s, `id="header"`, `id="footer"`)
	lacks(t, page(t, "= T\n:notitle:\n\nx\n", nil), "<h1>T</h1>")
	s = page(t, "= T\n:max-width: 40em\n:favicon: icon.png\n:docrole: wide\n\nx\n", nil)
	has(t, s, `style="max-width: 40em;"`, `<link rel="icon" type="image/png" href="icon.png">`, `class="article wide"`)
}

func TestRightToLeft(t *testing.T) {
	has(t, page(t, "= T\n:lang: ar\n\nx\n", nil), `<html lang="ar" dir="rtl">`)
}

func TestStem(t *testing.T) {
	src := "[stem]\n++++\nx = 1/2\n++++\n\ninline stem:[a+b] done\n"
	s := page(t, src, nil)
	balanced(t, s)
	has(t, s, `<div class="stemblock">`, "<math", `display="block"`, `<span class="stem"><math`)
	lacks(t, s, "<script")
	s = page(t, "[latexmath]\n++++\n\\frac{a}{b}\n++++\n", map[string]string{"stem": "mathjax", "allow-remote-scripts": "true"})
	has(t, s, `\[\frac{a}{b}\]`, "<script async")
	s = page(t, src, map[string]string{"stem": "source"})
	has(t, s, "<code>x = 1/2</code>")
	lacks(t, s, "<math")
	s = page(t, "[stem#eq]\n++++\nx\n++++\n\nsee <<eq>>\n", nil)
	has(t, s, `class="eqno">(1)`, `<a href="#eq">(1)</a>`)
	s = page(t, "[latexmath#t]\n++++\nx \\tag{3a}\n++++\n\nsee latexmath:[\\eqref{t}]\n", nil)
	has(t, s, `class="eqno">(3a)`, `<a href="#t">(3a)</a>`)
}

func TestImages(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.png"), []byte("\x89PNG not really"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc := adoc(t, ".A figure\nimage::p.png[Alt text,300,200]\n\nan image:p.png[inline] here\n")
	files, _ := run(t, doc, nil, dir)
	s := files["document.html"]
	has(t, s, `class="imageblock">`, `<img src="p.png" alt="Alt text" width="300" height="200">`, "Figure 1. A figure", `<span class="image"><img src="p.png" alt="inline">`)
	doc = adoc(t, "= T\n:data-uri:\n\nimage::p.png[x]\n")
	files, _ = run(t, doc, nil, dir)
	has(t, files["document.html"], `src="data:image/png;base64,`)
	files, _ = run(t, adoc(t, "= T\n:data-uri:\n:favicon: p.png\n\nx\n"), nil, dir)
	has(t, files["document.html"], `<link rel="icon" href="data:image/png;base64,`)
	files, _ = run(t, adoc(t, "image::p.png[x]\n"), map[string]string{"copy-images": "true"}, dir)
	if _, ok := files["p.png"]; !ok {
		t.Errorf("the picture was not copied: %v", files)
	}
}

func TestDocinfo(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"docinfo.html": "<meta name=\"shared\" content=\"{doctitle}\">", "docinfo-footer.html": "<p>shared footer</p>",
		"t-docinfo.html": "<meta name=\"private\">", "t-docinfo-header.html": "<div>banner</div>",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	get := func(attrs string) string {
		doc := adoc(t, "= T\n"+attrs+"\nx\n")
		if doc.Attributes == nil {
			doc.Attributes = map[string]string{}
		}
		doc.Attributes["docname"] = "t"
		files, _ := run(t, doc, nil, dir)
		return files["document.html"]
	}
	s := get("")
	lacks(t, s, "shared", "banner", "private")
	s = get(":docinfo: shared-head,private-head,private-header\n:docinfosubs: attributes\n:doctitle: Hello")
	has(t, s, `<meta name="shared" content="Hello">`, `<meta name="private">`, "<div>banner</div>")
	lacks(t, s, "shared footer")
	if i, j := strings.Index(s, "<div>banner</div>"), strings.Index(s, `id="header"`); i < 0 || i > j {
		t.Error("docinfo-header goes before the header of the page")
	}
	s = get(":docinfo: shared")
	has(t, s, "shared footer")
	lacks(t, s, "private", "banner")
	s = get(":docinfo:")
	has(t, s, `<meta name="private">`, "banner")
	lacks(t, s, "shared footer")
}

func TestStylesheets(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mine.css"), []byte("body { color: red }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.css"), []byte("a { } </style><script>x</script>"), 0o600); err != nil {
		t.Fatal(err)
	}
	conv := func(attrs string) (map[string]string, []render.Diagnostic) {
		return run(t, adoc(t, "= T\n"+attrs+"\nx\n"), nil, dir)
	}
	f, _ := conv("")
	has(t, f["document.html"], "<style>", ".admonitionblock")
	f, _ = conv(":stylesheet: mine.css")
	has(t, f["document.html"], "body { color: red }")
	lacks(t, f["document.html"], ".admonitionblock")
	f, _ = conv(":stylesheet!:")
	lacks(t, f["document.html"], "<style>", "<link rel=\"stylesheet\"")
	f, _ = conv(":linkcss:")
	has(t, f["document.html"], `<link rel="stylesheet" href="aldvs.css">`)
	if !strings.Contains(f["aldvs.css"], ".admonitionblock") {
		t.Error("the default stylesheet is not copied beside the page")
	}
	f, _ = conv(":linkcss:\n:stylesdir: css\n:stylesheet: mine.css")
	_ = f
	f, d := conv(":stylesheet: bad.css")
	lacks(t, f["document.html"], "<script>x")
	if len(d) == 0 {
		t.Error("a stylesheet that closes the style element must be reported")
	}
	f, _ = conv(":webfonts:")
	has(t, f["document.html"], "fonts.googleapis.com")
	lacks(t, page(t, "x\n", nil), "fonts.googleapis.com")
}

func TestThemeCSSIsAddedAfterTheDefault(t *testing.T) {
	files, _ := run(t, adoc(t, "x\n"), nil, "", func(r *render.Request) { r.Theme = []byte("body { color: hotpink }") })
	s := files["document.html"]
	if i, j := strings.Index(s, ".admonitionblock"), strings.Index(s, "hotpink"); i < 0 || j < i {
		t.Errorf("the theme goes after the default stylesheet")
	}
	r := renderer{}
	if diags, _ := r.CheckTheme(context.Background(), []byte("a { ")); len(diags) == 0 {
		t.Error("an unbalanced theme is accepted")
	}
	def, _ := r.DefaultTheme(context.Background())
	if diags, _ := r.CheckTheme(context.Background(), def); len(diags) != 0 {
		t.Errorf("the default theme does not compile: %v", diags)
	}
}

func TestThemePackStylesheet(t *testing.T) {
	packs := []render.ThemePack{{Path: "mine-1.0.0", Files: map[string][]byte{
		"theme.yaml": []byte("name: mine\nversion: 1.0.0\nextends: default\nhtml: style.css\n"),
		"style.css":  []byte("h1 { color: teal }"),
	}}}
	files, _ := run(t, adoc(t, "= T\n\nx\n"), nil, "", func(r *render.Request) { r.ThemeRef, r.ThemePacks = "mine", packs })
	has(t, files["document.html"], "h1 { color: teal }")
}

func TestIconsAndKeyboard(t *testing.T) {
	has(t, page(t, ":icons: font\n\nTIP: x\n", nil), `<i class="fa icon-tip" title="Tip"></i>`)
	has(t, page(t, ":icons:\n:iconsdir: pics\n\nTIP: x\n", nil), `<img src="pics/tip.png" alt="Tip">`)
	has(t, page(t, "NOTE: x\n", map[string]string{"admonition": "div"}), `<div class="icon">`)
	has(t, page(t, ":experimental:\n\nkbd:[Ctrl+T] and btn:[OK] and menu:File[Save]\n", nil), `<kbd>Ctrl</kbd>`, `<b class="button">OK</b>`, `<span class="menuseq">`)
}

func TestIndexAndLists(t *testing.T) {
	s := page(t, "= T\n\n== One\n\nThe ((term)) and (((hidden,sub)))text.\n\nindex::[]\n\n.Pic\nimage::a.png[]\n\nlof::[]\n", nil)
	balanced(t, s)
	has(t, s, `<div class="ulist indexlist">`, `<a id="_indexterm_1"></a>`, `<div class="lof">`)
}

func TestSectionAnchorsAndLinks(t *testing.T) {
	s := page(t, ":sectanchors:\n\n== One\n", nil)
	has(t, s, `<a class="anchor" href="#_one"></a>One`)
	s = page(t, ":sectlinks:\n\n== One\n", nil)
	has(t, s, `<a class="link" href="#_one">One</a>`)
}

func TestSameBytesEveryTime(t *testing.T) {
	src := "= T\nA\n:toc:\n\n== One\n\ntext.footnote:[n]\n"
	if a, b := page(t, src, nil), page(t, src, nil); a != b {
		t.Error("the output changes from one run to the next")
	}
}

func TestShowcases(t *testing.T) {
	for _, name := range []string{"article", "book", "article-rtl"} {
		path := filepath.Join("..", "..", "..", "testdata", "example", name+".adoc")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Skip(err)
		}
		doc, _ := parser.Parse(context.Background(), name+".adoc", data, parser.Options{})
		resolve.Document(doc)
		files, diags := run(t, doc, map[string]string{"allow-remote-scripts": "true"}, filepath.Dir(path))
		balanced(t, files["document.html"])
		for _, d := range diags {
			if d.Severity >= render.SeverityWarning {
				t.Errorf("%s: %s %s", name, d.Code, d.Message)
			}
		}
	}
}

func TestOptionsAreChecked(t *testing.T) {
	for _, o := range []map[string]string{{"embedded": "x"}, {"stem": "x"}, {"admonition": "x"}, {"allow-remote-scripts": "x"}} {
		dest := t.TempDir()
		h, _ := render.NewDirHost(dest, "")
		if err := render.Run(context.Background(), New(), render.Request{Document: adoc(t, "x\n"), Options: o}, h); err == nil {
			t.Errorf("%v is accepted", o)
		}
		_ = h.Close()
	}
}

// A theme sets the look once, in theme.yaml: the HTML takes what differs from
// the default theme as custom properties, and nothing when it differs in none.
func TestThemeValuesBecomeProperties(t *testing.T) {
	pack := func(yaml string) []render.ThemePack {
		return []render.ThemePack{{Path: "mine-1.0.0.zip", Files: map[string][]byte{"theme.yaml": []byte(yaml)}}}
	}
	conv := func(yaml string) string {
		files, _ := run(t, adoc(t, "= T\n\nx\n"), nil, "", func(r *render.Request) { r.ThemeRef, r.ThemePacks = "mine", pack(yaml) })
		return string(files["document.html"])
	}
	out := conv(`name: mine
version: 1.0.0
extends: default
fonts:
  my-serif: { regular: a.ttf, family: Georgia }
colours: { default-background-colour: "#fafafa", default-text-colour: "#112233", default-code-background: "#eeeeee" }
pdf:
  text: { font: my-serif, size: 12pt, leading: 18pt }
  title: { size: 36pt }
  block:
    heading:
      levels: [ {size: 24pt}, {size: 18pt} ]
`)
	has(t, out, "color-scheme:light;", "--bg:#fafafa;", "--fg:#112233;", "--code-bg:#eeeeee;", "--font-size:12pt;", "--line-height:1.500;", "--title:3.000em;", "--h1:2.000em;", "--h2:1.500em;", `--font-body:"Georgia";`)
	if strings.Contains(out, "--font-mono:") {
		t.Error("a font without a family sets no property")
	}
	if v := conv("name: mine\nversion: 1.0.0\nextends: default\n"); strings.Contains(v, ":root{") {
		t.Errorf("a theme that changes nothing sets properties:\n%s", v)
	}
	if v := conv("name: mine\nversion: 1.0.0\nextends: default\npdf: { text: { size: 11pt } }\n"); strings.Contains(v, "--font-size:") {
		t.Error("a value equal to the default is set")
	}
}

func TestHorizontalVideoSkipLinkHighlightersAndIconFont(t *testing.T) {
	has(t, page(t, "[horizontal]\nCPU:: fast\nRAM::\ndisk:: big\n", nil), `<div class="hdlist">`, `<td class="hdlist1">`, `<td class="hdlist2">`)
	has(t, page(t, "video::dQw4w9WgXcQ[youtube,start=10,width=320]\n", nil), `https://www.youtube.com/embed/dQw4w9WgXcQ?rel=0&amp;start=10`, `width="320"`, "allowfullscreen")
	has(t, page(t, "video::123[vimeo]\n", nil), `https://player.vimeo.com/video/123`)
	has(t, page(t, ":skip-link:\n\nx\n", nil), `<a class="skip-link" href="#content">Skip to content</a>`)
	hl := page(t, ":source-highlighter: highlight.js\n\n[source,go]\n----\nx := 1\n----\n", map[string]string{"allow-remote-scripts": "true"})
	has(t, hl, `<pre class="highlightjs highlight"><code class="language-go hljs"`, "highlight.min.js", "hljs.highlightAll();")
	if strings.Contains(hl, `class="tok`) || strings.Contains(hl, `chroma">`) {
		t.Error("the code was coloured by aldvs as well")
	}
	has(t, page(t, ":source-highlighter: prettify\n\n[source,go]\n----\nx := 1\n----\n", map[string]string{"allow-remote-scripts": "true"}), `<pre class="prettyprint highlight">`, "prettify.min.js", "prettyPrint();")
	has(t, page(t, ":icons: font\n\nTIP: x\n", nil), "font-awesome/4.7.0/css/font-awesome.min.css")
	has(t, page(t, ":icons: font\n:iconfont-remote!:\n:stylesdir: css\n\nTIP: x\n", nil), `href="css/font-awesome.css"`)
	if strings.Contains(page(t, "x\n", nil), "skip-link\"") {
		t.Error("a skip link nobody asked for")
	}
}

type imageFailure struct {
	render.Host
	writeErr, closeErr error
}

func (h imageFailure) Create(context.Context, string) (io.WriteCloser, error) { return h, nil }
func (h imageFailure) Write(b []byte) (int, error) {
	if h.writeErr != nil {
		return 0, h.writeErr
	}
	return len(b), nil
}
func (h imageFailure) Close() error { return h.closeErr }

func TestImageOutputFailure(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.png"), []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	host, err := render.NewDirHost(t.TempDir(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	req := render.Request{Document: adoc(t, "image::p.png[x]\n"), Options: map[string]string{"copy-images": "true"}}
	for _, h := range []imageFailure{{host, io.ErrShortWrite, nil}, {host, nil, io.ErrShortWrite}} {
		if err := New().Render(t.Context(), req, h); !errors.Is(err, io.ErrShortWrite) || !strings.Contains(err.Error(), "p.png") {
			t.Fatalf("image error = %v", err)
		}
	}
}
