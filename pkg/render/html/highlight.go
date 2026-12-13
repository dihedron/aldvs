package html

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/alecthomas/chroma/v2"
	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

// maxHighlightBytes is the largest source that is highlighted; a longer one is
// left plain, as in the PDF: the time of the lexers follows the input.
const maxHighlightBytes = common.MaxHighlightBytes

var calloutRx = regexp.MustCompile(`[ \t]*(?://|#|--|;;)?[ \t]*((?:<\d+>[ \t]*)+)$`)
var calloutNum = regexp.MustCompile(`<(\d+)>`)

// style is the chroma style of the page: :chroma-style: (or :pygments-style:), github by default.
func (d *doc) style() *chroma.Style {
	name := firstOf(d.attrs["chroma-style"], d.attrs["pygments-style"], "github")
	return styles.Get(name)
}

// formatter writes classes (the default, with a stylesheet) or inline styles
// (:chroma-css: style).
func (d *doc) formatter() *chromahtml.Formatter {
	return chromahtml.New(chromahtml.WithClasses(d.attrs["chroma-css"] != "style"), chromahtml.PreventSurroundingPre(true))
}

// code writes the text of a listing: escaped, coloured when a language is
// named, with the callouts at the end of a line turned into conums. The
// second result tells that the highlighter coloured it.
func (d *doc) code(text, lang string, sp ast.Span) (string, bool) {
	lines := strings.Split(text, "\n")
	callouts := make([]string, len(lines))
	for i, l := range lines {
		if m := calloutRx.FindStringSubmatchIndex(l); m != nil {
			var conums []string
			for _, n := range calloutNum.FindAllStringSubmatch(l[m[2]:m[3]], -1) {
				conums = append(conums, `<b class="conum">(`+n[1]+")</b>")
			}
			callouts[i] = " " + strings.Join(conums, " ")
			lines[i] = l[:m[0]]
		}
	}
	src := strings.Join(lines, "\n")
	var body string
	highlighted := false
	if lang != "" && d.clientHighlighter() == "" && d.attrs["source-highlighter"] != "none" && len(src) <= maxHighlightBytes {
		body, highlighted = d.highlight(src, lang, sp)
	}
	if !highlighted {
		body = esc(src)
	}
	out := strings.Split(body, "\n")
	for i := range out {
		if i < len(callouts) {
			out[i] += callouts[i]
		}
	}
	return strings.Join(out, "\n"), highlighted
}

func (d *doc) highlight(src, lang string, sp ast.Span) (string, bool) {
	if h := d.attrs["source-highlighter"]; h != "" && h != "chroma" && h != "pygments" && h != "rouge" {
		d.note(render.SeverityInfo, "html.highlighter", sp, "the highlighter %q is not available: aldvs colours the code itself (chroma)", h)
	}
	toks, known, ok := common.SafeTokenise(lang, src, &d.highlightedBytes)
	if !known {
		d.note(render.SeverityInfo, "html.unsupported", sp, "source language %s is not known: the code is shown plain", lang)
		return "", false
	}
	if !ok {
		return "", false
	}
	var buf bytes.Buffer
	if err := d.formatter().Format(&buf, d.style(), chroma.Literator(toks...)); err != nil {
		return "", false
	}
	d.chroma = true
	return strings.TrimRight(buf.String(), "\n"), true
}

// highlightCSS is the stylesheet of the classes the code uses.
func (d *doc) highlightCSS() string {
	if !d.chroma || d.attrs["chroma-css"] == "style" {
		return ""
	}
	var buf bytes.Buffer
	if err := d.formatter().WriteCSS(&buf, d.style()); err != nil {
		return ""
	}
	return buf.String()
}

// clientHighlighter is "highlight.js" or "prettify" when the document asks for
// a highlighter that runs in the browser: the code is then left plain, with
// the classes the script looks for, and the page links the script.
func (d *doc) clientHighlighter() string {
	switch h := d.attrs["source-highlighter"]; h {
	case "highlight.js", "highlightjs":
		dir := firstOf(d.attrs["highlightjsdir"], "https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.9.0")
		if d.scriptURL(dir+"/highlight.min.js", d.root.Span) == "" {
			return ""
		}
		return "highlight.js"
	case "prettify":
		dir := firstOf(d.attrs["prettifydir"], "https://cdnjs.cloudflare.com/ajax/libs/prettify/r298")
		if d.scriptURL(dir+"/prettify.min.js", d.root.Span) == "" {
			return ""
		}
		return h
	}
	return ""
}

// highlighterAssets are the style sheet and the script of the browser
// highlighter, from the directory the document names or a CDN.
func (d *doc) highlighterAssets() string {
	if !d.usedClientHL {
		return ""
	}
	var css, js, init string
	switch d.clientHighlighter() {
	case "highlight.js":
		dir := firstOf(d.attrs["highlightjsdir"], "https://cdnjs.cloudflare.com/ajax/libs/highlight.js/11.9.0")
		css = dir + "/styles/" + firstOf(d.attrs["highlightjs-theme"], "github") + ".min.css"
		js, init = dir+"/highlight.min.js", "hljs.highlightAll();"
	case "prettify":
		dir := firstOf(d.attrs["prettifydir"], "https://cdnjs.cloudflare.com/ajax/libs/prettify/r298")
		css = dir + "/" + firstOf(d.attrs["prettify-theme"], "prettify") + ".min.css"
		js, init = dir+"/prettify.min.js", "prettyPrint();"
	default:
		return ""
	}
	var b strings.Builder
	jsURL := d.scriptURL(js, d.root.Span)
	if jsURL == "" {
		return ""
	}
	if u := d.url(css, d.root.Span); u != "" {
		b.WriteString(`<link rel="stylesheet" href="` + esc(u) + "\">\n")
	}
	b.WriteString(`<script src="` + esc(jsURL) + `"></script>` + "\n<script>" + init + "</script>\n")
	return b.String()
}
