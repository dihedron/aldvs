package html

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// url checks a target before it goes into an href or a src: a script, vbscript
// or data URI is refused (T-05). A refused target is "", and one warning says so.
func (d *doc) url(target string, sp ast.Span) string {
	t := strings.ToLower(strings.Map(func(r rune) rune {
		if r <= ' ' {
			return -1 // browsers drop tabs and newlines inside a scheme
		}
		return r
	}, target))
	for _, bad := range []string{"javascript:", "vbscript:", "data:"} {
		if strings.HasPrefix(t, bad) {
			d.note(render.SeverityWarning, "html.url", sp, "the target %q is a %s URI: it is left out", target, strings.TrimSuffix(bad, ":"))
			return ""
		}
	}
	return target
}

// isRemoteURL reports whether u refers to an external host (a URI scheme or
// a protocol-relative // URL).
func isRemoteURL(u string) bool {
	t := strings.TrimSpace(u)
	if strings.HasPrefix(t, "//") {
		return true
	}
	for i := 0; i < len(t); i++ {
		switch t[i] {
		case ':':
			return i > 0
		case '/', '?', '#':
			return false
		}
	}
	return false
}

// scriptURL validates a <script src> target: dangerous schemes are refused by
// url, and remote URLs require -O allow-remote-scripts=true (AUD-02).
func (d *doc) scriptURL(target string, sp ast.Span) string {
	u := d.url(target, sp)
	if u == "" {
		return ""
	}
	if isRemoteURL(u) && !d.allowRemoteScripts {
		d.note(render.SeverityWarning, "html.script", sp, "remote script %q is not loaded without -O allow-remote-scripts=true", target)
		return ""
	}
	return u
}

// wrap puts the roles of a mark round it as a span, as Asciidoctor does.
func wrap(roles []string, inner string) string {
	if len(roles) == 0 {
		return inner
	}
	return `<span class="` + esc(strings.Join(roles, " ")) + `">` + inner + "</span>"
}

// inlines writes inlines as HTML.
func (d *doc) inlines(in ast.Inlines) string {
	var b strings.Builder
	for _, n := range in {
		switch n := n.(type) {
		case *ast.Text:
			b.WriteString(esc(n.Value))
		case *ast.Strong:
			b.WriteString(wrap(n.Roles, "<strong>"+d.inlines(n.Content)+"</strong>"))
		case *ast.Emphasis:
			b.WriteString(wrap(n.Roles, "<em>"+d.inlines(n.Content)+"</em>"))
		case *ast.Monospace:
			b.WriteString(wrap(n.Roles, "<code>"+d.inlines(n.Content)+"</code>"))
		case *ast.Mark:
			b.WriteString(wrap(n.Roles, "<mark>"+d.inlines(n.Content)+"</mark>"))
		case *ast.Superscript:
			b.WriteString(wrap(n.Roles, "<sup>"+d.inlines(n.Content)+"</sup>"))
		case *ast.Subscript:
			b.WriteString(wrap(n.Roles, "<sub>"+d.inlines(n.Content)+"</sub>"))
		case *ast.LineBreak:
			b.WriteString("<br>\n")
		case *ast.Link:
			b.WriteString(d.link(n))
		case *ast.Xref:
			b.WriteString(d.xref(n))
		case *ast.Anchor:
			b.WriteString(`<a id="` + esc(n.ID) + `"></a>`)
		case *ast.Image:
			b.WriteString(d.inlineImage(n))
		case *ast.Barcode:
			b.WriteString(d.inlineCode(n))
		case *ast.Icon:
			b.WriteString(d.inlineIcon(n))
		case *ast.Footnote:
			b.WriteString(d.footnote(n))
		case *ast.IndexTerm:
			b.WriteString(d.indexTerm(n))
		case *ast.Passthrough:
			b.WriteString(n.Value) // a passthrough is the author's own HTML (T-05)
		case *ast.Stem:
			if x, ok := n.Eqref(); ok && d.eqID[x.Ref] != "" { // a link to the equation, as <<id>>
				b.WriteString(d.xref(x))
			} else {
				b.WriteString(d.inlineMath(n))
			}
		case *ast.UI:
			b.WriteString(d.ui(n))
		default:
			d.unsupported(n.Pos(), "the inline "+n.Kind()+" is not supported and is left out")
		}
	}
	return b.String()
}

func (d *doc) link(n *ast.Link) string {
	target := d.url(n.Target, n.Span)
	content := d.inlines(n.Content)
	bare := false
	if len(n.Content) == 0 {
		content, bare = esc(n.Target), true
	}
	if target == "" {
		return content
	}
	class := ""
	if bare {
		class = "bare"
	}
	if r := n.Attributes["role"]; r != "" {
		class = classes(class, r)
	}
	w := n.Attributes["window"]
	rel := ""
	if w == "_blank" || n.Attributes["opts"] == "nofollow" {
		rel = "noopener"
	}
	return "<a" + attrList("href", target, "class", class, "target", w, "rel", rel) + ">" + content + "</a>"
}

// xref is a link to another place: of this document (#id), or of another
// (file.html#id). Without text of its own it shows what the target is.
func (d *doc) xref(n *ast.Xref) string {
	var inner string
	if t, ok := d.xrefText[n]; ok {
		inner = esc(t)
	} else {
		inner = d.inlines(n.Content)
		if len(n.Content) == 0 || len(n.Content) == 1 && isPlaceholder(n.Content[0], n.Ref) {
			switch {
			case d.eqID[n.Ref] != "":
				inner = esc(d.eqID[n.Ref])
			case d.titles[n.Ref] != "":
				inner = esc(d.titles[n.Ref])
			case n.Ref != "":
				inner = esc("[" + n.Ref + "]")
			default:
				inner = esc(n.Target)
			}
		}
	}
	href := ""
	switch {
	case n.File != "":
		href = d.url(d.docLink(n.File, n.Ref), n.Span)
		if href == "" {
			return inner
		}
	case n.Ref != "":
		href = "#" + n.Ref
	default:
		return inner
	}
	return `<a href="` + esc(href) + `">` + inner + "</a>"
}

func isPlaceholder(n ast.Inline, ref string) bool {
	t, ok := n.(*ast.Text)
	return ok && ref != "" && t.Value == "["+ref+"]"
}

// docLink is a link to another document: .adoc becomes the output suffix.
func (d *doc) docLink(file, id string) string {
	suffix := d.attrs["outfilesuffix"]
	if suffix == "" {
		suffix = ".html"
	}
	for _, ext := range []string{".adoc", ".asciidoc", ".adox", ".asc"} {
		if strings.HasSuffix(file, ext) {
			file = strings.TrimSuffix(file, ext) + suffix
		}
	}
	if id != "" {
		file += "#" + id
	}
	return file
}

func (d *doc) inlineIcon(n *ast.Icon) string {
	switch d.attrs["icons"] {
	case "font":
		return `<span class="icon"><i class="fa fa-` + esc(n.Name) + `"` + attrList("title", n.Attributes["title"]) + "></i></span>"
	case "":
		if !d.has("icons") {
			return `<span class="icon">[` + esc(n.Name) + `]</span>`
		}
	}
	ext := d.attrs["icontype"]
	if ext == "" {
		ext = "png"
	}
	src := d.attrs["iconsdir"]
	if src == "" {
		src = "./images/icons"
	}
	imgSrc := d.url(strings.TrimRight(src, "/")+"/"+n.Name+"."+ext, n.Span)
	if imgSrc == "" {
		return `<span class="icon">[` + esc(n.Name) + `]</span>`
	}
	return `<span class="icon"><img src="` + esc(imgSrc) + `" alt="` + esc(n.Name) + `"></span>`
}

// icon is the mark of an admonition: its name, an image or an icon font.
func (d *doc) icon(kind, label string) string {
	switch d.attrs["icons"] {
	case "font":
		return `<i class="fa icon-` + kind + `" title="` + esc(label) + `"></i>`
	case "emoji":
		return `<span class="icon-emoji" title="` + esc(label) + `">` + map[string]string{
			"note": "&#8505;&#65039;", "tip": "&#128161;", "important": "&#10071;", "warning": "&#9888;&#65039;", "caution": "&#128293;",
		}[kind] + "</span>"
	}
	if d.has("icons") {
		ext := d.attrs["icontype"]
		if ext == "" {
			ext = "png"
		}
		dir := d.attrs["iconsdir"]
		if dir == "" {
			dir = "./images/icons"
		}
		if imgSrc := d.url(strings.TrimRight(dir, "/")+"/"+kind+"."+ext, d.root.Span); imgSrc != "" {
			return `<img src="` + esc(imgSrc) + `" alt="` + esc(label) + `">`
		}
	}
	return `<div class="title">` + esc(label) + "</div>"
}

func (d *doc) ui(n *ast.UI) string {
	switch n.Name {
	case "kbd":
		keys := make([]string, len(n.Items))
		for i, k := range n.Items {
			keys[i] = "<kbd>" + esc(k) + "</kbd>"
		}
		if len(keys) == 1 {
			return keys[0]
		}
		return `<span class="keyseq">` + strings.Join(keys, "+") + "</span>"
	case "btn":
		return `<b class="button">` + esc(strings.Join(n.Items, " ")) + "</b>"
	}
	var b strings.Builder
	b.WriteString(`<span class="menuseq">`)
	for i, it := range n.Items {
		cls := "submenu"
		switch {
		case i == 0:
			cls = "menu"
		case i == len(n.Items)-1:
			cls = "menuitem"
		}
		if i > 0 {
			b.WriteString(`&#160;<b class="caret">&#8250;</b> `)
		}
		b.WriteString(`<b class="` + cls + `">` + esc(it) + "</b>")
	}
	b.WriteString("</span>")
	return b.String()
}

// footnote writes the mark of a footnote. A second reference to a footnote
// that has an id is a link to the first one's note.
func (d *doc) footnote(n *ast.Footnote) string {
	if n.ID != "" {
		if nt, ok := d.noteByID[n.ID]; ok {
			nt.refs++
			return `<sup class="footnoteref">[<a class="footnote" href="#_footnotedef_` + strconv.Itoa(nt.n) + `" title="View footnote.">` + strconv.Itoa(nt.n) + "</a>]</sup>"
		}
	}
	blk := d.blockNotes[n.ID]
	if n.ID != "" && blk == nil && len(n.Content) == 0 {
		d.note(render.SeverityWarning, "html.footnote", n.Span, "the footnote %q has no text: it is left out", n.ID)
		return ""
	}
	nt := &note{n: len(d.notes) + 1, id: n.ID, content: n.Content, refs: 1}
	if blk != nil && len(n.Content) == 0 {
		nt.blocks = blk.Blocks
	}
	d.notes = append(d.notes, nt)
	if n.ID != "" {
		d.noteByID[n.ID] = nt
	}
	num := strconv.Itoa(nt.n)
	return `<sup class="footnote"` + attrList("id", "_footnoteref_"+num) + `>[<a class="footnote" href="#_footnotedef_` + num + `" title="View footnote.">` + num + "</a>]</sup>"
}

// footnotes writes the notes at the end of the page.
func (d *doc) footnotes() {
	if len(d.notes) == 0 {
		return
	}
	d.w(`<div id="footnotes">` + "\n<hr>\n")
	for i := 0; i < len(d.notes); i++ { // a note may hold a block with a footnote
		nt := d.notes[i]
		num := strconv.Itoa(nt.n)
		d.w(`<div class="footnote" id="_footnotedef_` + num + `">` + "\n" + `<a href="#_footnoteref_` + num + `">` + num + "</a>. ")
		if nt.blocks != nil {
			d.w("\n")
			_ = d.blocks(nt.blocks)
		} else {
			d.w(d.inlines(nt.content))
		}
		d.w("\n</div>\n")
	}
	d.w("</div>\n")
}

// indexTerm marks a place for the index: an anchor, and for a visible term its text too.
func (d *doc) indexTerm(n *ast.IndexTerm) string {
	if len(n.Terms) == 0 || strings.TrimSpace(n.Terms[0]) == "" {
		return ""
	}
	d.termN++
	id := "_indexterm_" + strconv.Itoa(d.termN)
	t := d.terms[n.Terms[0]]
	if t == nil {
		t = &term{subs: map[string][]string{}}
		d.terms[n.Terms[0]] = t
	}
	if len(n.Terms) > 1 && strings.TrimSpace(n.Terms[1]) != "" {
		t.subs[n.Terms[1]] = append(t.subs[n.Terms[1]], id)
	} else {
		t.anchors = append(t.anchors, id)
	}
	anchor := `<a id="` + id + `"></a>`
	if n.Visible {
		return esc(n.Terms[0]) + anchor
	}
	return anchor
}
