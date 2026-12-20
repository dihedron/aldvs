// Package epub is the EPUB 3 renderer: the document as the HTML renderer
// writes it, cut into chapters and packaged (specification
// .specs/aldvs-epub.md).
package epub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/html"
)

const defaultOutput = "document.epub"

type renderer struct{}

// New returns the EPUB renderer.
func New() render.Renderer { return renderer{} }

// Info implements render.Renderer.
func (renderer) Info(context.Context) (render.Info, error) {
	return render.Info{
		Name:       "epub",
		Version:    "1",
		Extensions: []string{".epub"},
		Options: []render.OptionInfo{
			{Name: "output", Description: "name of the output file", Default: defaultOutput},
			{Name: "split", Description: "the section level at which a file is cut: 0 (one file) or 1", Default: "1"},
			{Name: "stem", Description: "how formulas are written: mathml or source", Default: "mathml"},
		},
	}, nil
}

// ThemeFormat implements render.Themer: the look of the book is the CSS of the theme, as for HTML.
func (renderer) ThemeFormat() string { return ".css" }

// capture is a host that keeps the files the HTML renderer writes (the
// pictures) instead of putting them in the destination.
type capture struct {
	render.Host
	files map[string][]byte
}

type memFile struct {
	bytes.Buffer
	done func([]byte)
}

func (f *memFile) Close() error { f.done(f.Bytes()); return nil }

func (c *capture) Create(_ context.Context, name string) (io.WriteCloser, error) {
	return &memFile{done: func(b []byte) { c.files[name] = b }}, nil
}

// Render implements render.Renderer.
func (renderer) Render(ctx context.Context, req render.Request, host render.Host) error {
	if req.Document == nil {
		return errors.New("epub: the request has no document")
	}
	level := 1
	switch v := req.Options["split"]; v {
	case "", "1":
	case "0":
		level = 0
	default:
		return fmt.Errorf("epub: the option split is %q: write 0 or 1", v)
	}
	switch v := req.Options["stem"]; v {
	case "", "mathml", "source":
	default:
		return fmt.Errorf("epub: the option stem is %q: write mathml or source", v)
	}
	cp := &capture{Host: host, files: map[string][]byte{}}
	bk, err := html.Body(ctx, req, cp)
	if err != nil {
		return err
	}
	files, err := build(ctx, req, host, bk, cp.files, level)
	if err != nil {
		return err
	}
	name := req.Options["output"]
	if name == "" {
		name = defaultOutput
	}
	w, err := host.Create(ctx, name)
	if err != nil {
		return err
	}
	if err := zipBook(w, files); err != nil {
		_ = w.Close()
		return fmt.Errorf("epub: %w", err)
	}
	return w.Close()
}

// chapter is a page of the book.
type chapter struct {
	file, title, body string
}

func report(host render.Host, sev render.Severity, code, format string, args ...any) {
	host.Report(render.Diagnostic{Severity: sev, Code: code, Message: fmt.Sprintf(format, args...)})
}

func build(ctx context.Context, req render.Request, host render.Host, bk *html.Book, pics map[string][]byte, level int) ([]file, error) {
	front, parts := split(bk.Body, level)
	var pages []chapter
	if t := strings.TrimSpace(bk.Header + front); t != "" {
		pages = append(pages, chapter{file: "title.xhtml", title: bk.Title, body: bk.Header + front})
	}
	for i, p := range parts {
		pages = append(pages, chapter{file: fmt.Sprintf("chapter-%02d.xhtml", i+1), body: p})
	}
	if strings.TrimSpace(bk.Notes) != "" {
		pages = append(pages, chapter{file: "notes.xhtml", title: bk.Attrs["footnotes-title"], body: bk.Notes})
	}
	// where each id is, so that a link to another page names its file
	where := map[string]string{}
	for _, p := range pages {
		for _, m := range idRx.FindAllStringSubmatch(p.body, -1) {
			if _, dup := where[m[1]]; !dup {
				where[m[1]] = p.file
			}
		}
	}
	titles := map[string]string{}
	for _, h := range bk.Heads {
		file := where[h.ID]
		if _, exists := titles[file]; !exists {
			titles[file] = h.Text
		}
	}
	var out []file
	var items []item
	var spine []string
	mathml := map[string]bool{}
	for i := range pages {
		p := &pages[i]
		body, cut := xhtml(p.body)
		if cut {
			report(host, render.SeverityWarning, "epub.media", "%s: audio, video and embedded frames are not in an EPUB: they are left out", p.file)
		}
		self := p.file
		body = hrefRx.ReplaceAllStringFunc(body, func(m string) string {
			id := hrefRx.FindStringSubmatch(m)[1]
			if f, ok := where[id]; ok && f != self {
				return `href="` + f + "#" + id + `"`
			}
			return m
		})
		if err := wellFormed(body); err != nil {
			return nil, fmt.Errorf("epub: %s is not well formed XML (a passthrough of the document?): %w", p.file, err)
		}
		mathml[p.file] = strings.Contains(body, "<math")
		if p.title == "" {
			var ok bool
			p.title, ok = titles[p.file]
			if !ok {
				p.title = bk.Title
			}
		}
		out = append(out, file{p.file, []byte(page(bk, p.title, body))})
		var props []string
		if mathml[p.file] {
			props = append(props, "mathml")
		}
		if strings.Contains(body, "<svg") { // a QR code, barcode or diagram
			props = append(props, "svg")
		}
		items = append(items, item{id: strings.TrimSuffix(p.file, ".xhtml"), href: p.file, mt: mediaTypes[".xhtml"], props: strings.Join(props, " ")})
		spine = append(spine, strings.TrimSuffix(p.file, ".xhtml"))
	}
	// the cover
	var cover *chapter
	if name := coverName(bk.Attrs["front-cover-image"]); name != "" {
		ref := name
		if !path.IsAbs(name) {
			if dir := bk.Attrs["imagesdir"]; dir != "" {
				ref = path.Join(dir, name)
			} else {
				ref = path.Clean(name)
			}
		}
		if !fs.ValidPath(ref) || strings.HasPrefix(ref, "META-INF/") {
			report(host, render.SeverityWarning, "epub.cover", "the cover %q is not a valid image path: it is not used", name)
		} else if data, err := readAsset(ctx, host, ref); err != nil {
			report(host, render.SeverityWarning, "epub.cover", "the cover %q is not used: %v", name, err)
		} else if _, ok := imageMediaTypes[strings.ToLower(path.Ext(ref))]; !ok {
			report(host, render.SeverityWarning, "epub.cover", "the cover %q is not a PNG, JPEG, GIF, SVG or WebP file: it is not used", name)
		} else {
			pics[ref] = data
			c := chapter{file: "cover.xhtml", title: "Cover", body: `<section epub:type="cover" class="cover"><img src="` + x(ref) + `" alt="Cover" /></section>`}
			cover = &c
			out = append(out, file{c.file, []byte(page(bk, c.title, c.body))})
			items = append(items, item{id: "cover", href: c.file, mt: mediaTypes[".xhtml"]})
			spine = append([]string{"cover"}, spine...)
			bk.Attrs["front-cover-image"] = ref
		}
	}
	// pictures
	reserved := map[string]bool{"style.css": true, "nav.xhtml": true, "toc.ncx": true, "content.opf": true, "cover.xhtml": true}
	for _, f := range out {
		reserved[f.name] = true
	}
	names := make([]string, 0, len(pics))
	for n := range pics {
		names = append(names, n)
	}
	sort.Strings(names)
	for i, n := range names {
		if !fs.ValidPath(n) || strings.HasPrefix(n, "META-INF/") || reserved[n] {
			report(host, render.SeverityWarning, "epub.image", "the picture %q uses a reserved or invalid EPUB path: it is left out", n)
			continue
		}
		mt, ok := imageMediaTypes[strings.ToLower(path.Ext(n))]
		if !ok {
			report(host, render.SeverityWarning, "epub.image", "the picture %q has no media type an EPUB takes: it is left out", n)
			continue
		}
		props := ""
		if cover != nil && n == bk.Attrs["front-cover-image"] {
			props = "cover-image"
		}
		items = append(items, item{id: "img" + strconv.Itoa(i+1), href: n, mt: mt, props: props})
		out = append(out, file{n, pics[n]})
	}
	// the table of contents
	var tree []*node
	var stack []*node
	var levels []int
	for _, h := range bk.Heads {
		f, ok := where[h.ID]
		if h.Level > bk.TocLevels || !ok || h.ID == "" {
			continue
		}
		nd := &node{text: h.Text, href: f + "#" + h.ID}
		for len(levels) > 0 && levels[len(levels)-1] >= h.Level {
			levels, stack = levels[:len(levels)-1], stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			tree = append(tree, nd)
		} else {
			stack[len(stack)-1].kids = append(stack[len(stack)-1].kids, nd)
		}
		levels, stack = append(levels, h.Level), append(stack, nd)
	}
	if len(tree) == 0 && len(pages) > 0 { // a document with no sections: its pages
		for _, p := range pages {
			if p.file != "notes.xhtml" {
				tree = append(tree, &node{text: p.title, href: p.file})
			}
		}
	}
	landmarks := ""
	if len(pages) > 0 {
		first := pages[0].file
		for _, p := range pages {
			if strings.HasPrefix(p.file, "chapter-") {
				first = p.file
				break
			}
		}
		landmarks = `  <ol>` + "\n"
		if cover != nil {
			landmarks += `    <li><a epub:type="cover" href="cover.xhtml">Cover</a></li>` + "\n"
		}
		landmarks += `    <li><a epub:type="toc" href="nav.xhtml">` + x(firstOf(bk.Attrs["toc-title"], "Table of Contents")) + "</a></li>\n"
		landmarks += `    <li><a epub:type="bodymatter" href="` + first + `">` + x(bk.Title) + "</a></li>\n  </ol>\n"
	}
	tocTitle := firstOf(bk.Attrs["toc-title"], "Table of Contents")
	navBody := "<nav epub:type=\"toc\" id=\"toc\">\n  <h1>" + x(tocTitle) + "</h1>\n" + navList(tree, "  ") + "</nav>\n" +
		"<nav epub:type=\"landmarks\" hidden=\"hidden\">\n" + landmarks + "</nav>\n"
	if err := wellFormed(navBody); err != nil {
		return nil, fmt.Errorf("epub: the navigation document is not well formed: %w", err)
	}
	nav := page(bk, tocTitle, navBody)
	n := 0
	ncx := `<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1" xml:lang="` + x(bk.Lang) + `">` + "\n" +
		`<head><meta name="dtb:uid" content="` + x(identifier(bk)) + `"/><meta name="dtb:depth" content="` + strconv.Itoa(depth(tree)) + `"/><meta name="dtb:totalPageCount" content="0"/><meta name="dtb:maxPageNumber" content="0"/></head>` + "\n" +
		"<docTitle><text>" + x(bk.Title) + "</text></docTitle>\n<navMap>\n" + ncxPoints(tree, &n, "  ") + "</navMap>\n</ncx>\n"
	out = append(out,
		file{"nav.xhtml", []byte(nav)},
		file{"toc.ncx", []byte(ncx)},
		file{"style.css", []byte(bk.CSS + "\n" + epubCSS)},
		file{"META-INF/container.xml", []byte(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">` + "\n" + `  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>` + "\n</container>\n")},
	)
	items = append(items, item{id: "nav", href: "nav.xhtml", mt: mediaTypes[".xhtml"], props: "nav"}, item{id: "ncx", href: "toc.ncx", mt: mediaTypes[".ncx"]}, item{id: "css", href: "style.css", mt: mediaTypes[".css"]})
	out = append(out, file{"content.opf", []byte(opf(bk, items, spine, len(pics) > 0))})
	// the package: the order of the files is fixed; content.opf and the rest by name
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.HasPrefix(out[i].name, "META-INF/"), strings.HasPrefix(out[j].name, "META-INF/")
		if a != b {
			return a
		}
		return out[i].name < out[j].name
	})
	return out, ctx.Err()
}

func depth(ns []*node) int {
	d := 0
	for _, n := range ns {
		d = max(d, depth(n.kids))
	}
	if len(ns) > 0 {
		d++
	}
	return d
}

func firstOf(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

func readAsset(ctx context.Context, host render.Host, ref string) ([]byte, error) {
	rc, err := host.Asset(ctx, ref)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, 64<<20))
	return data, err
}

func head(bk *html.Book, title string) string {
	dir := ""
	if bk.RTL {
		dir = ` dir="rtl"`
	}
	return `<?xml version="1.0" encoding="UTF-8"?>` + "\n<!DOCTYPE html>\n" +
		`<html` + rootNS + ` lang="` + x(bk.Lang) + `" xml:lang="` + x(bk.Lang) + `"` + dir + ">\n<head>\n<meta charset=\"utf-8\" />\n<title>" + x(title) + "</title>\n" +
		"<link rel=\"stylesheet\" type=\"text/css\" href=\"style.css\" />\n</head>\n<body>\n"
}

func page(bk *html.Book, title, body string) string {
	return head(bk, title) + body + "\n</body>\n</html>\n"
}

func identifier(bk *html.Book) string {
	if v := strings.TrimSpace(bk.Attrs["identifier"]); v != "" {
		return v
	}
	return "urn:uuid:" + uuid5(bk.Title+"\x00"+bk.Attrs["author"]+"\x00"+bk.Attrs["authors"])
}

// epubCSS is added to the style sheet: a book has no width of its own.
const epubCSS = `body { max-width: none; margin: 0; padding: 0 .5em; }
section.cover { text-align: center; } section.cover img { max-height: 100%; }
#toc, nav { margin: 0; }`

// opf is the package document.
func opf(bk *html.Book, items []item, spine []string, hasPics bool) string {
	a := bk.Attrs
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" + `<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="book-id" xml:lang="` + x(bk.Lang) + `">` + "\n")
	b.WriteString(`<metadata xmlns:dc="http://purl.org/dc/elements/1.1/">` + "\n")
	b.WriteString(`  <dc:identifier id="book-id">` + x(identifier(bk)) + "</dc:identifier>\n")
	b.WriteString("  <dc:title>" + x(bk.Title) + "</dc:title>\n")
	b.WriteString("  <dc:language>" + x(bk.Lang) + "</dc:language>\n")
	authors := a["authors"]
	if authors == "" {
		authors = a["author"]
	}
	for _, au := range strings.Split(authors, ";") {
		if i := strings.Index(au, "<"); i >= 0 { // the address is not published
			au = au[:i]
		}
		if au = strings.TrimSpace(au); au != "" {
			b.WriteString("  <dc:creator>" + x(au) + "</dc:creator>\n")
		}
	}
	for tag, key := range map[string]string{"publisher": "publisher", "description": "description", "rights": "copyright"} {
		if v := strings.TrimSpace(a[key]); v != "" {
			b.WriteString("  <dc:" + tag + ">" + x(v) + "</dc:" + tag + ">\n")
		}
	}
	for _, s := range strings.Split(a["keywords"], ",") {
		if s = strings.TrimSpace(s); s != "" {
			b.WriteString("  <dc:subject>" + x(s) + "</dc:subject>\n")
		}
	}
	b.WriteString(`  <meta property="dcterms:modified">` + modified(a) + "</meta>\n")
	b.WriteString(`  <meta property="schema:accessMode">textual</meta>` + "\n")
	if hasPics {
		b.WriteString(`  <meta property="schema:accessMode">visual</meta>` + "\n")
	}
	b.WriteString(`  <meta property="schema:accessModeSufficient">textual</meta>` + "\n" + `  <meta property="schema:accessibilityFeature">structuralNavigation</meta>` + "\n" + `  <meta property="schema:accessibilityFeature">tableOfContents</meta>` + "\n")
	b.WriteString(`  <meta property="schema:accessibilityHazard">none</meta>` + "\n" + `  <meta property="schema:accessibilitySummary">The text follows the structure of the source document.</meta>` + "\n")
	b.WriteString("</metadata>\n<manifest>\n")
	for _, it := range items {
		b.WriteString(`  <item id="` + x(it.id) + `" href="` + x(it.href) + `" media-type="` + it.mt + `"`)
		if it.props != "" {
			b.WriteString(` properties="` + it.props + `"`)
		}
		b.WriteString("/>\n")
	}
	b.WriteString("</manifest>\n<spine toc=\"ncx\"")
	if bk.RTL {
		b.WriteString(` page-progression-direction="rtl"`)
	}
	b.WriteString(">\n")
	for _, id := range spine {
		b.WriteString(`  <itemref idref="` + x(id) + `"/>` + "\n")
	}
	b.WriteString("</spine>\n</package>\n")
	return b.String()
}

// coverName is the file of :front-cover-image:, which may be written as the
// macro image:file.png[].
func coverName(v string) string {
	v = strings.TrimSpace(v)
	if rest, ok := strings.CutPrefix(v, "image:"); ok {
		v = strings.TrimPrefix(rest, ":")
		if i := strings.Index(v, "["); i >= 0 {
			v = v[:i]
		}
	}
	return v
}
