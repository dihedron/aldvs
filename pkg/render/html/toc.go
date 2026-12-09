package html

import (
	"sort"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// tocAt tells whether the table of contents goes at a place: "macro" and
// "preamble" are the two places that are not the header or a sidebar.
func (d *doc) tocAt(place string) bool {
	if !d.has("toc") {
		return false
	}
	switch v := firstOf(d.attrs["toc-placement"], d.attrs["toc"]); v {
	case "macro", "preamble":
		return v == place
	}
	return false
}

// tocInHeader tells whether the table of contents goes in the header: it is
// set, and not for the macro or the preamble.
func (d *doc) tocInHeader() bool {
	return d.has("toc") && !d.tocAt("macro") && !d.tocAt("preamble")
}

// tocPosition is where a toc of the header goes: auto (in the header), left or right.
func (d *doc) tocPosition() string {
	v := firstOf(d.attrs["toc-position"], d.attrs["toc"])
	switch v {
	case "left", "right":
		return v
	case "auto", "":
		return "auto"
	}
	return ""
}

// toc writes the table of contents: the sections down to :toclevels:.
func (d *doc) toc(class string) {
	levels := 2
	if n, err := strconv.Atoi(d.attrs["toclevels"]); err == nil && n >= 1 {
		levels = n
	}
	d.w(`<div id="toc" class="` + esc(classes(class, d.attrs["toc-class"])) + `">` + "\n")
	title := d.label("title.toc")
	if v, ok := d.attrs["toc-title"]; ok {
		title = v
	}
	d.w(`<div id="toctitle">` + esc(title) + "</div>\n")
	d.tocFlat(levels)
	d.w("</div>\n")
}

// tocFlat writes the headings as nested ul/li by level.
func (d *doc) tocFlat(levels int) {
	var stack []int // the level of each open ul
	first := true
	for _, h := range d.heads {
		if h.level < 1 || h.level > levels {
			continue
		}
		switch {
		case first || h.level > stack[len(stack)-1]:
			d.w(`<ul class="sectlevel` + strconv.Itoa(h.level) + `">` + "\n")
			stack = append(stack, h.level)
		default:
			d.w("</li>\n")
			for len(stack) > 1 && h.level < stack[len(stack)-1] {
				d.w("</ul>\n</li>\n")
				stack = stack[:len(stack)-1]
			}
		}
		first = false
		d.w(`<li><a href="#` + esc(h.id) + `">` + esc(h.text) + "</a>")
	}
	if first {
		return
	}
	d.w("</li>\n")
	for len(stack) > 1 {
		d.w("</ul>\n</li>\n")
		stack = stack[:len(stack)-1]
	}
	d.w("</ul>\n")
}

// listOf is the list of figures or of tables: lines that link to the captions.
func (d *doc) listOf(class, key string, entries []entry) {
	if len(entries) == 0 {
		return
	}
	d.w(`<div class="` + class + `">` + "\n" + `<div class="title">` + esc(d.label(key)) + "</div>\n<ul>\n")
	for _, e := range entries {
		d.w(`<li><a href="#` + esc(e.id) + `">` + esc(e.text) + "</a></li>\n")
	}
	d.w("</ul>\n</div>\n")
}

// index writes the index: the terms in order, each with links to where it is.
func (d *doc) index() {
	if len(d.terms) == 0 {
		return
	}
	names := make([]string, 0, len(d.terms))
	for k := range d.terms {
		names = append(names, k)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a != b {
			return a < b
		}
		return names[i] < names[j]
	})
	links := func(ids []string) string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = `<a href="#` + id + `">` + strconv.Itoa(i+1) + "</a>"
		}
		return strings.Join(out, ", ")
	}
	d.w(`<div class="ulist indexlist">` + "\n<ul>\n")
	for _, n := range names {
		t := d.terms[n]
		d.w("<li>\n<p>" + esc(n))
		if len(t.anchors) > 0 {
			d.w(" " + links(t.anchors))
		}
		d.w("</p>\n")
		if len(t.subs) > 0 {
			subs := make([]string, 0, len(t.subs))
			for s := range t.subs {
				subs = append(subs, s)
			}
			sort.Strings(subs)
			d.w("<ul>\n")
			for _, s := range subs {
				d.w("<li><p>" + esc(s) + " " + links(t.subs[s]) + "</p></li>\n")
			}
			d.w("</ul>\n")
		}
		d.w("</li>\n")
	}
	d.w("</ul>\n</div>\n")
}

var _ ast.Block
