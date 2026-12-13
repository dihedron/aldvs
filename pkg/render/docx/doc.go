package docx

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/locale"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

// pages are the sizes of the option page-size, in twentieths of a point.
var pages = map[string][2]int{
	"A3": {16838, 23811}, "A4": {11906, 16838}, "A5": {8391, 11906},
	"LETTER": {12240, 15840}, "LEGAL": {12240, 20160},
}

// doc is the state of one conversion.
type doc struct {
	ctx   context.Context
	req   render.Request
	host  render.Host
	root  *ast.Document
	attrs map[string]string
	unset map[string]bool
	told  map[string]bool

	look         *look
	margin       int
	sects        int
	pageW, pageH int
	textW        int    // the width of the text, in twips
	mar          [4]int // top, right, bottom, left, in twips
	hdr, ftr     int    // the distance of the running head and foot from the edge

	out   *strings.Builder // where the blocks go: the body, or a footnote
	rels  *relSet          // the relationships of that part
	docR  *relSet
	noteR *relSet

	media    map[string]*medium
	mediaSeq []*medium
	drawN    int

	notes      strings.Builder
	noteN      int
	noteRef    map[string]string // footnote id → the bookmark of its first reference
	blockNotes map[string]*ast.BlockNode

	nums []numDef

	bmByID   map[string]string
	bmUsed   map[string]bool
	xrefText map[*ast.Xref]string
	bmN      int
	bmID     int
	anchors  map[ast.Block]string
	pending  string // a bookmark for the next paragraph

	heads []entry
	figs  []entry
	tabs  []entry
	terms map[string]map[string]bool

	secNum map[*ast.Section]string

	fig, tab, ex int
	eq           map[*ast.BlockNode]string // the labels of the numbered or tagged display formulas
	eqID         map[string]string

	indent   int    // the left margin of the content, in twips
	rind     int    // the right margin
	pdefault string // the style of a paragraph that names none
	verse    bool
	noteMode bool
	box      []boxCtx
	rtl      bool
	first    string // runs the next paragraph starts with (the mark of a footnote)

	listDepth        int
	cell             int   // the width of the cell the content is in, in twips; 0 outside a table
	base             style // the style of the runs of a cell
	cellAlign        string
	macros           map[string]string
	sectType         string
	toc              bool
	lang             string
	highlightedBytes int
}

// entry is a line of a table of contents, of figures, of tables.
type entry struct {
	level int
	text  string
	bm    string
}

func newDoc(ctx context.Context, req render.Request, host render.Host) (*doc, error) {
	d := &doc{
		ctx: ctx, req: req, host: host, root: req.Document, attrs: req.Document.Attributes,
		unset: map[string]bool{}, told: map[string]bool{}, media: map[string]*medium{},
		noteRef: map[string]string{}, blockNotes: map[string]*ast.BlockNode{}, bmByID: map[string]string{}, bmUsed: map[string]bool{},
		anchors: map[ast.Block]string{}, terms: map[string]map[string]bool{}, eq: map[*ast.BlockNode]string{}, eqID: map[string]string{},
		sectType: "nextPage",
	}
	if d.attrs == nil {
		d.attrs = map[string]string{}
	}
	for _, u := range d.root.Unset {
		d.unset[u] = true
	}
	var err error
	if d.look, err = loadLook(req.ThemeRef, req.ThemePacks); err != nil {
		return nil, fmt.Errorf("docx: the theme is not valid: %w", err)
	}
	size := strings.ToUpper(strings.TrimSpace(req.Options["page-size"]))
	if size == "" {
		size = d.look.page
	}
	p, ok := pages[size]
	if !ok {
		return nil, fmt.Errorf("docx: the option page-size is %q: use A3, A4, A5, Letter or Legal", req.Options["page-size"])
	}
	for _, w := range d.look.warnings {
		d.note(render.SeverityWarning, "docx.font", ast.Span{}, "%s", w)
	}
	d.pageW, d.pageH = p[0], p[1]
	d.margin = d.look.margin
	d.mar = [4]int{d.margin, d.margin, d.margin, d.margin}
	d.hdr, d.ftr = 709, 709
	if t := d.look.tpl; t != nil && t.page && req.Options["page-size"] == "" {
		// the page of the template, unless the option asks for another
		d.pageW, d.pageH, d.mar, d.hdr, d.ftr = t.w, t.h, t.mar, t.hdr, t.ftr
	}
	d.textW = d.pageW - d.mar[1] - d.mar[3]
	d.out = &strings.Builder{}
	d.docR, d.noteR = &relSet{}, &relSet{}
	d.rels = d.docR
	d.rtl = common.IsRTL(d.attrs)
	d.lang = d.attrs["lang"]
	if d.lang == "" {
		d.lang = "en-US"
	}
	d.secNum = common.NumberSections(d.root, d.label("caption.appendix"))
	d.xrefText = resolve.StyleXrefs(d.root, d.secNum, d.label)
	return d, nil
}

// label is a word the renderer adds to the document, by its key in
// pkg/locale: the attribute of the document if it sets one, else the label
// of the request, else English.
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

// isUnset tells whether the document unsets the attribute of a label.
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
	d.note(render.SeverityInfo, "docx.unsupported", sp, "%s", why)
}

// anchor gives a block the name of a bookmark: its id, else a generated name.
func (d *doc) anchor(blk ast.Block, id string) string {
	if n, ok := d.anchors[blk]; ok {
		return n
	}
	var name string
	if id != "" {
		name = d.bookmarkOf(id)
	} else {
		d.bmN++
		name = "_Toc" + strconv.Itoa(100000+d.bmN)
		d.bmUsed[name] = true
	}
	d.anchors[blk] = name
	return name
}

// bookmarkOf is the bookmark name of an id of the document, the same every time.
func (d *doc) bookmarkOf(id string) string {
	if n, ok := d.bmByID[id]; ok {
		return n
	}
	name := bmName(id)
	for base, i := name, 2; d.bmUsed[name]; i++ {
		s := "_" + strconv.Itoa(i)
		rs := []rune(base)
		name = string(rs[:min(len(rs), 40-len(s))]) + s
	}
	d.bmUsed[name] = true
	d.bmByID[id] = name
	return name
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

// inlines visits every inline of a run of inlines, the ones inside
// emphasis and links too.
func inlines(in ast.Inlines, fn func(ast.Inline)) {
	for _, n := range in {
		fn(n)
		switch n := n.(type) {
		case *ast.Strong:
			inlines(n.Content, fn)
		case *ast.Emphasis:
			inlines(n.Content, fn)
		case *ast.Monospace:
			inlines(n.Content, fn)
		case *ast.Mark:
			inlines(n.Content, fn)
		case *ast.Superscript:
			inlines(n.Content, fn)
		case *ast.Subscript:
			inlines(n.Content, fn)
		case *ast.Link:
			inlines(n.Content, fn)
		case *ast.Xref:
			inlines(n.Content, fn)
		case *ast.Footnote:
			inlines(n.Content, fn)
		}
	}
}

// collect reads the document once before it is written: the bookmarks, the
// headings and captions for the lists, the index terms, the numbers of the
// equations and the blocks that are footnotes.
func (d *doc) collect() {
	fig, tab, eqCount := 0, 0, 0
	visit := func(in ast.Inlines) {
		inlines(in, func(n ast.Inline) {
			switch n := n.(type) {
			case *ast.Anchor:
				d.bookmarkOf(n.ID)
			case *ast.IndexTerm:
				d.addTerm(n.Terms)
			}
		})
	}
	common.Walk(d.root.Blocks, func(b ast.Block) {
		m := meta(b)
		if m == nil {
			return
		}
		if m.ID != "" {
			d.anchor(b, m.ID)
		}
		visit(m.Title)
		switch b := b.(type) {
		case *ast.Section:
			name := d.anchor(b, b.ID)
			if !common.Discrete(b) && b.Style != "index" {
				d.heads = append(d.heads, entry{level: b.Level, text: d.headingText(b), bm: name})
			}
		case *ast.Paragraph:
			visit(b.Content)
		case *ast.List:
			for _, it := range b.Items {
				for _, term := range it.Terms {
					visit(term)
				}
			}
		case *ast.Macro:
			if b.Name == "image" && len(b.Title) > 0 {
				d.figs = append(d.figs, entry{text: d.caption("caption.figure", &fig, b.Title), bm: d.anchor(b, b.ID)})
			}
		case *ast.Table:
			if len(b.Title) > 0 {
				d.tabs = append(d.tabs, entry{text: d.caption("caption.table", &tab, b.Title), bm: d.anchor(b, b.ID)})
			}
		case *ast.BlockNode:
			switch {
			case b.Name == "open" && b.Style == "footnote" && b.ID != "":
				d.blockNotes[b.ID] = b
			case b.Name == "stem" && strings.TrimSpace(b.Lines) != "":
				if label := common.EquationLabel(b.Lines, d.hasEquationNumber(b), &eqCount); label != "" {
					d.eq[b] = label
					if b.ID != "" {
						d.eqID[b.ID] = label
					}
				}
			}
		}
	})
	visit(d.root.Title)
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

func (d *doc) addTerm(terms []string) {
	if len(terms) == 0 || strings.TrimSpace(terms[0]) == "" {
		return
	}
	if d.terms[terms[0]] == nil {
		d.terms[terms[0]] = map[string]bool{}
	}
	if len(terms) > 1 && strings.TrimSpace(terms[1]) != "" {
		d.terms[terms[0]][terms[1]] = true
	}
}

// headingText is the title of a section, with its number.
func (d *doc) headingText(s *ast.Section) string {
	title := strings.TrimSpace(ast.PlainText(s.Title))
	if n := d.secNum[s]; n != "" {
		return strings.TrimSpace(n) + " " + title
	}
	return title
}

func (d *doc) hasEquationNumber(b *ast.BlockNode) bool {
	if v, ok := d.attrs["eqnums"]; ok && v != "none" {
		return true
	}
	return b.ID != ""
}

func sortedKeys(m map[string]map[string]bool) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Slice(ks, func(i, j int) bool {
		a, b := strings.ToLower(ks[i]), strings.ToLower(ks[j])
		if a != b {
			return a < b
		}
		return ks[i] < ks[j]
	})
	return ks
}
