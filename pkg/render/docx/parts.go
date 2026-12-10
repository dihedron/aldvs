package docx

import (
	"regexp"
	"strings"
	"time"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

const (
	nsAll = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" ` +
		`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" ` +
		`xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math" ` +
		`xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing" ` +
		`xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" ` +
		`xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`
	xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	relNS   = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
)

// rel is a relationship of a part: a hyperlink, an image, another part.
type rel struct {
	id, typ, target string
	external        bool
}

// relSet is the relationships of one part. The ids from rId100 on are the
// ones it hands out; the fixed ones of the document are below that.
type relSet struct{ rels []rel }

func (r *relSet) add(typ, target string, external bool) string {
	for _, x := range r.rels {
		if x.typ == typ && x.target == target && x.external == external {
			return x.id
		}
	}
	id := "rId" + itoa(100+len(r.rels))
	r.rels = append(r.rels, rel{id, typ, target, external})
	return id
}

func (r *relSet) xml(fixed ...rel) string {
	var b strings.Builder
	b.WriteString(xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, x := range append(fixed, r.rels...) {
		if x.id == "" {
			continue
		}
		b.WriteString(`<Relationship Id="` + x.id + `" Type="` + relNS + x.typ + `" Target="` + esc(x.target) + `"`)
		if x.external {
			b.WriteString(` TargetMode="External"`)
		}
		b.WriteString(`/>`)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

// numDef is a list: the kind of numbering it uses and where it starts. Every
// list is a w:num of its own, so that it restarts.
type numDef struct {
	abstract int // 0 bullets, 1 numbers, 2 callouts
	level    int
	start    int
}

func (d *doc) newNum(abstract, level, start int) int {
	d.nums = append(d.nums, numDef{abstract, level, start})
	return len(d.nums)
}

func (d *doc) parts(created time.Time) []part {
	date := created.UTC().Format("2006-01-02T15:04:05Z")
	title := strings.TrimSpace(ast.PlainText(d.root.Title))
	var types strings.Builder
	types.WriteString(xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>`)
	seen := map[string]bool{}
	if len(d.look.fonts) > 0 {
		types.WriteString(`<Default Extension="odttf" ContentType="application/vnd.openxmlformats-officedocument.obfuscatedFont"/>`)
	}
	for _, m := range d.mediaSeq {
		if m.svg != nil && !seen["svg"] {
			seen["svg"] = true
			types.WriteString(`<Default Extension="svg" ContentType="image/svg+xml"/>`)
		}
		if !seen[m.ext] {
			seen[m.ext] = true
			types.WriteString(`<Default Extension="` + m.ext + `" ContentType="` + m.mime + `"/>`)
		}
	}
	over := func(name, ct string) {
		types.WriteString(`<Override PartName="/` + name + `" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.` + ct + `+xml"/>`)
	}
	over("word/document.xml", "document.main")
	over("word/styles.xml", "styles")
	if d.look.tpl != nil && d.look.tpl.theme != "" {
		types.WriteString(`<Override PartName="/word/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	}
	over("word/numbering.xml", "numbering")
	over("word/settings.xml", "settings")
	over("word/fontTable.xml", "fontTable")
	over("word/footnotes.xml", "footnotes")
	for _, r := range d.running() {
		over("word/"+r.file, r.kind)
	}
	types.WriteString(`<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>` +
		`<Override PartName="/docProps/app.xml" ContentType="application/vnd.openxmlformats-officedocument.extended-properties+xml"/></Types>`)

	ps := []part{
		{"[Content_Types].xml", types.String()},
		{"_rels/.rels", xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="` + relNS + `officeDocument" Target="word/document.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties" Target="docProps/core.xml"/>` +
			`<Relationship Id="rId3" Type="` + relNS + `extended-properties" Target="docProps/app.xml"/></Relationships>`},
		{"word/document.xml", xmlHead + `<w:document ` + nsAll + `><w:body>` + d.out.String() + d.sectPr() + `</w:body></w:document>`},
		{"word/_rels/document.xml.rels", d.docR.xml(
			rel{"rId1", "styles", "styles.xml", false}, rel{"rId2", "numbering", "numbering.xml", false},
			rel{"rId3", "settings", "settings.xml", false}, rel{"rId4", "fontTable", "fontTable.xml", false},
			rel{"rId5", "footnotes", "footnotes.xml", false}, rel{"rId6", "header", "header1.xml", false},
			rel{"rId7", "footer", "footer1.xml", false}, rel{"rId8", "header", "header2.xml", false},
			rel{"rId9", "footer", "footer2.xml", false}, rel{"rId10", "header", "header3.xml", false},
			rel{"rId11", "footer", "footer3.xml", false}, d.themeRel())},
		{"word/styles.xml", d.stylesPart()},
		{"word/numbering.xml", d.numbering()},
		{"word/settings.xml", xmlHead + `<w:settings ` + nsAll + `>` + d.embedFlag() + `<w:defaultTabStop w:val="709"/>` + d.hyphenFlag() + d.evenOdd() + `<w:updateFields w:val="true"/>` +
			`<w:footnotePr><w:footnote w:id="-1"/><w:footnote w:id="0"/></w:footnotePr>` +
			`<w:compat><w:compatSetting w:name="compatibilityMode" w:uri="http://schemas.microsoft.com/office/word" w:val="15"/></w:compat>` +
			`<m:mathPr><m:mathFont m:val="Cambria Math"/></m:mathPr></w:settings>`},
		{"word/fontTable.xml", d.fontTable()},
		{"word/footnotes.xml", xmlHead + `<w:footnotes ` + nsAll + `>` +
			`<w:footnote w:type="separator" w:id="-1"><w:p><w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:separator/></w:r></w:p></w:footnote>` +
			`<w:footnote w:type="continuationSeparator" w:id="0"><w:p><w:pPr><w:spacing w:after="0" w:line="240" w:lineRule="auto"/></w:pPr><w:r><w:continuationSeparator/></w:r></w:p></w:footnote>` +
			d.notes.String() + `</w:footnotes>`},
		{"docProps/core.xml", xmlHead + `<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
			`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
			`<dc:title>` + esc(title) + `</dc:title><dc:creator>` + esc(d.attrs["author"]) + `</dc:creator>` +
			`<dc:subject>` + esc(d.attrs["description"]) + `</dc:subject><cp:keywords>` + esc(d.attrs["keywords"]) + `</cp:keywords>` +
			`<dc:language>` + esc(d.lang) + `</dc:language>` +
			`<dcterms:created xsi:type="dcterms:W3CDTF">` + date + `</dcterms:created><dcterms:modified xsi:type="dcterms:W3CDTF">` + date + `</dcterms:modified></cp:coreProperties>`},
		{"docProps/app.xml", xmlHead + `<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>aldvs</Application></Properties>`},
	}
	if d.look.tpl != nil && d.look.tpl.theme != "" {
		ps = append(ps, part{"word/theme/theme1.xml", d.look.tpl.theme})
	}
	ps = append(ps, d.runningParts()...)
	if len(d.noteR.rels) > 0 {
		ps = append(ps, part{"word/_rels/footnotes.xml.rels", d.noteR.xml()})
	}
	for _, m := range d.mediaSeq {
		ps = append(ps, part{"word/media/" + m.name, string(m.data)})
		if m.svg != nil {
			ps = append(ps, part{"word/media/" + m.svgName, string(m.svg)})
		}
	}
	if len(d.look.fonts) > 0 {
		var rels relSet
		for i, e := range d.look.fonts {
			for s, data := range e.files {
				if data == nil {
					continue
				}
				name := "fonts/font" + itoa(i+1) + "-" + itoa(s) + ".odttf"
				rels.rels = append(rels.rels, rel{"rId" + itoa(10*(i+1)+s), "font", name, false})
				ps = append(ps, part{"word/" + name, string(obfuscate(data, guidOf(e.family, s)))})
			}
		}
		ps = append(ps, part{"word/_rels/fontTable.xml.rels", rels.xml()})
	}
	return ps
}

// sectPr ends a section: the page, the running head and foot, and how it
// starts. Only the first section of the file leaves its first page without
// them, when the theme says so.
func (d *doc) sectPr() string {
	first := d.sects == 0
	d.sects++
	s := `<w:sectPr><w:headerReference w:type="default" r:id="rId6"/><w:footerReference w:type="default" r:id="rId7"/>`
	if d.look.mirror {
		s += `<w:headerReference w:type="even" r:id="rId10"/><w:footerReference w:type="even" r:id="rId11"/>`
	}
	if d.look.skipFirst && first {
		s += `<w:headerReference w:type="first" r:id="rId8"/><w:footerReference w:type="first" r:id="rId9"/>`
	}
	s += `<w:type w:val="` + d.sectType + `"/>` +
		`<w:pgSz w:w="` + itoa(d.pageW) + `" w:h="` + itoa(d.pageH) + `"/>` +
		`<w:pgMar w:top="` + itoa(d.mar[0]) + `" w:right="` + itoa(d.mar[1]) + `" w:bottom="` + itoa(d.mar[2]) + `" w:left="` + itoa(d.mar[3]) + `" w:header="` + itoa(d.hdr) + `" w:footer="` + itoa(d.ftr) + `" w:gutter="0"/>`
	if d.look.skipFirst && first {
		s += `<w:titlePg/>`
	}
	if d.rtl {
		s += `<w:bidi/>`
	}
	return s + `</w:sectPr>`
}

func (d *doc) evenOdd() string {
	if d.look.mirror {
		return `<w:evenAndOddHeaders/>`
	}
	return ""
}

// runPart is a header or a footer of the package.
type runPart struct{ file, kind string }

// running are the headers and footers the package has. The parts the sections
// do not refer to (the first page's, the even pages') are written all the
// same, empty, so that the relationships are the same for every file.
func (d *doc) running() []runPart {
	var out []runPart
	for i := 1; i <= 3; i++ {
		out = append(out, runPart{"header" + itoa(i) + ".xml", "header"}, runPart{"footer" + itoa(i) + ".xml", "footer"})
	}
	return out
}

// zones writes the three zones of a running head or foot as a paragraph with
// a tab stop in the middle and one at the right edge.
func (d *doc) zones(z [3]string, pstyle string) string {
	var b strings.Builder
	b.WriteString(`<w:p><w:pPr><w:pStyle w:val="` + pstyle + `"/><w:tabs><w:tab w:val="center" w:pos="` + itoa(d.textW/2) + `"/><w:tab w:val="right" w:pos="` + itoa(d.textW) + `"/></w:tabs>` + d.bidi() + `</w:pPr>`)
	for i, text := range z {
		if i > 0 {
			b.WriteString(run("", `<w:tab/>`))
		}
		b.WriteString(d.template(text))
	}
	return b.String() + `</w:p>`
}

var tokenRx = regexp.MustCompile(`\{(title|author|page|pages)\}`)

// template is text with {title}, {author}, {page} and {pages} in it.
func (d *doc) template(text string) string {
	var b strings.Builder
	last := 0
	for _, m := range tokenRx.FindAllStringSubmatchIndex(text, -1) {
		b.WriteString(plain(text[last:m[0]]))
		switch text[m[2]:m[3]] {
		case "title":
			b.WriteString(plain(strings.TrimSpace(ast.PlainText(d.root.Title))))
		case "author":
			b.WriteString(plain(d.attrs["author"]))
		case "page":
			b.WriteString(`<w:fldSimple w:instr=" PAGE "><w:r><w:t>1</w:t></w:r></w:fldSimple>`)
		case "pages":
			b.WriteString(`<w:fldSimple w:instr=" NUMPAGES "><w:r><w:t>1</w:t></w:r></w:fldSimple>`)
		}
		last = m[1]
	}
	b.WriteString(plain(text[last:]))
	return b.String()
}

func plain(s string) string {
	if s == "" {
		return ""
	}
	return run("", t(s))
}

// runningParts are header1..3 and footer1..3: the default ones, the ones of
// the first page (empty) and the ones of the even pages, which swap the
// left and right zones when the theme mirrors them.
func (d *doc) runningParts() []part {
	l := d.look
	even := func(z [3]string) [3]string {
		if l.mirror {
			return [3]string{z[2], z[1], z[0]}
		}
		return z
	}
	hdr := func(file, root string, body string) part {
		return part{"word/" + file, xmlHead + `<w:` + root + ` ` + nsAll + `>` + body + `</w:` + root + `>`}
	}
	empty := `<w:p><w:pPr><w:pStyle w:val="Header"/></w:pPr></w:p>`
	return []part{
		hdr("header1.xml", "hdr", d.zones(l.header, "Header")), hdr("footer1.xml", "ftr", d.zones(l.footer, "Footer")),
		hdr("header2.xml", "hdr", empty), hdr("footer2.xml", "ftr", strings.Replace(empty, "Header", "Footer", 1)),
		hdr("header3.xml", "hdr", d.zones(even(l.header), "Header")), hdr("footer3.xml", "ftr", d.zones(even(l.footer), "Footer")),
	}
}

func (d *doc) bidi() string {
	if d.rtl {
		return `<w:bidi/>`
	}
	return ""
}

// endAlign is the alignment of text that sits at the end of the line: right in
// a document written left to right, and, as Word reads "left" in a paragraph
// that runs right to left, left in one that does not.
func (d *doc) endAlign() string {
	if d.rtl {
		return "left"
	}
	return "right"
}

func run(props, body string) string {
	if props != "" {
		props = `<w:rPr>` + props + `</w:rPr>`
	}
	return `<w:r>` + props + body + `</w:r>`
}

// hyphenFlag lets Word break words at the end of a line, by the language of the text.
func (d *doc) hyphenFlag() string {
	if d.look.hyphenate {
		return `<w:autoHyphenation/>`
	}
	return ""
}

func (d *doc) numbering() string {
	var b strings.Builder
	b.WriteString(xmlHead + `<w:numbering ` + nsAll + `>`)
	bullets := []string{"•", "◦", "▪"}
	formats := []string{"decimal", "lowerLetter", "lowerRoman", "upperLetter", "upperRoman"}
	for a := 0; a < 3+len(numberFormats); a++ {
		b.WriteString(`<w:abstractNum w:abstractNumId="` + itoa(a) + `"><w:multiLevelType w:val="hybridMultilevel"/>`)
		for l := 0; l < 9; l++ {
			format, text := "bullet", bullets[l%3]
			switch a {
			case 1:
				format, text = formats[l%5], "%"+itoa(l+1)+"."
			case 2:
				format, text = "decimal", "<%"+itoa(l+1)+">"
			}
			if a >= 3 { // an ordered list that asks for its style
				format, text = numberFormats[a-3], "%"+itoa(l+1)+"."
			}
			b.WriteString(`<w:lvl w:ilvl="` + itoa(l) + `"><w:start w:val="1"/><w:numFmt w:val="` + format + `"/><w:lvlText w:val="` + esc(text) + `"/><w:lvlJc w:val="left"/>` +
				`<w:pPr><w:ind w:left="` + itoa(567*(l+1)) + `" w:hanging="567"/></w:pPr>`)
			if format == "bullet" {
				b.WriteString(`<w:rPr><w:rFonts w:ascii="` + esc(d.look.body) + `" w:hAnsi="` + esc(d.look.body) + `" w:hint="default"/></w:rPr>`)
			}
			b.WriteString(`</w:lvl>`)
		}
		b.WriteString(`</w:abstractNum>`)
	}
	for i, n := range d.nums {
		b.WriteString(`<w:num w:numId="` + itoa(i+1) + `"><w:abstractNumId w:val="` + itoa(n.abstract) + `"/>`)
		if n.abstract != 0 {
			b.WriteString(`<w:lvlOverride w:ilvl="` + itoa(n.level) + `"><w:startOverride w:val="` + itoa(n.start) + `"/></w:lvlOverride>`)
		}
		b.WriteString(`</w:num>`)
	}
	b.WriteString(`</w:numbering>`)
	return b.String()
}

// styles are the paragraph and character styles of the document, by the ids
// that Word itself gives its built-in ones, so that Word shows them under
// their names and a table of contents finds the headings.
// stylesPart is the styles of the file: the aldvs ones, or, when the theme
// has a Word template, the template's with ours added where it has none.
func (d *doc) stylesPart() string {
	if d.look.tpl != nil {
		return d.look.tpl.merge(d.styles())
	}
	return d.styles()
}

func (d *doc) styles() string {
	var b strings.Builder
	b.WriteString(xmlHead + `<w:styles ` + nsAll + `><w:docDefaults><w:rPrDefault><w:rPr>` +
		`<w:rFonts w:ascii="` + esc(d.look.body) + `" w:hAnsi="` + esc(d.look.body) + `" w:eastAsia="` + esc(d.look.body) + `" w:cs="Arial"/><w:sz w:val="` + itoa(d.look.size) + `"/><w:szCs w:val="` + itoa(d.look.size) + `"/>` +
		`<w:lang w:val="` + esc(d.lang) + `" w:eastAsia="en-US" w:bidi="` + esc(d.bidiLang()) + `"/></w:rPr></w:rPrDefault>` +
		`<w:pPrDefault><w:pPr>` + d.bidi() + `<w:spacing w:after="120" w:line="276" w:lineRule="auto"/></w:pPr></w:pPrDefault></w:docDefaults>`)
	p := func(id, name, based, next string, ppr, rpr string, extra ...string) {
		b.WriteString(`<w:style w:type="paragraph" w:styleId="` + id + `"><w:name w:val="` + name + `"/>`)
		if based != "" {
			b.WriteString(`<w:basedOn w:val="` + based + `"/>`)
		}
		if next != "" {
			b.WriteString(`<w:next w:val="` + next + `"/>`)
		}
		b.WriteString(strings.Join(extra, "") + `<w:qFormat/>`)
		if ppr != "" {
			b.WriteString(`<w:pPr>` + ppr + `</w:pPr>`)
		}
		if rpr != "" {
			b.WriteString(`<w:rPr>` + rpr + `</w:rPr>`)
		}
		b.WriteString(`</w:style>`)
	}
	c := func(id, name, rpr string) {
		b.WriteString(`<w:style w:type="character" w:styleId="` + id + `"><w:name w:val="` + name + `"/><w:rPr>` + rpr + `</w:rPr></w:style>`)
	}
	b.WriteString(`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:qFormat/></w:style>`)
	b.WriteString(`<w:style w:type="character" w:default="1" w:styleId="DefaultParagraphFont"><w:name w:val="Default Paragraph Font"/><w:uiPriority w:val="1"/><w:semiHidden/></w:style>`)
	b.WriteString(`<w:style w:type="table" w:default="1" w:styleId="TableNormal"><w:name w:val="Normal Table"/><w:uiPriority w:val="99"/><w:semiHidden/><w:tblPr><w:tblInd w:w="0" w:type="dxa"/><w:tblCellMar><w:top w:w="0" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="0" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>`)
	grid := `<w:tblBorders>`
	for _, side := range []string{"top", "left", "bottom", "right", "insideH", "insideV"} {
		grid += `<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="A6A6A6"/>`
	}
	grid += `</w:tblBorders>`
	b.WriteString(`<w:style w:type="table" w:styleId="AsciiDocTable"><w:name w:val="AsciiDoc Table"/><w:basedOn w:val="TableNormal"/><w:tblPr>` + grid + `<w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>`)
	b.WriteString(`<w:style w:type="table" w:styleId="AsciiDocTableBare"><w:name w:val="AsciiDoc Table, no lines"/><w:basedOn w:val="TableNormal"/><w:tblPr><w:tblCellMar><w:top w:w="40" w:type="dxa"/><w:left w:w="108" w:type="dxa"/><w:bottom w:w="40" w:type="dxa"/><w:right w:w="108" w:type="dxa"/></w:tblCellMar></w:tblPr></w:style>`)

	p("Title", "Title", "Normal", "Normal", `<w:keepNext/><w:spacing w:before="0" w:after="240"/>`, `<w:b/><w:sz w:val="52"/><w:szCs w:val="52"/>`)
	p("Subtitle", "Subtitle", "Normal", "Normal", `<w:spacing w:after="240"/>`, `<w:color w:val="595959"/><w:sz w:val="26"/><w:szCs w:val="26"/>`)
	for i, sz := range []int{36, 30, 26, 24, 22, 22} {
		n := itoa(i + 1)
		p("Heading"+n, "heading "+n, "Normal", "Normal", `<w:keepNext/><w:keepLines/><w:spacing w:before="`+itoa(360-i*40)+`" w:after="120"/><w:outlineLvl w:val="`+itoa(i)+`"/>`,
			`<w:rFonts w:ascii="`+esc(d.look.heading)+`" w:hAnsi="`+esc(d.look.heading)+`"/><w:b/><w:bCs/><w:color w:val="`+d.look.colour["heading"]+`"/><w:sz w:val="`+itoa(sz)+`"/><w:szCs w:val="`+itoa(sz)+`"/>`)
	}
	p("Discrete", "Discrete Heading", "Normal", "Normal", `<w:keepNext/><w:spacing w:before="240" w:after="120"/>`, `<w:rFonts w:ascii="`+esc(d.look.heading)+`" w:hAnsi="`+esc(d.look.heading)+`"/><w:b/><w:bCs/><w:color w:val="`+d.look.colour["heading"]+`"/><w:sz w:val="26"/><w:szCs w:val="26"/>`)
	p("BlockTitle", "Block Title", "Normal", "Normal", `<w:keepNext/><w:spacing w:before="120" w:after="60"/>`, `<w:b/><w:bCs/><w:i/><w:iCs/>`)
	p("Caption", "caption", "Normal", "Normal", `<w:spacing w:before="60" w:after="200" w:line="240" w:lineRule="auto"/>`, `<w:i/><w:iCs/><w:color w:val="`+d.look.colour["caption"]+`"/><w:sz w:val="20"/><w:szCs w:val="20"/>`)
	p("ListParagraph", "List Paragraph", "Normal", "", `<w:spacing w:after="60"/>`, "")
	p("DescriptionTerm", "Description Term", "Normal", "Normal", `<w:keepNext/><w:spacing w:before="60" w:after="0"/>`, `<w:b/><w:bCs/>`)
	p("Quote", "Quote", "Normal", "Normal", `<w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="`+d.look.colour["quote-bar"]+`"/></w:pBdr><w:ind w:left="567"/>`, `<w:i/><w:iCs/>`)
	p("QuoteAttribution", "Quote Attribution", "Quote", "Normal", `<w:jc w:val="`+d.endAlign()+`"/>`, `<w:i w:val="0"/><w:iCs w:val="0"/><w:color w:val="595959"/>`)
	p("Verse", "Verse", "Quote", "Normal", `<w:spacing w:after="0"/>`, `<w:i w:val="0"/><w:iCs w:val="0"/>`)
	p("Listing", "Listing", "Normal", "Normal", `<w:pBdr><w:top w:val="single" w:sz="4" w:space="4" w:color="D9D9D9"/><w:left w:val="single" w:sz="4" w:space="4" w:color="D9D9D9"/><w:bottom w:val="single" w:sz="4" w:space="4" w:color="D9D9D9"/><w:right w:val="single" w:sz="4" w:space="4" w:color="D9D9D9"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="`+d.look.colour["code-background"]+`"/><w:spacing w:after="0" w:line="240" w:lineRule="auto"/><w:contextualSpacing/>`,
		`<w:rFonts w:ascii="`+esc(d.look.mono)+`" w:hAnsi="`+esc(d.look.mono)+`" w:cs="`+esc(d.look.mono)+`"/><w:sz w:val="20"/><w:szCs w:val="20"/>`)
	p("Sidebar", "Sidebar", "Normal", "Normal", `<w:pBdr><w:top w:val="single" w:sz="4" w:space="4" w:color="BFBFBF"/><w:left w:val="single" w:sz="4" w:space="4" w:color="BFBFBF"/><w:bottom w:val="single" w:sz="4" w:space="4" w:color="BFBFBF"/><w:right w:val="single" w:sz="4" w:space="4" w:color="BFBFBF"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="`+d.look.colour["sidebar-background"]+`"/>`, "")
	p("Example", "Example", "Normal", "Normal", `<w:pBdr><w:left w:val="single" w:sz="18" w:space="8" w:color="7F7F7F"/></w:pBdr><w:shd w:val="clear" w:color="auto" w:fill="`+d.look.colour["example-background"]+`"/>`, "")
	for _, k := range admonitions {
		p("Admonition"+k, "Admonition "+k, "Normal", "Normal", `<w:pBdr><w:left w:val="single" w:sz="24" w:space="8" w:color="`+d.look.colour[strings.ToLower(k)]+`"/></w:pBdr><w:ind w:left="283"/>`, "")
	}
	p("ThematicBreak", "Thematic Break", "Normal", "Normal", `<w:pBdr><w:bottom w:val="single" w:sz="6" w:space="1" w:color="A6A6A6"/></w:pBdr><w:spacing w:before="120" w:after="240"/>`, `<w:sz w:val="8"/>`)
	p("TableText", "Table Text", "Normal", "", `<w:spacing w:after="0" w:line="240" w:lineRule="auto"/>`, "")
	p("TOCHeading", "TOC Heading", "Heading1", "Normal", "", "")
	p("IndexHeading", "Index Heading", "Heading1", "Normal", "", "")
	tabs := `<w:tabs><w:tab w:val="right" w:leader="dot" w:pos="` + itoa(d.textW) + `"/></w:tabs>`
	for i := 1; i <= 5; i++ {
		p("TOC"+itoa(i), "toc "+itoa(i), "Normal", "Normal", tabs+`<w:spacing w:after="60"/><w:ind w:left="`+itoa(220*(i-1))+`"/>`, "")
	}
	p("TableofFigures", "table of figures", "Normal", "Normal", tabs+`<w:spacing w:after="60"/>`, "")
	p("Index1", "index 1", "Normal", "Normal", `<w:spacing w:after="0"/>`, "")
	p("Index2", "index 2", "Normal", "Normal", `<w:spacing w:after="0"/><w:ind w:left="220"/>`, "")
	p("FootnoteText", "footnote text", "Normal", "", `<w:spacing w:after="40" w:line="240" w:lineRule="auto"/>`, `<w:sz w:val="18"/><w:szCs w:val="18"/>`)
	p("Header", "header", "Normal", "", `<w:spacing w:after="0"/>`, `<w:color w:val="7F7F7F"/><w:sz w:val="18"/><w:szCs w:val="18"/>`)
	p("Footer", "footer", "Normal", "", `<w:spacing w:after="0"/>`, `<w:color w:val="7F7F7F"/><w:sz w:val="18"/><w:szCs w:val="18"/>`)
	c("Hyperlink", "Hyperlink", `<w:color w:val="`+d.look.colour["link"]+`"/><w:u w:val="single"/>`)
	c("FootnoteReference", "footnote reference", `<w:vertAlign w:val="superscript"/>`)
	c("Code", "Code", `<w:rFonts w:ascii="`+esc(d.look.mono)+`" w:hAnsi="`+esc(d.look.mono)+`" w:cs="`+esc(d.look.mono)+`"/><w:sz w:val="20"/><w:szCs w:val="20"/>`)
	b.WriteString(`</w:styles>`)
	return b.String()
}

func (d *doc) bidiLang() string {
	if d.rtl {
		return d.lang
	}
	return "ar-SA"
}

// admonitions are the kinds; the colour of the bar of each is in the look.
var admonitions = []string{"Note", "Tip", "Important", "Warning", "Caution"}

func (d *doc) embedFlag() string {
	if len(d.look.fonts) > 0 {
		return `<w:embedTrueTypeFonts/>`
	}
	return ""
}

// fontTable lists the fonts the file uses, and carries the ones the theme
// embeds.
func (d *doc) fontTable() string {
	var b strings.Builder
	b.WriteString(xmlHead + `<w:fonts ` + nsAll + `>`)
	done := map[string]bool{}
	for _, name := range []string{d.look.body, d.look.heading, d.look.mono, d.look.maths, "Arial"} {
		if done[name] {
			continue
		}
		done[name] = true
		b.WriteString(`<w:font w:name="` + esc(name) + `"><w:charset w:val="00"/><w:family w:val="auto"/><w:pitch w:val="variable"/>`)
		for i, e := range d.look.fonts {
			if e.family != name {
				continue
			}
			for s, data := range e.files {
				if data != nil {
					b.WriteString(`<w:` + faceTags[s] + ` r:id="rId` + itoa(10*(i+1)+s) + `" w:fontKey="` + guidOf(e.family, s) + `"/>`)
				}
			}
		}
		b.WriteString(`</w:font>`)
	}
	return b.String() + `</w:fonts>`
}

// themeRel is the relationship to the colour and font theme taken from a
// template; for a file without one it is nothing (relSet.xml skips it).
func (d *doc) themeRel() rel {
	if d.look.tpl == nil || d.look.tpl.theme == "" {
		return rel{}
	}
	return rel{"rId12", "theme", "theme/theme1.xml", false}
}
