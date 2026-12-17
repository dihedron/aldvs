package docx

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render/common"
)

// boxCtx is what a block that has a frame or a bar gives the paragraphs in it.
type boxCtx struct {
	border, shd string
	left, right int // the room the frame takes, in twips
}

// pOpts are what one paragraph asks beyond its style.
type pOpts struct {
	style      string
	keepNext   bool
	pageBefore bool
	num        string // numPr
	left, hang int    // the margin and the hanging of a list item, in twips; left is added to the indent
	jc         string
	sect       string
	ltr        bool // the paragraph reads left to right in a document that does not
	spacing    string
	tabs       string
}

func (d *doc) emit(s string) { d.out.WriteString(s) }

// para writes a paragraph. The bookmark waiting for a paragraph and the mark
// of a footnote that waits for its first paragraph are put in it.
func (d *doc) para(o pOpts, content string) {
	if d.pending != "" {
		content = d.bookmark(d.pending, content)
		d.pending = ""
	}
	if d.first != "" {
		content = d.first + content
		d.first = ""
	}
	style := o.style
	if style == "" {
		style = d.pdefault
	}
	if style == "" && d.noteMode {
		style = "FootnoteText"
	}
	var b strings.Builder
	if style != "" {
		b.WriteString(`<w:pStyle w:val="` + style + `"/>`)
	}
	if o.keepNext {
		b.WriteString(`<w:keepNext/>`)
	}
	if o.pageBefore {
		b.WriteString(`<w:pageBreakBefore/>`)
	}
	b.WriteString(o.num)
	left, right := d.indent+o.left, d.rind
	if n := len(d.box); n > 0 && o.style != "Listing" {
		b.WriteString(d.box[n-1].border + d.box[n-1].shd)
	}
	b.WriteString(o.tabs)
	if d.rtl && !o.ltr {
		b.WriteString(`<w:bidi/>`)
	}
	b.WriteString(o.spacing)
	if left > 0 || right > 0 || o.hang > 0 {
		b.WriteString(`<w:ind w:left="` + itoa(left) + `" w:right="` + itoa(right) + `"`)
		if o.hang > 0 {
			b.WriteString(` w:hanging="` + itoa(o.hang) + `"`)
		}
		b.WriteString(`/>`)
	}
	jc := o.jc
	if jc == "" && style == "" && d.cell == 0 { // a paragraph of the text: the theme says how it is set
		jc = d.bodyAlign()
	}
	if jc != "" {
		b.WriteString(`<w:jc w:val="` + jc + `"/>`)
	}
	b.WriteString(o.sect)
	if b.Len() > 0 {
		d.emit(`<w:p><w:pPr>` + b.String() + `</w:pPr>` + content + `</w:p>`)
	} else {
		d.emit(`<w:p>` + content + `</w:p>`)
	}
}

// bodyAlign is the alignment the theme gives the paragraphs of the text, in the
// words of Word: "" for the start of the line.
func (d *doc) bodyAlign() string {
	switch d.look.align {
	case "justify":
		return "both"
	case "center":
		return "center"
	case "right":
		return d.endAlign()
	}
	return ""
}

// withBox sets blocks in a frame or beside a bar.
func (d *doc) withBox(c boxCtx, fn func()) {
	d.box = append(d.box, c)
	d.indent += c.left
	d.rind += c.right
	fn()
	d.indent -= c.left
	d.rind -= c.right
	d.box = d.box[:len(d.box)-1]
}

// withIndent sets blocks further in.
func (d *doc) withIndent(n int, fn func()) {
	d.indent += n
	fn()
	d.indent -= n
}

func (d *doc) build() error {
	d.collect()
	d.front()
	if err := d.blocks(d.root.Blocks); err != nil {
		return err
	}
	return d.ctx.Err()
}

// front is the title, the author and the revision line, and the table of
// contents that goes after them.
func (d *doc) front() {
	if len(d.root.Title) > 0 {
		d.para(pOpts{style: "Title"}, d.runs(d.root.Title, style{}))
		if a := strings.TrimSpace(d.attrs["author"]); a != "" {
			d.para(pOpts{style: "Subtitle"}, d.text(a, style{}))
		}
		var rev []string
		if v := d.attrs["revnumber"]; v != "" {
			rev = append(rev, "v"+strings.TrimPrefix(v, "v"))
		}
		if v := d.attrs["revdate"]; v != "" {
			rev = append(rev, v)
		}
		if len(rev) > 0 {
			line := strings.Join(rev, ", ")
			if v := d.attrs["revremark"]; v != "" {
				line += ": " + v
			}
			d.para(pOpts{style: "Subtitle"}, d.text(line, style{}))
		}
	}
	if _, ok := d.attrs["toc"]; ok && d.attrs["toc-placement"] != "macro" {
		d.tocBlock()
	}
}

func (d *doc) blocks(bs ast.Blocks) error {
	for _, b := range bs {
		if err := d.ctx.Err(); err != nil {
			return err
		}
		if d.err != nil {
			return d.err
		}
		d.block(b)
		if d.err != nil {
			return d.err
		}
	}
	return d.err
}

// ownTitle tells whether a block sets its own title: a heading, a caption, a
// title inside a frame.
func ownTitle(b ast.Block) bool {
	switch b := b.(type) {
	case *ast.Section, *ast.Table:
		return true
	case *ast.Macro:
		return b.Name == "image"
	case *ast.BlockNode:
		return b.Name == "example" || b.Name == "sidebar"
	}
	return false
}

func (d *doc) block(b ast.Block) {
	if m := meta(b); m != nil {
		if name := d.anchors[b]; name != "" {
			d.pending = name
		}
		if len(m.Title) > 0 && !ownTitle(b) {
			d.para(pOpts{style: "BlockTitle", keepNext: true}, d.runs(m.Title, style{}))
		}
	}
	switch b := b.(type) {
	case *ast.Section:
		d.section(b)
	case *ast.Paragraph:
		st := d.base
		st.verse = d.verse
		jc := d.paragraphAlign(b.Roles)
		if jc == "" {
			jc = d.cellAlign
		}
		d.para(pOpts{jc: jc}, d.runs(b.Content, st))
	case *ast.BlockNode:
		d.blockNode(b)
	case *ast.List:
		d.list(b)
	case *ast.Break:
		if b.Variant == "page" {
			d.para(pOpts{}, run("", `<w:br w:type="page"/>`))
		} else {
			d.para(pOpts{style: "ThematicBreak"}, "")
		}
	case *ast.Macro:
		d.macro(b)
	case *ast.Table:
		d.table(b)
	default:
		d.unsupported(b.Pos(), "a "+b.Kind()+" is not supported and is left out")
	}
	d.pending = "" // a block that wrote no paragraph leaves nothing behind
}

// paragraphAlign is the alignment a role asks for. Word reads left and
// right as start and end in a paragraph that runs right to left.
func (d *doc) paragraphAlign(roles []string) string {
	for _, r := range roles {
		switch r {
		case "text-center":
			return "center"
		case "text-justify":
			return "both"
		case "text-right":
			return d.endAlign()
		case "text-left":
			if d.rtl {
				return "right"
			}
			return "left"
		}
	}
	return ""
}

func (d *doc) section(s *ast.Section) {
	title := d.runs(s.Title, style{})
	if n := d.secNum[s]; n != "" {
		title = run("", t(strings.TrimSpace(n)+" ")) + title
	}
	o := pOpts{style: "Heading" + itoa(min(max(s.Level, 1), 6)), keepNext: true}
	if common.Discrete(s) {
		o.style = "Discrete"
	} else if d.attrs["doctype"] == "book" && s.Level <= 1 {
		o.pageBefore = true
	}
	d.para(o, title)
	if s.Style == "index" {
		d.indexBlock()
	}
	_ = d.blocks(s.Blocks)
}

func (d *doc) blockNode(b *ast.BlockNode) {
	if barcode.IsBlock(b.Name, b.Style) && d.codeBlock(b) {
		return
	}
	if isPikchr(b) && d.pikchrBlock(b) {
		return
	}
	switch b.Name {
	case "stem":
		d.formulaBlock(b)
	case "listing", "literal", "pass":
		lang := ""
		if b.Name == "listing" {
			lang = b.Attributes["language"]
		}
		d.code(b.Lines, lang, b.Span)
	case "admonition":
		d.admonition(b)
	case "sidebar":
		d.withBox(boxCtx{border: frame("BFBFBF"), shd: shade("F2F2F2"), left: 170, right: 170}, func() {
			if len(b.Title) > 0 {
				d.para(pOpts{style: "BlockTitle", keepNext: true}, d.runs(b.Title, style{}))
			}
			_ = d.blocks(b.Blocks)
		})
	case "example":
		d.withBox(boxCtx{border: bar("7F7F7F", 18), shd: shade("F8F8F8"), left: 340}, func() {
			if len(b.Title) > 0 {
				d.captionPara("caption.example", "Example", &d.ex, b.Title, "BlockTitle", "", true)
			}
			_ = d.blocks(b.Blocks)
		})
	case "quote", "verse":
		d.quote(b)
	case "open":
		switch b.Style {
		case "footnote": // set at the foot of the page, where footnote:id[] refers to it
			return
		case "signatures":
			d.signaturesBlock(b)
			return
		}
		_ = d.blocks(b.Blocks)
	default:
		d.unsupported(b.Span, "the "+b.Name+" block is not supported: its content is shown")
		_ = d.blocks(b.Blocks)
	}
}

func frame(color string) string {
	s := `<w:pBdr>`
	for _, side := range []string{"top", "left", "bottom", "right"} {
		s += `<w:` + side + ` w:val="single" w:sz="4" w:space="4" w:color="` + color + `"/>`
	}
	return s + `</w:pBdr>`
}

func bar(color string, size int) string {
	return `<w:pBdr><w:left w:val="single" w:sz="` + itoa(size) + `" w:space="8" w:color="` + color + `"/></w:pBdr>`
}

func shade(fill string) string {
	return `<w:shd w:val="clear" w:color="auto" w:fill="` + fill + `"/>`
}

// code is a listing: a paragraph for each line, in a frame that Word joins,
// coloured by the highlight style of the theme when the block names a language.
func (d *doc) code(text, lang string, sp ast.Span) {
	text = strings.TrimRight(text, "\n")
	for _, line := range d.codeLines(text, lang, sp) {
		d.para(pOpts{style: "Listing", ltr: true}, pieceRuns(line))
	}
}

func (d *doc) admonition(b *ast.BlockNode) {
	kind := strings.ToUpper(b.Style)
	col := d.look.colour["note"]
	for _, k := range admonitions {
		if strings.ToUpper(k) == kind {
			col = d.look.colour[strings.ToLower(k)]
		}
	}
	if kind == "" {
		kind = "NOTE"
	}
	label := d.label("admonition." + strings.ToLower(kind))
	d.withBox(boxCtx{border: bar(col, 24), left: 340}, func() {
		d.first = run(style{bold: true}.props(d.rtl), t(label+": "))
		_ = d.blocks(b.Blocks)
		d.first = ""
	})
}

func (d *doc) quote(b *ast.BlockNode) {
	prev, pv := d.pdefault, d.verse
	d.pdefault, d.verse = "Quote", b.Name == "verse"
	if d.verse {
		d.pdefault = "Verse"
	}
	_ = d.blocks(b.Blocks)
	d.pdefault, d.verse = prev, pv
	who, from := b.Attributes["attribution"], b.Attributes["citetitle"]
	if who != "" || from != "" {
		line := "— " + who
		if who != "" && from != "" {
			line += ", "
		}
		d.para(pOpts{style: "QuoteAttribution"}, run("", t(line+from)))
	}
}

func (d *doc) macro(m *ast.Macro) {
	switch m.Name {
	case "image":
		d.imageBlock(m)
	case "signature":
		d.signatureBlock(m)
	case "toc":
		if _, ok := d.attrs["toc"]; ok {
			d.tocBlock()
		}
	case "lof":
		d.listBlock("title.lof", "Figure", d.figs)
	case "lot":
		d.listBlock("title.lot", "Table", d.tabs)
	case "index": // an extension of aldvs
		d.indexBlock()
	case "pagebreak-odd": // an extension of aldvs: what follows starts a right-hand page
		d.para(pOpts{sect: d.sectPr()}, "")
		d.sectType = "oddPage"
	case "audio", "video":
		text := m.Name + ": " + m.Target
		d.para(pOpts{}, `<w:hyperlink r:id="`+d.rels.add("hyperlink", m.Target, true)+`" w:history="1">`+d.text(text, style{link: true})+`</w:hyperlink>`)
	default:
		d.unsupported(m.Span, "the macro "+m.Name+" is not supported and is left out")
	}
}

// captionPara is a caption: the label, the number of its sequence, a point
// and the title. A document that unsets the label has the title alone.
func (d *doc) captionPara(key, seq string, n *int, title ast.Inlines, pstyle, jc string, keep bool) {
	var pre string
	if !d.isUnset(key) {
		*n++
		pre = run("", t(d.label(key)+" ")) + `<w:fldSimple w:instr=" SEQ ` + seq + ` \* ARABIC "><w:r>` + t(strconv.Itoa(*n)) + `</w:r></w:fldSimple>` + run("", t(". "))
	}
	d.para(pOpts{style: pstyle, jc: jc, keepNext: keep}, pre+d.runs(title, style{}))
}
