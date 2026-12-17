package docx

import (
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// style is what the inlines around a run ask of it.
type style struct {
	bold, italic, mono, mark, sup, sub, under, strike, link, verse bool
}

func (s style) props(rtl bool) string {
	var b strings.Builder
	switch {
	case s.link:
		b.WriteString(`<w:rStyle w:val="Hyperlink"/>`)
	case s.mono:
		b.WriteString(`<w:rStyle w:val="Code"/>`)
	}
	if s.bold {
		b.WriteString(`<w:b/><w:bCs/>`)
	}
	if s.italic {
		b.WriteString(`<w:i/><w:iCs/>`)
	}
	if s.strike {
		b.WriteString(`<w:strike/>`)
	}
	if s.mark {
		b.WriteString(`<w:highlight w:val="yellow"/>`)
	}
	if s.under && !s.link {
		b.WriteString(`<w:u w:val="single"/>`)
	}
	switch {
	case s.sup:
		b.WriteString(`<w:vertAlign w:val="superscript"/>`)
	case s.sub:
		b.WriteString(`<w:vertAlign w:val="subscript"/>`)
	}
	if rtl && !s.mono {
		b.WriteString(`<w:rtl/>`)
	}
	return b.String()
}

func (s style) roles(roles []string) style {
	for _, r := range roles {
		switch r {
		case "underline":
			s.under = true
		case "line-through":
			s.strike = true
		case "highlight":
			s.mark = true
		}
	}
	return s
}

// text is a run of text. A newline in the source is a space, as in a
// paragraph, but a line break in verse.
func (d *doc) text(v string, s style) string {
	if v == "" {
		return ""
	}
	if s.verse {
		var b strings.Builder
		for i, line := range strings.Split(v, "\n") {
			if i > 0 {
				b.WriteString(run(s.props(d.rtl), `<w:br/>`))
			}
			if line != "" {
				b.WriteString(run(s.props(d.rtl), t(line)))
			}
		}
		return b.String()
	}
	return run(s.props(d.rtl), t(strings.ReplaceAll(v, "\n", " ")))
}

// runs writes inlines as the runs of a paragraph.
func (d *doc) runs(in ast.Inlines, s style) string {
	var b strings.Builder
	for _, n := range in {
		switch n := n.(type) {
		case *ast.Text:
			b.WriteString(d.text(n.Value, s))
		case *ast.Strong:
			t := s.roles(n.Roles)
			t.bold = true
			b.WriteString(d.runs(n.Content, t))
		case *ast.Emphasis:
			t := s.roles(n.Roles)
			t.italic = true
			b.WriteString(d.runs(n.Content, t))
		case *ast.Monospace:
			t := s.roles(n.Roles)
			t.mono = true
			b.WriteString(d.runs(n.Content, t))
		case *ast.Mark:
			t := s.roles(n.Roles)
			t.mark = true
			b.WriteString(d.runs(n.Content, t))
		case *ast.Superscript:
			t := s.roles(n.Roles)
			t.sup, t.sub = true, false
			b.WriteString(d.runs(n.Content, t))
		case *ast.Subscript:
			t := s.roles(n.Roles)
			t.sub, t.sup = true, false
			b.WriteString(d.runs(n.Content, t))
		case *ast.LineBreak:
			b.WriteString(run("", `<w:br/>`))
		case *ast.Link:
			b.WriteString(d.link(n, s))
		case *ast.Xref:
			b.WriteString(d.xref(n, s))
		case *ast.Anchor:
			b.WriteString(d.bookmark(d.bookmarkOf(n.ID), ""))
		case *ast.Image:
			b.WriteString(d.image(n.Target, n.Alt, n.Attributes, n.Span))
		case *ast.Barcode:
			b.WriteString(d.inlineCode(n, s))
		case *ast.Icon:
			b.WriteString(d.text("["+n.Name+"]", s))
		case *ast.Footnote:
			b.WriteString(d.footnote(n))
		case *ast.IndexTerm:
			b.WriteString(d.indexTerm(n, s))
		case *ast.Passthrough:
			b.WriteString(d.text(n.Value, s))
		case *ast.Stem:
			if x, ok := n.Eqref(); ok && d.eqID[x.Ref] != "" { // a link to the equation, as <<id>>
				b.WriteString(d.xref(x, s))
			} else {
				b.WriteString(d.inlineMath(n))
			}
		case *ast.UI:
			b.WriteString(d.ui(n, s))
		default:
			d.unsupported(n.Pos(), "the inline "+n.Kind()+" is not supported and is left out")
		}
	}
	return b.String()
}

func (d *doc) link(n *ast.Link, s style) string {
	content := n.Content
	if len(content) == 0 {
		content = ast.Inlines{&ast.Text{Value: n.Target}}
	}
	s.link = true
	inner := d.runs(content, s)
	if strings.HasPrefix(n.Target, "#") && d.bmByID[n.Target[1:]] != "" {
		return `<w:hyperlink w:anchor="` + d.bmByID[n.Target[1:]] + `" w:history="1">` + inner + `</w:hyperlink>`
	}
	return `<w:hyperlink r:id="` + d.rels.add("hyperlink", n.Target, true) + `" w:history="1">` + inner + `</w:hyperlink>`
}

func (d *doc) xref(n *ast.Xref, s style) string {
	content := n.Content
	if t, ok := d.xrefText[n]; ok {
		content = ast.Inlines{&ast.Text{Span: n.Span, Value: t}}
	} else if label, ok := d.eqID[n.Ref]; ok && len(content) == 1 {
		if tx, isText := content[0].(*ast.Text); isText && tx.Value == "["+n.Ref+"]" {
			content = ast.Inlines{&ast.Text{Value: label}}
		}
	}
	if len(content) == 0 {
		content = ast.Inlines{&ast.Text{Value: n.Target}}
	}
	name, ok := d.bmByID[n.Ref]
	if n.Ref == "" || !ok {
		return d.runs(content, s)
	}
	s.link = true
	return `<w:hyperlink w:anchor="` + name + `" w:history="1">` + d.runs(content, s) + `</w:hyperlink>`
}

// bookmark wraps runs in a bookmark; with no runs it is a point.
func (d *doc) bookmark(name, inner string) string {
	d.bmID++
	id := itoa(d.bmID)
	return `<w:bookmarkStart w:id="` + id + `" w:name="` + name + `"/>` + inner + `<w:bookmarkEnd w:id="` + id + `"/>`
}

// field is a complex field with a result that is shown until Word updates it.
func field(instr, result string) string {
	return `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> ` + esc(instr) + ` </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r>` + result + `<w:r><w:fldChar w:fldCharType="end"/></w:r>`
}

// indexTerm marks a place for the index: a hidden entry (XE field), and for
// a visible term its text too.
func (d *doc) indexTerm(n *ast.IndexTerm, s style) string {
	if len(n.Terms) == 0 {
		return ""
	}
	entry := strings.ReplaceAll(strings.Join(n.Terms, ":"), `"`, `\"`)
	xe := `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> XE "` + esc(entry) + `" </w:instrText></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
	if n.Visible {
		return d.text(n.Terms[0], s) + xe
	}
	return xe
}

// ui is kbd:[], btn:[] and menu:[].
func (d *doc) ui(n *ast.UI, s style) string {
	var v string
	switch n.Name {
	case "kbd":
		v = strings.Join(n.Items, "+")
		s.mono = true
	case "btn":
		v = "[" + strings.Join(n.Items, " ") + "]"
		s.bold = true
	default:
		v = strings.Join(n.Items, " › ")
		s.bold = true
	}
	return d.text(v, s)
}

// footnote writes the mark of a footnote and the footnote itself. A second
// reference to a footnote that has an id is a cross-reference to the first.
func (d *doc) footnote(n *ast.Footnote) string {
	mark := `<w:rPr><w:rStyle w:val="FootnoteReference"/></w:rPr>`
	if bm, ok := d.noteRef[n.ID]; ok && n.ID != "" {
		return field("NOTEREF "+bm+" \\f \\h", `<w:r>`+mark+t(itoa(n.Number))+`</w:r>`)
	}
	blk := d.blockNotes[n.ID]
	if n.ID != "" && blk == nil && len(n.Content) == 0 {
		d.note(render.SeverityWarning, "docx.footnote", n.Span, "the footnote %q has no text: it is left out", n.ID)
		return ""
	}
	d.noteN++
	id := itoa(d.noteN)
	ref := `<w:r>` + mark + `<w:footnoteReference w:id="` + id + `"/></w:r>`
	if n.ID != "" {
		d.bmN++
		name := "_RefNote" + itoa(d.bmN)
		d.bmUsed[name] = true
		d.noteRef[n.ID] = name
		ref = d.bookmark(name, ref)
	}
	selfMark := `<w:r>` + mark + `<w:footnoteRef/></w:r>`
	var body string
	if blk != nil && len(n.Content) == 0 {
		body = d.inNote(func() { d.first = selfMark + run("", t(" ")); _ = d.blocks(blk.Blocks) })
	} else {
		rels := d.rels
		d.rels = d.noteR // a picture in the note is related to the footnotes part
		runs := d.runs(n.Content, style{})
		d.rels = rels
		body = `<w:p><w:pPr><w:pStyle w:val="FootnoteText"/>` + d.bidi() + `</w:pPr>` + selfMark + run("", t(" ")) + runs + `</w:p>`
	}
	d.notes.WriteString(`<w:footnote w:id="` + id + `">` + body + `</w:footnote>`)
	return ref
}

// inNote runs fn with the output going to a string, the relationships of the
// footnotes and no list or box round it, and returns what it wrote.
func (d *doc) inNote(fn func()) string {
	out, rels, indent, rind, box, pending, first, mode, pd, vs := d.out, d.rels, d.indent, d.rind, d.box, d.pending, d.first, d.noteMode, d.pdefault, d.verse
	var sb strings.Builder
	d.out, d.rels, d.indent, d.rind, d.box, d.pending, d.first, d.noteMode, d.pdefault, d.verse = &sb, d.noteR, 0, 0, nil, "", "", true, "", false
	fn()
	if d.first != "" { // no paragraph took it: a footnote needs at least one
		sb.WriteString(`<w:p><w:pPr><w:pStyle w:val="FootnoteText"/></w:pPr>` + d.first + `</w:p>`)
	}
	d.out, d.rels, d.indent, d.rind, d.box, d.pending, d.first, d.noteMode, d.pdefault, d.verse = out, rels, indent, rind, box, pending, first, mode, pd, vs
	return sb.String()
}
