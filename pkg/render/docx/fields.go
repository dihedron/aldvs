package docx

import (
	"strings"
)

// fieldBlock writes a field that Word fills with a list of entries (a table
// of contents, a list of figures, an index) as its paragraphs: the entries
// the document is known to have are the result shown until Word updates the
// field, which the settings ask it to do when the file is opened. Page
// numbers are for Word to put in.
func (d *doc) fieldBlock(instr string, entries []entry, pstyle func(e entry) string) {
	if len(entries) == 0 {
		d.para(pOpts{}, field(instr, ""))
		return
	}
	for i, e := range entries {
		var b strings.Builder
		if i == 0 {
			b.WriteString(`<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> ` + esc(instr) + ` </w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r>`)
		}
		text := run("", t(e.text))
		if e.bm != "" {
			text = `<w:hyperlink w:anchor="` + e.bm + `" w:history="1">` + text + `</w:hyperlink>`
		}
		b.WriteString(text)
		if i == len(entries)-1 {
			b.WriteString(`<w:r><w:fldChar w:fldCharType="end"/></w:r>`)
		}
		d.para(pOpts{style: pstyle(e)}, b.String())
	}
}

// tocBlock is the table of contents: a title and the field.
func (d *doc) tocBlock() {
	if d.toc { // the macro and the automatic place do not both write it
		return
	}
	d.toc = true
	levels := 2
	if v, ok := d.attrs["toclevels"]; ok {
		if n := atoi(v, -1); n >= 0 && n <= 5 {
			levels = n
		}
	}
	d.para(pOpts{style: "TOCHeading"}, run("", t(d.label("title.toc"))))
	var es []entry
	for _, h := range d.heads {
		if h.level <= levels {
			es = append(es, h)
		}
	}
	d.fieldBlock(`TOC \o "1-`+itoa(max(levels, 1))+`" \h \z \u`, es, func(e entry) string { return "TOC" + itoa(min(max(e.level, 1), 5)) })
}

// listBlock is the list of figures or of tables.
func (d *doc) listBlock(key, seq string, es []entry) {
	d.para(pOpts{style: "TOCHeading"}, run("", t(d.label(key))))
	d.fieldBlock(`TOC \h \z \c "`+seq+`"`, es, func(entry) string { return "TableofFigures" })
}

// indexBlock is the index: the field, with the entries the document marks
// as the result until Word updates it.
func (d *doc) indexBlock() {
	var es []entry
	for _, k := range sortedKeys(d.terms) {
		es = append(es, entry{level: 1, text: k})
		for _, sub := range sortedSet(d.terms[k]) {
			es = append(es, entry{level: 2, text: sub})
		}
	}
	d.fieldBlock(`INDEX \e "`+"\t"+`" \c "1" \z "1033"`, es, func(e entry) string { return "Index" + itoa(e.level) })
}

func sortedSet(m map[string]bool) []string {
	t := map[string]map[string]bool{}
	for k := range m {
		t[k] = nil
	}
	return sortedKeys(t)
}

func atoi(s string, def int) int {
	n := 0
	if s == "" {
		return def
	}
	for _, r := range strings.TrimSpace(s) {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	return n
}
