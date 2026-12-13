package html

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/locale"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

// doc is the state of one conversion.
type doc struct {
	ctx   context.Context
	req   render.Request
	host  render.Host
	root  *ast.Document
	attrs map[string]string
	unset map[string]bool
	told  map[string]bool

	out                *strings.Builder // where the blocks go
	embedded           bool
	allowRemoteScripts bool
	rtl                bool
	lang               string
	theme              string // the CSS of the theme

	secNum   map[*ast.Section]string
	xrefText map[*ast.Xref]string
	ids      map[ast.Block]string // the id of a block that has one, or got one
	used     map[string]bool
	titles   map[string]string // id → the text an xref to it shows
	heads    []entry
	figs     []entry
	tabs     []entry
	fig      int
	tab      int
	ex       int
	listLvl  int // depth of the ordered list the writer is in

	notes      []*note
	noteByID   map[string]*note
	blockNotes map[string]*ast.BlockNode

	terms            map[string]*term
	termN            int
	copied           map[string]bool // pictures copied beside the page
	chroma           bool            // a listing used the highlighter
	highlightedBytes int
	usedClientHL     bool // a listing is left to the highlighter of the browser
	mathJax          bool
	macros           map[string]string
	result           []byte
	eq               map[*ast.BlockNode]string // the labels of the numbered or tagged display formulas
	eqID             map[string]string
}

// entry is a line of a table of contents or of a list of figures or tables.
type entry struct {
	level int
	text  string
	id    string
}

// note is a footnote: its number, id and content.
type note struct {
	n       int
	id      string
	content ast.Inlines
	blocks  ast.Blocks
	refs    int
}

// term is an entry of the index: where it is, and its sub-entries.
type term struct {
	anchors []string
	subs    map[string][]string
}

func newDoc(ctx context.Context, req render.Request, host render.Host) (*doc, error) {
	d := &doc{
		ctx: ctx, req: req, host: host, root: req.Document, attrs: req.Document.Attributes,
		unset: map[string]bool{}, told: map[string]bool{}, ids: map[ast.Block]string{}, used: map[string]bool{},
		titles: map[string]string{}, noteByID: map[string]*note{}, blockNotes: map[string]*ast.BlockNode{},
		terms: map[string]*term{}, out: &strings.Builder{}, eq: map[*ast.BlockNode]string{}, eqID: map[string]string{},
	}
	if d.attrs == nil {
		d.attrs = map[string]string{}
	}
	for _, u := range d.root.Unset {
		d.unset[u] = true
	}
	switch v := strings.ToLower(req.Options["embedded"]); v {
	case "", "false":
	case "true":
		d.embedded = true
	default:
		return nil, fmt.Errorf("html5: the option embedded is %q: write true or false", v)
	}
	if _, ok := d.attrs["embedded"]; ok {
		d.embedded = true
	}
	switch v := req.Options["stem"]; v {
	case "", "mathml", "mathjax", "source":
	default:
		return nil, fmt.Errorf("html5: the option stem is %q: write mathml, mathjax or source", v)
	}
	switch v := req.Options["admonition"]; v {
	case "", "table", "div":
	default:
		return nil, fmt.Errorf("html5: the option admonition is %q: write table or div", v)
	}
	switch v := strings.ToLower(req.Options["allow-remote-scripts"]); v {
	case "", "false":
	case "true":
		d.allowRemoteScripts = true
	default:
		return nil, fmt.Errorf("html5: the option allow-remote-scripts is %q: write true or false", v)
	}
	var err error
	if d.theme, err = loadTheme(req); err != nil {
		return nil, err
	}
	d.rtl = common.IsRTL(d.attrs)
	d.lang = d.attrs["lang"]
	if d.lang == "" {
		d.lang = "en"
	}
	d.secNum = common.NumberSections(d.root, d.label("caption.appendix"))
	d.xrefText = resolve.StyleXrefs(d.root, d.secNum, d.label)
	return d, nil
}

// has tells whether a document attribute is set.
func (d *doc) has(name string) bool {
	_, ok := d.attrs[name]
	return ok && !d.unset[name]
}

// label is a word the renderer adds to the document: the attribute of the
// document if it sets one, else the label of the request, else English.
func (d *doc) label(key string) string {
	if attr, ok := locale.AttributeOf(key); ok {
		if v := strings.TrimSpace(d.attrs[attr]); v != "" {
			return v
		}
	}
	if v := d.req.Labels[key]; v != "" {
		return v
	}
	en, _ := locale.English(key)
	return en
}

func (d *doc) isUnset(key string) bool {
	attr, ok := locale.AttributeOf(key)
	return ok && d.unset[attr]
}

// note reports a diagnostic once for a code and a message.
func (d *doc) note(sev render.Severity, code string, sp ast.Span, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if d.told[code+"\x00"+msg] {
		return
	}
	d.told[code+"\x00"+msg] = true
	d.host.Report(render.Diagnostic{Severity: sev, Code: code, Message: msg, Span: sp})
}

func (d *doc) unsupported(sp ast.Span, why string) {
	d.note(render.SeverityInfo, "html.unsupported", sp, "%s", why)
}

func meta(b ast.Block) *ast.BlockMeta {
	switch b := b.(type) {
	case *ast.Section:
		return &b.BlockMeta
	case *ast.Paragraph:
		return &b.BlockMeta
	case *ast.BlockNode:
		return &b.BlockMeta
	case *ast.List:
		return &b.BlockMeta
	case *ast.Break:
		return &b.BlockMeta
	case *ast.Macro:
		return &b.BlockMeta
	case *ast.Table:
		return &b.BlockMeta
	}
	return nil
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// autoID is the id Asciidoctor gives a section from its title: idprefix
// (default _), the lower case words joined by idseparator (default _).
func (d *doc) autoID(title string) string {
	prefix, sep := "_", "_"
	if v, ok := d.attrs["idprefix"]; ok {
		prefix = v
	}
	if v, ok := d.attrs["idseparator"]; ok && v != "" {
		sep = v
	}
	words := nonWord.ReplaceAllString(strings.ToLower(title), sep)
	words = strings.Trim(words, sep)
	return d.unique(prefix + words)
}

// unique makes an id that no other block has.
func (d *doc) unique(id string) string {
	name := id
	for i := 2; d.used[name]; i++ {
		name = id + "_" + strconv.Itoa(i)
	}
	d.used[name] = true
	return name
}

// collect reads the document once before it is written: the ids, the lines of
// the table of contents and of the lists of figures and tables, the text of
// a cross-reference, the footnotes that are blocks.
func (d *doc) collect() {
	// ids that the author gave come first, so that a generated one never takes them
	common.Walk(d.root.Blocks, func(b ast.Block) {
		if m := meta(b); m != nil && m.ID != "" {
			d.used[m.ID] = true
			d.ids[b] = m.ID
		}
	})
	fig, tab, eqCount := 0, 0, 0
	lists := false // a list of figures or tables needs ids to link to
	common.Walk(d.root.Blocks, func(b ast.Block) {
		if m, ok := b.(*ast.Macro); ok && (m.Name == "lof" || m.Name == "lot") {
			lists = true
		}
	})
	common.Walk(d.root.Blocks, func(b ast.Block) {
		switch b := b.(type) {
		case *ast.Section:
			if d.ids[b] == "" && !common.Discrete(b) && !d.unset["sectids"] {
				d.ids[b] = d.autoID(ast.PlainText(b.Title))
			}
			if id := d.ids[b]; id != "" {
				d.titles[id] = strings.TrimSpace(ast.PlainText(b.Title))
			}
			if !common.Discrete(b) && b.Style != "index" {
				d.heads = append(d.heads, entry{level: b.Level, text: d.headingText(b), id: d.ids[b]})
			}
		case *ast.Macro:
			if b.Name == "image" && len(b.Title) > 0 {
				text := d.caption("caption.figure", &fig, b.Title)
				d.figs = append(d.figs, entry{text: text, id: d.listID(b, lists)})
				d.noteTitle(b.ID, d.label("caption.figure"), fig, b.Title)
			}
		case *ast.Table:
			if len(b.Title) > 0 {
				text := d.caption("caption.table", &tab, b.Title)
				d.tabs = append(d.tabs, entry{text: text, id: d.listID(b, lists)})
				d.noteTitle(b.ID, d.label("caption.table"), tab, b.Title)
			}
		case *ast.BlockNode:
			if b.Name == "open" && b.Style == "footnote" && b.ID != "" {
				d.blockNotes[b.ID] = b
			}
			if b.Name == "stem" && strings.TrimSpace(b.Lines) != "" {
				if label := common.EquationLabel(b.Lines, d.hasEquationNumber(b), &eqCount); label != "" {
					d.eq[b] = label
					if b.ID != "" {
						d.eqID[b.ID] = label
					}
				}
			}
		}
		if m := meta(b); m != nil && m.ID != "" && d.titles[m.ID] == "" {
			if m.Reftext != "" {
				d.titles[m.ID] = m.Reftext
			} else if len(m.Title) > 0 {
				d.titles[m.ID] = strings.TrimSpace(ast.PlainText(m.Title))
			}
		}
	})
}

// noteTitle sets the text of an xref to a captioned block: "Figure 2".
func (d *doc) noteTitle(id, label string, n int, title ast.Inlines) {
	if id == "" || d.isUnset("caption.figure") && label == d.label("caption.figure") {
		return
	}
	d.titles[id] = label + " " + strconv.Itoa(n)
}

func (d *doc) listID(b ast.Block, lists bool) string {
	if lists {
		return d.blockID(b)
	}
	return ""
}

// blockID is the id of a block, made up when it has none (a list of figures
// needs a place to link to).
func (d *doc) blockID(b ast.Block) string {
	if id := d.ids[b]; id != "" {
		return id
	}
	id := d.unique("_" + strings.ToLower(b.Kind()) + "_" + strconv.Itoa(len(d.ids)+1))
	d.ids[b] = id
	return id
}

// caption is "Figure 3. title" as plain text, for a list of figures: the
// number counts only when the document does not unset the label.
func (d *doc) caption(key string, n *int, title ast.Inlines) string {
	text := ast.PlainText(title)
	if d.isUnset(key) {
		return text
	}
	*n++
	return d.label(key) + " " + strconv.Itoa(*n) + ". " + text
}

// headingText is the title of a section, with its number.
func (d *doc) headingText(s *ast.Section) string {
	title := strings.TrimSpace(ast.PlainText(s.Title))
	if n := d.secNum[s]; n != "" {
		return strings.TrimSpace(n) + " " + title
	}
	return title
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

// esc escapes text for an element or a quoted attribute.
func esc(s string) string { return escaper.Replace(s) }

// attrList writes name="value" pairs, leaving out an empty value.
func attrList(kv ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			b.WriteString(" " + kv[i] + `="` + esc(kv[i+1]) + `"`)
		}
	}
	return b.String()
}

// classes joins class names, leaving out the empty ones.
func classes(names ...string) string {
	var out []string
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return strings.Join(out, " ")
}

func (d *doc) bytes() []byte { return d.result }

// hasEquationNumber tells whether a display formula is numbered: the document
// sets eqnums (and not to none), or the block has an id.
func (d *doc) hasEquationNumber(b *ast.BlockNode) bool {
	if v, ok := d.attrs["eqnums"]; ok && v != "none" {
		return true
	}
	return b.ID != ""
}
