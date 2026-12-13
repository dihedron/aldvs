package html

import (
	"path"
	"strings"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
)

// page puts the content in its page: the head, the header, the footnotes and
// the footer; an embedded document is the content and its footnotes only.
func (d *doc) page() error {
	d.footnotes()
	if d.embedded {
		var b strings.Builder
		if d.has("showtitle") && len(d.root.Title) > 0 {
			b.WriteString("<h1>" + d.inlines(d.root.Title) + "</h1>\n")
		}
		b.WriteString(d.out.String())
		d.result = []byte(b.String())
		return nil
	}
	content := d.out.String()
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"" + esc(d.lang) + "\"")
	if d.rtl {
		b.WriteString(` dir="rtl"`)
	}
	b.WriteString(">\n<head>\n")
	b.WriteString("<meta charset=\"UTF-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0\">\n")
	b.WriteString("<meta name=\"generator\" content=\"aldvs\">\n")
	for _, m := range [][2]string{{"description", "description"}, {"keywords", "keywords"}, {"author", "authors"}, {"copyright", "copyright"}} {
		v := d.attrs[m[1]]
		if v == "" && m[0] == "author" {
			v = d.attrs["author"]
		}
		if v != "" {
			b.WriteString(`<meta name="` + m[0] + `" content="` + esc(v) + "\">\n")
		}
	}
	b.WriteString("<title>" + esc(d.pageTitle()) + "</title>\n")
	if err := d.styleHTML(&b); err != nil {
		return err
	}
	if fav := d.favicon(); fav != "" {
		b.WriteString(fav)
	}
	b.WriteString(d.docinfo("head"))
	if h := d.req.Options["head"]; h != "" {
		b.WriteString(h + "\n")
	}
	b.WriteString("</head>\n")
	b.WriteString(`<body class="` + esc(d.bodyClass()) + `"` + attrList("style", d.maxWidth()) + ">\n")
	if d.has("skip-link") {
		b.WriteString(`<a class="skip-link" href="#content">` + esc(firstOf(d.attrs["skip-link"], "Skip to content")) + "</a>\n")
	}
	b.WriteString(d.docinfo("header"))
	if !d.has("noheader") {
		if h := d.header(); h != "" {
			b.WriteString(h)
		}
	}
	b.WriteString(`<div id="content">` + "\n" + content + "</div>\n")
	b.WriteString(d.footer())
	b.WriteString(d.docinfo("footer"))
	b.WriteString(d.highlighterAssets())
	b.WriteString(d.scripts())
	b.WriteString("</body>\n</html>\n")
	d.result = []byte(b.String())
	return nil
}

func (d *doc) pageTitle() string {
	if t := d.attrs["title"]; t != "" {
		return t
	}
	if len(d.root.Title) > 0 {
		return strings.TrimSpace(plain(d.root.Title))
	}
	return "Untitled"
}

func (d *doc) bodyClass() string {
	dt := d.attrs["doctype"]
	if dt == "" {
		dt = "article"
	}
	class := []string{dt}
	if d.tocInHeader() {
		switch d.tocPosition() {
		case "left":
			class = append(class, "toc2", "toc-left")
		case "right":
			class = append(class, "toc2", "toc-right")
		}
	}
	class = append(class, d.attrs["docrole"], d.attrs["body-class"])
	return classes(class...)
}

func (d *doc) maxWidth() string {
	if v := d.attrs["max-width"]; v != "" {
		return "max-width: " + v + ";"
	}
	return ""
}

// header is the title, the details of the author and the revision, and the
// table of contents that goes with them.
func (d *doc) header() string {
	saved := d.out
	d.out = &strings.Builder{}
	defer func() { d.out = saved }()
	showTitle := len(d.root.Title) > 0 && !d.has("notitle")
	toc := d.tocInHeader()
	if !showTitle && !toc {
		return ""
	}
	d.w(`<div id="header">` + "\n")
	if showTitle {
		d.w("<h1>" + d.inlines(d.root.Title) + "</h1>\n")
		d.details()
	}
	if toc {
		class := "toc"
		if p := d.tocPosition(); p == "left" || p == "right" {
			class = "toc2"
		}
		d.toc(class)
	}
	d.w("</div>\n")
	return d.out.String()
}

func (d *doc) details() {
	author := strings.TrimSpace(d.attrs["author"])
	rev := d.attrs["revnumber"]
	date := d.attrs["revdate"]
	remark := d.attrs["revremark"]
	if author == "" && rev == "" && date == "" && remark == "" {
		return
	}
	d.w(`<div class="details">` + "\n")
	if author != "" {
		d.w(`<span id="author" class="author">` + esc(author) + "</span><br>\n")
		if e := d.attrs["email"]; e != "" {
			d.w(`<span id="email" class="email">` + esc(e) + "</span><br>\n")
		}
	}
	if rev != "" {
		sep := ""
		if date != "" {
			sep = ","
		}
		d.w(`<span id="revnumber">` + esc(strings.ToLower(d.label("label.version"))+" "+strings.TrimPrefix(rev, "v")) + sep + "</span>\n")
	}
	if date != "" {
		d.w(`<span id="revdate">` + esc(date) + "</span>\n")
	}
	if remark != "" {
		d.w("<br>\n" + `<span id="revremark">` + esc(remark) + "</span>\n")
	}
	d.w("</div>\n")
}

func (d *doc) footer() string {
	if d.has("nofooter") {
		return ""
	}
	var lines []string
	if v := d.attrs["revnumber"]; v != "" {
		lines = append(lines, esc(d.label("label.version")+" "+strings.TrimPrefix(v, "v")))
	}
	if v := firstOf(d.attrs["docdatetime"], d.attrs["localdatetime"]); v != "" && !d.has("last-update-label!") {
		label := firstOf(d.attrs["last-update-label"], "Last updated")
		lines = append(lines, esc(label+" "+v))
	}
	if len(lines) == 0 {
		return ""
	}
	return `<div id="footer">` + "\n" + `<div id="footer-text">` + "\n" + strings.Join(lines, "<br>\n") + "\n</div>\n</div>\n"
}

func (d *doc) favicon() string {
	if !d.has("favicon") {
		return ""
	}
	href := d.attrs["favicon"]
	if href == "" {
		href = "favicon.ico"
	}
	if d.has("data-uri") && !strings.Contains(href, "://") {
		if u := d.dataURI(href, d.root.Span); strings.HasPrefix(u, "data:") {
			return `<link rel="icon" href="` + esc(u) + "\">\n"
		}
	}
	href = d.url(href, d.root.Span)
	if href == "" {
		return ""
	}
	typ := map[string]string{".ico": "image/x-icon", ".png": "image/png", ".svg": "image/svg+xml", ".gif": "image/gif", ".jpg": "image/jpeg"}[strings.ToLower(path.Ext(href))]
	return `<link rel="icon"` + attrList("type", typ, "href", href) + ">\n"
}

// scripts are the scripts the page needs: MathJax, when the document asked for it.
func (d *doc) scripts() string {
	if !d.mathJax {
		return ""
	}
	url := firstOf(d.attrs["mathjax-url"], "https://cdn.jsdelivr.net/npm/mathjax@3/es5/tex-mml-chtml.js")
	if u := d.scriptURL(url, d.root.Span); u != "" {
		return `<script async src="` + esc(u) + `"></script>` + "\n"
	}
	return ""
}

// styleHTML writes the stylesheet of the page: the default one and the theme
// in a style element, or linked with :linkcss:; a stylesheet of the
// document replaces both; :stylesheet!: has none at all.
func (d *doc) styleHTML(b *strings.Builder) error {
	if d.unset["stylesheet"] {
		return nil
	}
	if d.has("webfonts") {
		fam := d.attrs["webfonts"]
		if fam == "" {
			fam = "Open+Sans:300,300italic,400,400italic,600,600italic%7CNoto+Serif:400,400italic,700,700italic%7CDroid+Sans+Mono:400,700"
		}
		b.WriteString(`<link rel="stylesheet" href="https://fonts.googleapis.com/css?family=` + esc(fam) + "\">\n")
	}
	if d.attrs["icons"] == "font" {
		if !d.unset["iconfont-remote"] {
			if u := d.url(firstOf(d.attrs["iconfont-cdn"], "https://cdnjs.cloudflare.com/ajax/libs/font-awesome/4.7.0/css/font-awesome.min.css"), d.root.Span); u != "" {
				b.WriteString(`<link rel="stylesheet" href="` + esc(u) + "\">\n")
			}
		} else {
			b.WriteString(`<link rel="stylesheet" href="` + esc(path.Join(d.attrs["stylesdir"], firstOf(d.attrs["iconfont-name"], "font-awesome")+".css")) + "\">\n")
		}
	}
	name := d.attrs["stylesheet"]
	css, file, copyDefault := "", "aldvs.css", true
	if name != "" {
		data, err := d.readFile(path.Join(d.attrs["stylesdir"], name))
		switch {
		case err != nil:
			d.note(render.SeverityWarning, "html.stylesheet", d.root.Span, "the stylesheet %q is not used: %v", name, err)
		case theme.CheckCSS(data) != nil:
			d.note(render.SeverityWarning, "html.stylesheet", d.root.Span, "the stylesheet %q is not used: %v", name, theme.CheckCSS(data))
		default:
			css, file, copyDefault = string(data), path.Base(name), d.has("copycss") && d.attrs["copycss"] != "!"
		}
	}
	if css == "" {
		css = defaultCSS
		if d.theme != "" {
			css += "\n" + d.theme
		}
	}
	css = strings.TrimSpace(css + "\n" + d.highlightCSS())
	if !d.has("linkcss") {
		b.WriteString("<style>\n" + css + "\n</style>\n")
		return nil
	}
	if copyDefault && !d.unset["copycss"] {
		w, err := d.host.Create(d.ctx, path.Join(d.attrs["stylesdir"], file))
		if err != nil {
			return err
		}
		if _, err := w.Write([]byte(css + "\n")); err != nil {
			_ = w.Close()
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
	}
	href := d.url(path.Join(d.attrs["stylesdir"], file), d.root.Span)
	b.WriteString(`<link rel="stylesheet" href="` + esc(href) + "\">\n")
	return nil
}
