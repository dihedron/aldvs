package html

import (
	"context"
	"maps"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/render"
)

// Head is a section heading of the document, for a table of contents.
type Head struct {
	Level int
	Text  string
	ID    string
}

// Book is what the EPUB renderer takes from this one: the document as HTML
// in its parts, to be cut into chapters and packaged
// (specification .specs/aldvs-epub.md).
type Book struct {
	Title     string
	Lang      string
	RTL       bool
	Attrs     map[string]string
	Header    string // the title block
	Body      string // the content, without the footnotes
	Notes     string // the footnotes
	Heads     []Head
	TocLevels int
	CSS       string // the default stylesheet, the look of the theme, the colours of code
}

// Body writes the document with the HTML renderer's rules and gives it in its
// parts. The pictures are written through the host with the option
// copy-images, so that the caller gets them; the table of contents of the
// page is not written (an EPUB has its navigation document).
func Body(ctx context.Context, req render.Request, host render.Host) (*Book, error) {
	opts := maps.Clone(req.Options)
	if opts == nil {
		opts = map[string]string{}
	}
	opts["copy-images"], opts["admonition"] = "true", "div"
	if opts["stem"] == "mathjax" {
		opts["stem"] = "mathml"
	}
	req.Options = opts
	attrs := maps.Clone(req.Document.Attributes)
	if attrs == nil {
		attrs = map[string]string{}
	}
	doc := *req.Document
	doc.Attributes = attrs
	req.Document = &doc
	levels := 2
	if n, err := strconv.Atoi(attrs["toclevels"]); err == nil && n >= 1 {
		levels = n
	}
	for _, k := range []string{"toc", "icons", "webfonts", "linkcss", "data-uri", "source-highlighter", "skip-link"} {
		delete(attrs, k) // a script, a web font, a table of contents of the page: not in a book
	}
	d, err := newDoc(ctx, req, host)
	if err != nil {
		return nil, err
	}
	d.collect()
	if err := d.content(); err != nil {
		return nil, err
	}
	b := &Book{Title: d.pageTitle(), Lang: d.lang, RTL: d.rtl, Attrs: attrs, Body: d.out.String(), TocLevels: levels}
	d.out = &strings.Builder{}
	d.footnotes()
	b.Notes = d.out.String()
	b.Header = d.header()
	for _, h := range d.heads {
		b.Heads = append(b.Heads, Head{Level: h.level, Text: h.text, ID: h.id})
	}
	b.CSS = strings.TrimSpace(defaultCSS + "\n" + d.theme + "\n" + d.highlightCSS())
	return b, d.ctx.Err()
}
