package html

import (
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render/common"
)

func (d *doc) w(s string) { d.out.WriteString(s) }

// build writes the content, the footnotes and the page round them.
func (d *doc) build() error {
	d.collect()
	if err := d.content(); err != nil {
		return err
	}
	if err := d.page(); err != nil {
		return err
	}
	if d.err != nil {
		return d.err
	}
	return d.ctx.Err()
}

// content writes the blocks of the document into d.out. The text before the
// first section is the preamble, when the document has a title and sections.
func (d *doc) content() error {
	blocks := d.root.Blocks
	pre := 0
	if len(d.root.Title) > 0 {
		for pre < len(blocks) {
			if _, ok := blocks[pre].(*ast.Section); ok {
				break
			}
			pre++
		}
		if pre == len(blocks) {
			pre = 0
		}
	}
	if pre > 0 {
		d.w(`<div id="preamble">` + "\n" + `<div class="sectionbody">` + "\n")
		if err := d.blocks(blocks[:pre]); err != nil {
			return err
		}
		d.w("</div>\n")
		if d.tocAt("preamble") {
			d.toc("toc")
		}
		d.w("</div>\n")
		blocks = blocks[pre:]
	}
	return d.blocks(blocks)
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

// open starts the div of a block: its class names and id, and its roles.
func (d *doc) open(b ast.Block, class string) {
	m := meta(b)
	var id string
	var roles []string
	if m != nil {
		id, roles = d.ids[b], m.Roles
	}
	d.w("<div" + attrList("id", id, "class", classes(append([]string{class}, roles...)...)) + ">\n")
}

// title writes the title of a block above its content.
func (d *doc) title(b ast.Block) {
	if m := meta(b); m != nil && len(m.Title) > 0 {
		d.w(`<div class="title">` + d.inlines(m.Title) + "</div>\n")
	}
}

func (d *doc) block(b ast.Block) {
	switch b := b.(type) {
	case *ast.Section:
		d.section(b)
	case *ast.Paragraph:
		d.paragraph(b)
	case *ast.BlockNode:
		d.blockNode(b)
	case *ast.List:
		d.list(b)
	case *ast.Break:
		if b.Variant == "page" {
			d.w(`<div style="page-break-after: always" class="page-break"></div>` + "\n")
		} else {
			d.w("<hr>\n")
		}
	case *ast.Macro:
		d.macro(b)
	case *ast.Table:
		d.table(b)
	default:
		d.unsupported(b.Pos(), "a "+b.Kind()+" is not supported and is left out")
	}
}

func (d *doc) paragraph(p *ast.Paragraph) {
	d.open(p, "paragraph")
	d.title(p)
	d.w("<p>" + d.inlines(p.Content) + "</p>\n</div>\n")
}

func (d *doc) section(s *ast.Section) {
	level := min(max(s.Level, 0), 5)
	title := d.inlines(s.Title)
	if n := d.secNum[s]; n != "" {
		title = esc(strings.TrimSpace(n)) + " " + title
	}
	id := d.ids[s]
	if id != "" && d.has("sectlinks") {
		title = `<a class="link" href="#` + esc(id) + `">` + title + "</a>"
	}
	if id != "" && d.has("sectanchors") {
		title = `<a class="anchor" href="#` + esc(id) + `"></a>` + title
	}
	tag := "h" + strconv.Itoa(level+1)
	switch {
	case common.Discrete(s):
		d.w("<" + tag + attrList("id", id, "class", classes(append([]string{"discrete"}, s.Roles...)...)) + ">" + title + "</" + tag + ">\n")
		return
	case level == 0:
		d.w("<h1" + attrList("id", id, "class", classes(append([]string{"sect0"}, s.Roles...)...)) + ">" + title + "</h1>\n")
		_ = d.blocks(s.Blocks)
		return
	}
	d.w(`<div class="` + esc(classes(append([]string{"sect" + strconv.Itoa(level), s.Style}, s.Roles...)...)) + `">` + "\n")
	d.w("<" + tag + attrList("id", id) + ">" + title + "</" + tag + ">\n")
	if level == 1 {
		d.w(`<div class="sectionbody">` + "\n")
	}
	if s.Style == "index" {
		d.index()
	}
	_ = d.blocks(s.Blocks)
	if level == 1 {
		d.w("</div>\n")
	}
	d.w("</div>\n")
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
	case "listing":
		d.listing(b, "listingblock", b.Attributes["language"])
	case "literal":
		d.listing(b, "literalblock", "")
	case "pass":
		d.w(b.Lines + "\n")
	case "admonition":
		d.admonition(b)
	case "sidebar":
		d.open(b, "sidebarblock")
		d.w(`<div class="content">` + "\n")
		d.title(b)
		_ = d.blocks(b.Blocks)
		d.w("</div>\n</div>\n")
	case "example":
		d.open(b, "exampleblock")
		if len(b.Title) > 0 {
			if d.isUnset("caption.example") {
				d.title(b)
			} else {
				d.ex++
				d.w(`<div class="title">` + esc(d.label("caption.example")) + " " + strconv.Itoa(d.ex) + ". " + d.inlines(b.Title) + "</div>\n")
			}
		}
		d.w(`<div class="content">` + "\n")
		_ = d.blocks(b.Blocks)
		d.w("</div>\n</div>\n")
	case "quote":
		d.quote(b)
	case "verse":
		d.verse(b)
	case "open":
		switch b.Style {
		case "footnote": // written with the footnotes, where footnote:id[] refers to it
		case "signatures":
			d.signaturesBlock(b)
		case "abstract":
			d.open(b, "quoteblock abstract")
			d.title(b)
			d.w("<blockquote>\n")
			_ = d.blocks(b.Blocks)
			d.w("</blockquote>\n</div>\n")
		default:
			d.open(b, classes("openblock", b.Style))
			d.title(b)
			d.w(`<div class="content">` + "\n")
			_ = d.blocks(b.Blocks)
			d.w("</div>\n</div>\n")
		}
	default:
		d.unsupported(b.Span, "the "+b.Name+" block is not supported: its content is shown")
		_ = d.blocks(b.Blocks)
	}
}

// listing is a listing or a literal block: the lines in a pre, coloured by
// the highlighter when a language is named.
func (d *doc) listing(b *ast.BlockNode, class, lang string) {
	d.open(b, class)
	d.title(b)
	text := strings.TrimRight(b.Lines, "\n")
	d.w(`<div class="content">` + "\n")
	body, highlighted := d.code(text, lang, b.Span)
	switch {
	case lang != "" && d.clientHighlighter() != "" && d.attrs["source-highlighter"] != "none":
		d.usedClientHL = true
		pre, cls := "highlightjs highlight", " hljs"
		if d.clientHighlighter() == "prettify" {
			pre, cls = "prettyprint highlight", ""
		}
		d.w(`<pre class="` + pre + `"><code class="language-` + esc(lang) + cls + `" data-lang="` + esc(lang) + `">` + body + "</code></pre>\n")
	case highlighted:
		d.w(`<pre class="highlight chroma"><code class="language-` + esc(lang) + `" data-lang="` + esc(lang) + `">` + body + "</code></pre>\n")
	case lang != "":
		d.w(`<pre class="highlight"><code class="language-` + esc(lang) + `" data-lang="` + esc(lang) + `">` + body + "</code></pre>\n")
	default:
		d.w("<pre>" + body + "</pre>\n")
	}
	d.w("</div>\n</div>\n")
}

func (d *doc) admonition(b *ast.BlockNode) {
	kind := strings.ToLower(b.Style)
	switch kind {
	case "note", "tip", "important", "warning", "caution":
	default:
		kind = "note"
	}
	label := d.label("admonition." + kind)
	d.open(b, "admonitionblock "+kind)
	if d.req.Options["admonition"] == "div" {
		d.w(`<div class="icon"><div class="title">` + esc(label) + "</div></div>\n")
		d.w(`<div class="content">` + "\n")
		d.title(b)
		_ = d.blocks(b.Blocks)
		d.w("</div>\n</div>\n")
		return
	}
	d.w("<table>\n<tr>\n")
	d.w(`<td class="icon">` + d.icon(kind, label) + "</td>\n")
	d.w(`<td class="content">` + "\n")
	d.title(b)
	_ = d.blocks(b.Blocks)
	d.w("</td>\n</tr>\n</table>\n</div>\n")
}

func (d *doc) quote(b *ast.BlockNode) {
	d.open(b, "quoteblock")
	d.title(b)
	d.w("<blockquote>\n")
	_ = d.blocks(b.Blocks)
	d.w("</blockquote>\n")
	d.attribution(b)
	d.w("</div>\n")
}

func (d *doc) verse(b *ast.BlockNode) {
	d.open(b, "verseblock")
	d.title(b)
	var lines []string
	for _, blk := range b.Blocks {
		if p, ok := blk.(*ast.Paragraph); ok {
			lines = append(lines, d.inlines(p.Content))
		}
	}
	if len(b.Blocks) == 0 {
		lines = append(lines, esc(strings.TrimRight(b.Lines, "\n")))
	}
	d.w(`<pre class="content">` + strings.Join(lines, "\n\n") + "</pre>\n")
	d.attribution(b)
	d.w("</div>\n")
}

func (d *doc) attribution(b *ast.BlockNode) {
	who, from := b.Attributes["attribution"], b.Attributes["citetitle"]
	if who == "" && from == "" {
		return
	}
	d.w(`<div class="attribution">` + "\n&#8212; " + esc(who))
	if from != "" {
		if who != "" {
			d.w("<br>\n")
		}
		d.w("<cite>" + esc(from) + "</cite>")
	}
	d.w("\n</div>\n")
}

func (d *doc) macro(m *ast.Macro) {
	switch m.Name {
	case "image":
		d.imageBlock(m)
	case "signature":
		d.signatureBlock(m)
	case "toc":
		if d.has("toc") && d.tocAt("macro") {
			d.toc("toc")
		}
	case "lof":
		d.listOf("lof", "title.lof", d.figs)
	case "lot":
		d.listOf("lot", "title.lot", d.tabs)
	case "index": // an extension of aldvs
		d.open(m, "sect1 index")
		d.w("<h2>" + esc(d.label("title.index")) + "</h2>\n")
		d.w(`<div class="sectionbody">` + "\n")
		d.index()
		d.w("</div>\n</div>\n")
	case "pagebreak-odd": // an extension of aldvs
		d.w(`<div style="break-before: right" class="page-break"></div>` + "\n")
	case "audio":
		d.open(m, "audioblock")
		d.title(m)
		d.w(`<div class="content">` + "\n" + `<audio src="` + esc(d.url(m.Target, m.Span)) + `" controls>` + "\nYour browser does not support the audio tag.\n</audio>\n</div>\n</div>\n")
	case "video":
		d.open(m, "videoblock")
		d.title(m)
		if src := d.videoEmbed(m); src != "" {
			d.w(`<div class="content">` + "\n" + `<iframe src="` + esc(src) + `"` + attrList("width", firstOf(m.Attributes["width"], "640"), "height", firstOf(m.Attributes["height"], "360")) + ` frameborder="0" allowfullscreen></iframe>` + "\n</div>\n</div>\n")
			break
		}
		poster := ""
		if p := m.Attributes["poster"]; p != "" {
			poster = d.url(p, m.Span)
		}
		d.w(`<div class="content">` + "\n" + `<video src="` + esc(d.url(m.Target, m.Span)) + `"` + attrList("width", m.Attributes["width"], "height", m.Attributes["height"], "poster", poster) + " controls>\nYour browser does not support the video tag.\n</video>\n</div>\n</div>\n")
	default:
		d.unsupported(m.Span, "the macro "+m.Name+" is not supported and is left out")
	}
}

// videoEmbed is the address of the player of a video that poster=youtube or
// poster=vimeo says is hosted there (the target is the id), or "".
func (d *doc) videoEmbed(m *ast.Macro) string {
	id := url.PathEscape(m.Target)
	switch m.Attributes["poster"] {
	case "youtube":
		q := "rel=0"
		if s := m.Attributes["start"]; s != "" {
			q += "&start=" + url.QueryEscape(s)
		}
		if s := m.Attributes["end"]; s != "" {
			q += "&end=" + url.QueryEscape(s)
		}
		if slices.Contains(m.Options, "autoplay") {
			q += "&autoplay=1"
		}
		return "https://www.youtube.com/embed/" + id + "?" + q
	case "vimeo":
		return "https://player.vimeo.com/video/" + id
	}
	return ""
}
