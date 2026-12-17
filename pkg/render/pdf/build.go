package pdf

import (
	"context"
	"fmt"
	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/internal/pikchr"
	"github.com/dihedron/aldvs/pkg/render/common"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/dihedron/aldvs/patterns"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	xref "github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/pdf"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/svgreader"
	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
	"github.com/dihedron/aldvs/pkg/theme"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/document"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/font"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// maxPages is the most pages a document may have (rule P-10).
const maxPages = 20000

type builder struct {
	labelLang string            // the language of labels, "" for the document's
	labels    map[string]string // the words the renderer adds, see labels.go
	fontData  map[string][]byte // the regular file of each font of the theme
	otFonts   map[string]*ot.Font
	mathFnt   *font.Font                // the math font, see math.go
	macros    map[string]string         // the TeX commands of the document, see math.go
	eqNum     map[*ast.BlockNode]string // the label of each numbered or tagged display formula: (1), (3a)
	eqID      map[string]string         // the same by id, for references
	obs       render.Observer           // told how far the pass has got
	done      int                       // the blocks built in this pass
	total     int                       // the blocks of the document
	float     *floated                  // a picture waiting for the paragraph that runs round it
	ctx       context.Context
	f         *frontend.Document
	th        *Theme
	host      render.Host
	fam       map[string]*frontend.FontFamily
	width     bag.ScaledPoint
	blocks    []flow.Block
	// pending are the footnotes of the block being built; add gives them to it
	pending []*node.VList
	// noteWidth is the width footnotes are set in: that of the page's text
	noteWidth bag.ScaledPoint
	warned    map[string]bool
	// pageBreak makes the next block start a page
	pageBreak bool
	// pageBreakOdd: the next block starts a right-hand page
	pageBreakOdd     bool
	attrs            map[string]string
	unset            []string // attributes the document unsets
	highlightedBytes int
	alignRole        string                       // text-center and its kin: the alignment of the block being set
	flags            frontend.TypesettingSettings // bold, italic and lines that the roles of the block give its text
	// pendingID is the anchor of the block being built; the first text of the
	// block takes it as its destination.
	pendingID string
	at        ast.Span // the block being set: where a report about its text points
	inCode    bool     // setting the text of a code span: see codeBreaks
	outline   []heading
	figures   int
	chapter   int // the chapters of a book so far; the numbers of captions may start again at each
	// files are the image files embedded, by the hash of their content
	files map[[32]byte]*pdf.Imagefile
	// svgs caches parsed SVG documents by content hash across passes and pages
	svgs map[[32]byte]*svgreader.Document
	// themeImgs caches theme pack image reads by target name across pages
	themeImgs map[string]cachedThemeImg
	// mcache caches Mermaid fonts and rendered SVGs across passes
	mcache   *mermaidCache
	codes    *barcode.Cache // the QR codes and barcodes, drawn once across passes
	pikchrs  *pikchr.Cache  // the Pikchr diagrams, drawn once across passes
	examples int
	tables   int
	// rtl: the document is set right to left (see direction.go)
	rtl bool
	// blockNotes are the [footnote] blocks by id; noted the ones set in this pass
	blockNotes map[string]*ast.BlockNode
	noted      map[string]bool
	// caps are the captions of this pass, prevCaps those of the pass before
	caps, prevCaps []caption
	areaH          bag.ScaledPoint
	pageW, pageH   bag.ScaledPoint // the size of a page of the document, for a cover
	hangExtra      bag.ScaledPoint // room for a long list number, see item
	lang           string          // the language of the block being set, when it has its own
	anon           int
	// ids are the anchors of the sections, made before the first pass so that
	// the table of contents can name sections that come later.
	ids      map[*ast.Section]string
	nums     map[*ast.Section]string // the numbers of the sections, when they are numbered
	xrefText map[*ast.Xref]string
	// pages is where each section began in the pass before.
	pages pageMap
	// terms are the index entries of the document, from the tree
	terms map[string][]string
	// pendingTerms are the index terms of the block being built
	pendingTerms []string
	diags        []render.Diagnostic
	root         ast.Blocks // the blocks of the document
	// ua: the file is PDF/UA, so every block is tagged with a structure role
	ua bool
	// areas are the text areas of a portrait and a landscape page; landscape
	// says which the builder sets for. pendingArea goes with the next block
	// when the layout changes.
	areas       [2]flow.Area
	landscape   bool
	pendingArea *flow.Area
	// parent is the structure element the blocks being built belong to, such
	// as the body of a list item; nil means the document
	parent *document.StructureElement
	// sigReg tracks signature field IDs and caps per document pass
	sigReg *common.SignatureRegistry
}

// heading is a section for the outline.
type heading struct {
	level   int
	title   string
	id      string
	chapter bool // a level 1 section that is a chapter (not front matter)
}

const linkColor = "#2156a5"

// typeset builds the PDF of doc in w.
func typeset(ctx context.Context, doc *ast.Document, th *Theme, o options, host render.Host, w io.Writer) error {
	f, err := frontend.NewForWriter(w)
	if err != nil {
		return err
	}
	pw, ph, err := th.pageSize()
	if err != nil {
		return err
	}
	if o.pageSize != "" {
		over := &Theme{}
		over.Page.Size = o.pageSize
		if pw, ph, err = over.pageSize(); err != nil {
			return fmt.Errorf("pdf: the option page-size: %w", err)
		}
	}
	f.Doc.DefaultPageWidth, f.Doc.DefaultPageHeight = pw, ph
	f.Doc.CreationDate = o.created
	f.Doc.SuppressInfo = o.fixed
	f.Doc.Creator = "aldvs"
	f.Doc.Format = o.format
	if !o.compress {
		f.Doc.CompressLevel = 0
	}
	if err := setLanguage(f, doc, th, host); err != nil {
		return err
	}
	f.Doc.Title = ast.PlainText(doc.Title)
	f.Doc.Author = doc.Attributes["author"]

	if o.format.IsPDFUA() {
		f.SetRootStructureElement(&document.StructureElement{Role: "Document"})
	}
	b := &builder{
		ua: o.format.IsPDFUA(), ctx: ctx, f: f, th: th, host: host,
		fam: map[string]*frontend.FontFamily{}, warned: map[string]bool{},
		attrs: doc.Attributes, unset: doc.Unset,
		files: map[[32]byte]*pdf.Imagefile{}, svgs: map[[32]byte]*svgreader.Document{},
		themeImgs: map[string]cachedThemeImg{}, mcache: &mermaidCache{svgs: map[[32]byte]mermaidEntry{}}, codes: &barcode.Cache{}, pikchrs: &pikchr.Cache{},
		labels: o.labels, labelLang: o.labelLang, fontData: map[string][]byte{},
	}
	b.rtl = documentIsRTL(doc.Attributes)
	if err := b.loadFonts(); err != nil {
		return err
	}
	ml, mr := th.sideMargins()
	area := flow.Area{
		Width:  pw - ml - mr,
		Height: ph - th.Page.Margin.Top.SP - th.Page.Margin.Bottom.SP,
	}
	if area.Width < bag.MustSP("20mm") || area.Height < bag.MustSP("20mm") {
		return fmt.Errorf("pdf: the margins leave no room for text on a page of %v by %v", pw, ph)
	}
	area.NoteSeparator = b.noteSeparator(area.Width)
	b.width, b.areaH, b.noteWidth = area.Width, area.Height, area.Width
	b.pageW, b.pageH = pw, ph
	b.areas[0] = area
	b.areas[1] = flow.Area{Width: ph - ml - mr, Height: pw - th.Page.Margin.Top.SP - th.Page.Margin.Bottom.SP}
	b.areas[1].NoteSeparator = b.noteSeparator(b.areas[1].Width)
	b.root = doc.Blocks
	b.ids = map[*ast.Section]string{}
	b.assignIDs(doc.Blocks)
	b.nums = numberSections(doc, b.appendixLabel(th.Heading.Font))
	b.xrefText = xref.StyleXrefs(doc, b.nums, b.labelText)
	b.pages = pageMap{}
	b.terms = collectTerms(doc.Blocks)
	b.blockNotes, b.noted = collectBlockNotes(doc.Blocks), map[string]bool{}
	b.eqNum, b.eqID = map[*ast.BlockNode]string{}, map[string]string{}
	b.obs, b.total = render.ObserverOf(host), countBlocks(doc.Blocks)
	b.obs.Begin(b.total)
	b.numberEquations(doc.Blocks)
	_, wantTOC := doc.Attributes["toc"]
	wantTOC = wantTOC || hasIndexSection(doc.Blocks) || hasLists(doc.Blocks)
	var placements []flow.Placement
	for pass := 1; ; pass++ {
		if err := b.build(doc, area); err != nil {
			for _, d := range b.diags {
				host.Report(d)
			}
			return err
		}
		if placements, err = flow.Layout(b.blocks, area); err != nil {
			return err
		}
		if n := placements[len(placements)-1].Page; n > maxPages {
			return fmt.Errorf("pdf: the document has more than %d pages", maxPages)
		}
		if !wantTOC {
			break
		}
		got := b.pagesOf(placements)
		if got.equal(b.pages) {
			break
		}
		prev := b.caps
		b = b.fresh(got)
		b.prevCaps = prev
		b.obs.Phase(fmt.Sprintf("pass %d", pass+1))
		b.obs.Begin(b.total)
		if pass == maxTOCPasses {
			// the numbers of the last pass are shown; they may be a page off
			if err := b.build(doc, area); err != nil {
				return err
			}
			if placements, err = flow.Layout(b.blocks, area); err != nil {
				return err
			}
			b.report(render.SeverityWarning, "pdf.toc", ast.Span{}, "the table of contents did not settle in %d passes: some page numbers may be wrong", maxTOCPasses)
			break
		}
	}
	b.obs.Pages(placements[len(placements)-1].Page)
	for _, p := range placements {
		if p.Overflow && !p.Bleed {
			host.Report(render.Diagnostic{Severity: render.SeverityWarning, Code: "pdf.overflow", Message: "a block is taller than a page and was placed alone"})
			break
		}
	}
	run := b.running(placements, doc)
	err = flow.Ship(f.Doc, placements, flow.Template{
		Left: ml, Top: th.Page.Margin.Top.SP, LeftOf: mirror(th, ml, mr, b.folios(placements)),
		Head: run(th.Header, false), HeadTop: th.Header.Distance.SP,
		Under: b.underlay(placements),
		Foot:  run(th.Footer, true), FootTop: ph - th.Footer.Distance.SP,
		Height: area.Height, NoteSeparator: area.NoteSeparator,
		Right: mr, Bottom: th.Page.Margin.Bottom.SP,
	})
	if err != nil {
		return err
	}
	for _, d := range b.diags { // the running heads and feet are made while shipping
		host.Report(d)
	}
	f.Doc.PDFWriter.Outlines = b.outlineTree()
	adoptTags(f.Doc)
	return f.Finish()
}

// maxTOCPasses is the most layouts made to settle the table of contents (P-14).
const maxTOCPasses = 3

// report keeps a diagnostic; only the last pass over the document reports.
func (b *builder) report(sev render.Severity, code string, sp ast.Span, format string, args ...any) {
	d := render.Diagnostic{Severity: sev, Code: code, Message: fmt.Sprintf(format, args...), Span: sp}
	b.diags = append(b.diags, d)
	if b.obs != nil {
		b.obs.Diagnostic(d)
	}
}

// build turns the document into blocks.
func (b *builder) build(doc *ast.Document, area flow.Area) error {
	if err := b.cover("front-cover-image", "Front cover"); err != nil {
		return err
	}
	if hasTitlePage(doc) && len(doc.Title) > 0 {
		if err := b.titlePage(doc); err != nil {
			return err
		}
	} else if len(doc.Title) > 0 {
		if err := b.title(doc); err != nil {
			return err
		}
	}
	if _, ok := doc.Attributes["toc"]; ok && doc.Attributes["toc-placement"] != "macro" {
		if err := b.toc(doc.Blocks); err != nil {
			return err
		}
	}
	if b.book() && len(b.blocks) > 0 { // the body begins on a page of its own
		b.pageBreak = true
	}
	if err := b.sequence(doc.Blocks, 0); err != nil {
		return err
	}
	b.obs.Step(b.total) // blocks counted that no pass builds (an empty cell) do not leave the bar short
	if b.attrs["back-cover-image"] != "" && len(b.blocks) > 0 {
		b.pageBreak = true
		if err := b.cover("back-cover-image", "Back cover"); err != nil {
			return err
		}
	}
	if len(b.blocks) == 0 { // an empty document still has a page
		vl, err := b.format([]any{" "}, nil, fontSerif, b.th.Base.Size.SP, b.th.Base.Leading.SP, area.Width, frontend.HAlignLeft)
		if err != nil {
			return err
		}
		b.blocks = append(b.blocks, flow.Block{Content: vl})
	}
	return nil
}

// fresh is a builder for another pass over the same document: what the
// passes share is kept, what a pass makes starts again.
func (b *builder) fresh(pages pageMap) *builder {
	n := *b
	n.blocks, n.pending, n.pendingTerms, n.outline, n.diags, n.caps = nil, nil, nil, nil, nil, nil
	n.noted = map[string]bool{}
	n.warned = map[string]bool{}
	n.sigReg = common.NewSignatureRegistry()
	n.figures, n.examples, n.tables, n.chapter, n.anon, n.pendingID, n.pageBreak, n.pageBreakOdd, n.done = 0, 0, 0, 0, 0, "", false, false, 0
	n.highlightedBytes = 0 // each pass highlights the same blocks
	n.pages = pages
	n.float = nil
	return &n
}

// blockTag is what a block tells the page builder, for the passes that need
// page numbers: the section it begins and the index terms it holds.
type blockTag struct {
	section string
	terms   []string
	// bare: the page has no running head or foot, as a cover or title page
	bare bool
}

// pageMap is where sections and index terms fell in a layout.
type pageMap struct {
	sections map[string]string
	terms    map[string][]int
}

func (m pageMap) equal(o pageMap) bool {
	return maps.Equal(m.sections, o.sections) && maps.EqualFunc(m.terms, o.terms, slices.Equal[[]int])
}

// pagesOf reads the pages of the sections and the terms from a layout; the
// pages are the numbers as printed.
func (b *builder) pagesOf(ps []flow.Placement) pageMap {
	m := pageMap{sections: map[string]string{}, terms: map[string][]int{}}
	f := b.folios(ps)
	for _, p := range ps {
		tag, ok := p.Tag.(blockTag)
		if !ok || p.Continued || p.Repeated {
			continue
		}
		if tag.section != "" {
			if _, seen := m.sections[tag.section]; !seen {
				m.sections[tag.section] = f.text(p.Page)
			}
		}
		for _, k := range tag.terms {
			if pg := m.terms[k]; len(pg) == 0 || pg[len(pg)-1] != f.n[p.Page] {
				m.terms[k] = append(pg, f.n[p.Page])
			}
		}
	}
	return m
}

// unsupported reports a kind of node once per document.
func (b *builder) unsupported(kind string, sp ast.Span, what string) {
	if b.warned[kind] {
		return
	}
	b.warned[kind] = true
	b.report(render.SeverityInfo, "pdf.unsupported", sp, "%s", what)
}

// The fonts the renderer itself asks for by name: the theme may replace
// their files, not their names.
const (
	fontSerif = "default-serif-font"
	fontSans  = "default-sans-font"
	fontMono  = "default-mono-font"
	// fontFallback is a font the theme may name for the scripts the main
	// fonts lack (Arabic, Hebrew): it comes after the font of the text and
	// before the mono font in the stack of a paragraph
	fontFallback = "fallback-font"
	// symbolFont is the built-in Noto Sans Mono under a name of its own: it
	// backs up every family for the arrows and bullets a theme's fonts lack
	symbolFont = "builtin-symbol-font"
)

// loadFonts makes a family of every font of the theme. A font whose regular
// file cannot be read is reported and stands for the font of the text; a
// style with no file is reported and left out.
func (b *builder) loadFonts() error {
	res := b.th.Resolved
	var lost []string
	for _, key := range sortedKeys(res.Fonts) {
		ref := res.Fonts[key]
		ff := b.f.NewFontFamily(key)
		for s := theme.StyleRegular; s <= theme.StyleBoldItalic; s++ {
			if !ref.Font.Has(s) {
				continue
			}
			data, err := res.ReadFont(key, s)
			if err == nil && s == theme.StyleRegular {
				b.fontData[key] = data
			}
			if err != nil {
				b.report(render.SeverityWarning, "pdf.font", ast.Span{}, "%v", err)
				if s == theme.StyleRegular {
					lost = append(lost, key)
					break
				}
				continue
			}
			weight, style := frontend.FontWeight400, frontend.FontStyleNormal
			if s == theme.StyleBold || s == theme.StyleBoldItalic {
				weight = frontend.FontWeight700
			}
			if s == theme.StyleItalic || s == theme.StyleBoldItalic {
				style = frontend.FontStyleItalic
			}
			if err := ff.AddMember(&frontend.FontSource{Name: key + " " + s.String(), Data: data}, weight, style); err != nil {
				return fmt.Errorf("pdf: font %s: %w", key, err)
			}
		}
		if !slices.Contains(lost, key) {
			b.fam[key] = ff
		}
	}
	if err := b.loadSymbolFont(); err != nil {
		return err
	}
	for _, key := range lost {
		b.report(render.SeverityWarning, "pdf.font", ast.Span{}, "theme %s: font %s is replaced by %s", res.Chain[len(res.Chain)-1].Manifest.Key(), key, b.th.Base.Font)
		b.fam[key] = b.fam[b.th.Base.Font]
	}
	if b.fam[b.th.Base.Font] == nil {
		return fmt.Errorf("pdf: the font of the text, %s, cannot be loaded", b.th.Base.Font)
	}
	return nil
}

// format sets text in a family of the theme and returns the lines.
func (b *builder) format(items []any, settings frontend.TypesettingSettings, role string, size, leading, width bag.ScaledPoint, align frontend.HorizontalAlignment, extra ...frontend.TypesettingOption) (*node.VList, error) {
	id := b.takeID()
	if b.rtl { // left and right mean the start and the end of the line
		align = mirrorAlign(align)
	}
	run := func(items []any, stretch bag.ScaledPoint) (*node.VList, error) {
		t := frontend.NewText()
		for k, v := range settings {
			t.Settings[k] = v
		}
		if b.rtl {
			t.Settings[frontend.SettingDirection] = frontend.DirectionRTL
		}
		if id != "" {
			t.Settings[frontend.SettingDest] = id
		}
		// The Noto text faces have no arrows; the mono face does, so it backs
		// up every family glyph by glyph.
		if main := b.fam[role]; main != nil {
			if st := b.stackFor(main); st != nil {
				t.Settings[frontend.SettingFontFamily] = main
				t.Settings[frontend.SettingFontFamilyStack] = st
			}
		}
		if _, set := settings[frontend.SettingLanguage]; !set && b.lang != "" && b.th.Base.Hyphenate {
			if l, err := frontend.GetLanguage(b.lang); err == nil && frontend.IsHyphenationSupported(b.lang) {
				t.Settings[frontend.SettingLanguage] = l
			}
		}
		t.Items = items
		opts := append([]frontend.TypesettingOption{frontend.Family(b.fam[role]), frontend.FontSize(size), frontend.Leading(leading), frontend.HorizontalAlign(align)}, extra...)
		if stretch > 0 {
			opts = append(opts, frontend.EmergencyStretch(stretch))
		}
		vl, _, err := b.f.FormatParagraph(t, width, opts...)
		return vl, err
	}
	vl, err := run(items, 0)
	if err != nil || !hasOverfull(vl) {
		return vl, err
	}
	return b.retryOverfull(vl, items, run, width, size)
}

// takeID returns the anchor waiting for a block and forgets it.
func (b *builder) takeID() string {
	id := b.pendingID
	b.pendingID = ""
	return id
}

func (b *builder) add(vl *node.VList, before, after bag.ScaledPoint, indent bag.ScaledPoint) *flow.Block {
	vl.ShiftX = indent
	if b.rtl { // the block keeps its distance from the edge, which is now the right one
		vl.ShiftX = b.width - indent - vl.Width
	}
	b.blocks = append(b.blocks, flow.Block{Content: vl, SpaceBefore: before, SpaceAfter: after, BreakBefore: b.pageBreak, BreakOdd: b.pageBreakOdd, Notes: b.pending, Area: b.pendingArea})
	b.pendingArea = nil
	// the rows of a table tag their own cells
	if b.ua && vl.Attributes["tag"] == nil && vl.Attributes["origin"] != "table" {
		b.tag(vl, "P", "")
	}
	b.pending = nil
	if len(b.pendingTerms) > 0 {
		b.blocks[len(b.blocks)-1].Tag = blockTag{terms: b.pendingTerms}
		b.pendingTerms = nil
	}
	b.pageBreak, b.pageBreakOdd = false, false
	return &b.blocks[len(b.blocks)-1]
}

// alignment is the alignment of the paragraphs: the one a role of the block
// asks for ([.text-center]), else the theme's.
func (b *builder) alignment() frontend.HorizontalAlignment {
	how := b.th.Base.Align
	if b.alignRole != "" {
		how = b.alignRole
	}
	switch how {
	case "justify":
		return frontend.HAlignJustified
	case "right":
		return frontend.HAlignRight
	case "center":
		return frontend.HAlignCenter
	}
	return frontend.HAlignLeft
}

// alignRoles are the roles that set the alignment of the paragraphs of a
// block, and of what is in it, as in Asciidoctor PDF.
var alignRoles = map[string]string{
	"text-left": "left", "text-right": "right", "text-center": "center", "text-justify": "justify",
}

// alignOf is the alignment the roles of a block ask for; the last role wins.
func alignOf(blk ast.Block) string {
	roles, _ := blockAttrs(blk)
	how := ""
	for _, r := range roles {
		if a, ok := alignRoles[r]; ok {
			how = a
		}
	}
	return how
}

func (b *builder) title(doc *ast.Document) error {
	t := b.th.Title
	items := b.inlines(doc.Title)
	vl, err := b.format(items, frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(t.Color),
	}, t.Font, t.Size.SP, t.Leading.SP, b.width, frontend.HAlignLeft)
	if err != nil {
		return err
	}
	details := titleDetails(doc)
	after := t.SpaceAfter.SP
	if len(details) > 0 {
		after = bag.MustSP("4pt")
	}
	b.add(vl, 0, after, 0).KeepWithNext = true
	b.retag(vl, "H1", "")
	// the author and the revision, under the title, as on a title page
	for i, line := range details {
		vl, err := b.format([]any{line}, frontend.TypesettingSettings{frontend.SettingColor: string(b.th.Base.Color)},
			b.th.Base.Font, b.th.Base.Size.SP, b.th.Base.Leading.SP, b.width, frontend.HAlignLeft)
		if err != nil {
			return err
		}
		gap := bag.MustSP("1pt")
		if i == len(details)-1 {
			gap = t.SpaceAfter.SP
		}
		b.add(vl, 0, gap, 0).KeepWithNext = true
	}
	return nil
}

// sequence turns blocks into flow blocks; depth is the indent in list levels.
func (b *builder) sequence(bs ast.Blocks, depth int) error {
	for _, blk := range bs {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		if p, ok := blk.(*ast.Paragraph); !ok || len(plainTitle(p)) > 0 {
			if err := b.flushFloat(); err != nil {
				return err
			}
		}
		if err := b.block(blk, depth); err != nil {
			return err
		}
		b.step()
	}
	return b.flushFloat()
}

func (b *builder) indent(depth int) bag.ScaledPoint {
	return bag.ScaledPoint(depth) * b.th.List.Indent.SP
}

func (b *builder) block(blk ast.Block, depth int) error {
	prevAt := b.at
	b.at = blk.Pos()
	defer func() { b.at = prevAt }()
	if l := blockLang(blk); l != "" { // [lang=de]: its words are hyphenated by German patterns
		prev, prevRTL := b.lang, b.rtl
		b.lang = l
		if _, fixed := b.attrs["dir"]; !fixed {
			b.rtl = isRTLLang(l)
		}
		defer func() { b.lang, b.rtl = prev, prevRTL }()
	}
	if a := alignOf(blk); a != "" {
		prev := b.alignRole
		b.alignRole = a
		defer func() { b.alignRole = prev }()
	}
	if restore := b.override(blk); restore != nil { // border-colour=black, [.red]: for this block and what is in it
		defer restore()
	}
	if id := blockID(blk); id != "" {
		b.pendingID = id
	}
	if t := plainTitle(blk); len(t) > 0 {
		if err := b.blockTitle(t, depth); err != nil {
			return err
		}
	}
	switch blk := blk.(type) {
	case *ast.Section:
		prev := b.setLayout(blk.Attributes["page-layout"])
		err := b.section(blk, depth)
		b.restoreLayout(prev)
		return err
	case *ast.Paragraph:
		if roles, _ := blockAttrs(blk); slices.Contains(roles, "dropcap") {
			return b.paragraph(b.dropCap(blk.Content), depth)
		}
		if blk.Style == "abstract" { // set apart from the text, in italics
			return b.paragraph(ast.Inlines{&ast.Emphasis{Content: blk.Content}}, depth)
		}
		return b.paragraph(blk.Content, depth)
	case *ast.BlockNode:
		return b.blockNode(blk, depth)
	case *ast.List:
		return b.list(blk, depth)
	case *ast.Break:
		if blk.Variant == "page" {
			b.pageBreak = true
			return nil
		}
		return b.rule(depth)
	case *ast.Macro:
		switch blk.Name {
		case "image":
			return b.imageBlock(blk, depth)
		case "toc":
			if _, ok := b.attrs["toc"]; ok {
				return b.toc(b.root)
			}
			return nil
		case "audio", "video":
			return b.media(blk, depth)
		case "pagebreak-odd": // an extension of aldvs: what follows starts a right-hand page
			b.pageBreakOdd = true
			return nil
		case "lof": // extensions of aldvs: the lists of figures and of tables
			return b.captionList("lof", "title.lof")
		case "lot":
			return b.captionList("lot", "title.lot")
		case "index": // an extension of aldvs: the entries of the index, here
			return b.indexEntries(nil)
		case "signature": // an extension of aldvs: a signature area (B-53)
			return b.signatureBlock(blk, depth)
		}
	case *ast.Table:
		return b.table(blk, depth)
	}
	b.unsupported("block:"+blk.Kind(), blk.Pos(), "a "+blk.Kind()+" is not supported and is left out")
	return nil
}

var spaces = regexp.MustCompile(`\s+`)

// paragraph sets inline text; a hard line break starts a paragraph of its own
// with no space before it.
func (b *builder) paragraph(in ast.Inlines, depth int) error {
	return b.text(in, depth, "")
}

// text is paragraph with a list marker that hangs in the margin: the first
// line starts at the indent, the text of every line at the indent and a level.
func (b *builder) text(in ast.Inlines, depth int, marker string) error {
	var lead []any
	if marker != "" {
		lead = []any{marker}
	}
	return b.lead(in, depth, lead)
}

// lead sets paragraphs of in; the first hangs behind lead, the marker of a
// list item, in the indent.
func (b *builder) lead(in ast.Inlines, depth int, lead []any) error {
	th := b.th
	segments := splitBreaks(in)
	for i, seg := range segments {
		items := b.inlines(seg)
		if len(items) == 0 && lead == nil {
			continue
		}
		settings := frontend.TypesettingSettings{frontend.SettingColor: string(th.Base.Color)}
		maps.Copy(settings, b.flags)
		var opts []frontend.TypesettingOption
		if lead != nil && i == 0 {
			hang := th.List.Indent.SP + b.hangExtra
			items = append(append(slices.Clone(lead), "\t"), items...)
			settings[frontend.SettingTabStops] = []frontend.TabStop{{Position: hang}}
			opts = append(opts, frontend.IndentLeft(hang, -1))
		}
		var vl *node.VList
		var err error
		var room bag.ScaledPoint
		rows := 0
		if b.float != nil && lead == nil && i == 0 {
			vl, room, rows, err = b.withFloat(items, settings, b.width-b.indent(depth))
		} else {
			vl, err = b.format(items, settings,
				th.Base.Font, th.Base.Size.SP, th.Base.Leading.SP, b.width-b.indent(depth), b.alignment(), opts...)
		}
		if err != nil {
			return err
		}
		after := th.Base.SpaceAfter.SP
		if i < len(segments)-1 {
			after = 0
		}
		bl := b.add(vl, 0, after+room, b.indent(depth))
		if rows > 0 {
			keepRows(bl, rows)
		}
	}
	return nil
}

func splitBreaks(in ast.Inlines) []ast.Inlines {
	var out []ast.Inlines
	var cur ast.Inlines
	for _, n := range in {
		if _, ok := n.(*ast.LineBreak); ok {
			out, cur = append(out, cur), nil
			continue
		}
		cur = append(cur, n)
	}
	return append(out, cur)
}

func (b *builder) rule(depth int) error {
	r := node.NewRule()
	r.Width, r.Height = b.width-b.indent(depth), bag.MustSP("0.5pt")
	b.add(node.Vpack(node.Hpack(r)), bag.MustSP("6pt"), bag.MustSP("10pt"), b.indent(depth))
	return nil
}

func (b *builder) blockNode(blk *ast.BlockNode, depth int) error {
	if isMermaid(blk) {
		return b.mermaid(blk, depth)
	}
	if barcode.IsBlock(blk.Name, blk.Style) {
		return b.codeBlock(blk, depth)
	}
	if isPikchr(blk) {
		return b.pikchrBlock(blk, depth)
	}
	switch blk.Name {
	case "stem":
		return b.formulaBlock(blk, depth)
	case "listing", "literal", "pass":
		lang := ""
		if blk.Name == "listing" {
			lang = blk.Attributes["language"]
		}
		return b.code(blk.Lines, lang, blk.Span, depth)
	case "admonition":
		return b.admonition(blk, depth)
	case "sidebar":
		return b.sidebar(blk, depth)
	case "example":
		return b.example(blk, depth)
	case "quote", "verse":
		return b.quote(blk, depth)
	case "open":
		if blk.Style == "footnote" { // set at the foot of the page, where footnote:id[] refers to it
			return nil
		}
		if blk.Style == "abstract" {
			return b.italicSequence(blk.Blocks)
		}
		if blk.Style == "signatures" {
			return b.signaturesBlock(blk, depth)
		}
	default:
		b.unsupported("block:"+blk.Name, blk.Span, "the "+blk.Name+" block is not supported: its content is shown")
	}
	return b.sequence(blk.Blocks, depth)
}

// code sets verbatim text in the monospace font on a background.
func (b *builder) code(text, lang string, sp ast.Span, depth int) error {
	if b.rtl { // code is written left to right, in a right to left document too
		b.rtl = false
		defer func() { b.rtl = true }()
	}
	c := b.th.Code
	text = markCallouts(strings.TrimRight(text, "\n"))
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var st boxStyle
	st.pad(b.th.codePadding())
	b.edge(&st, c.Edge, 0, rgb(c.Background))
	return b.box(st, depth, func(sub *builder) error {
		items := []any{text}
		if spans, ok := sub.highlight(lang, text, render.Diagnostic{Span: sp}); ok {
			items = spans
		}
		items = codeBreaksItems(sub.withCallouts(items, c.Size.SP))
		// pre-wrap: the spaces keep their width, and a line too long for the
		// box wraps at a space or after a separator, never with a hyphen
		set := frontend.TypesettingSettings{
			frontend.SettingWhiteSpace:         frontend.WhiteSpacePreWrap,
			frontend.SettingPreserveWhitespace: true,
			frontend.SettingColor:              string(c.Color),
		}
		b.noHyphens(set)
		vl, err := sub.format(items, set, c.Font, c.Size.SP, c.Leading.SP, sub.width, frontend.HAlignLeft)
		if err != nil {
			return err
		}
		sub.add(vl, 0, 0, 0)
		return nil
	})
}

func (b *builder) list(l *ast.List, depth int) error {
	root := b.container("L")
	if root != nil {
		switch l.Variant {
		case "ordered":
			root.ListNumbering = pdfListNumbering(common.OrderedStyle(l))
		case "unordered":
			root.ListNumbering = "Disc"
		}
	}
	return b.within(root, func() error {
		for i, it := range l.Items {
			item := b.container("LI")
			if err := b.within(item, func() error { return b.item(l, i, it, depth) }); err != nil {
				return err
			}
		}
		return nil
	})
}

// item sets one list item: the terms of a description list, then the first
// paragraph behind the marker, then the rest, deeper. The terms are the
// label of the item and the rest its body.
func (b *builder) item(l *ast.List, i int, it *ast.ListItem, depth int) error {
	marker := ""
	switch l.Variant {
	case "ordered":
		first, step := common.FirstNumber(l)
		marker = common.Number(common.OrderedStyle(l), first+i*step) + " "
	case "unordered":
		if m := bullet(l); m != "" {
			marker = m + " "
		}
	}
	if l.Variant != "ordered" && l.Variant != "unordered" && l.Variant != "description" {
		marker = "<" + strconv.Itoa(i+1) + "> " // callout list: the number is a disc
	}
	// a long number (10., iii.) pushes the text further, not into the number
	b.hangExtra = bag.ScaledPoint(max(0, utf8.RuneCountInString(strings.TrimSpace(marker))-2)) * b.th.Base.Size.SP * 6 / 10
	defer func() { b.hangExtra = 0 }()
	var lead []any
	switch {
	case it.Checked != nil:
		lead = b.checkbox(*it.Checked)
	case l.Variant == "callout":
		if disc := b.callout(i+1, b.th.Base.Size.SP); disc != nil {
			lead = []any{disc}
		} else {
			lead = []any{marker}
		}
	case marker != "":
		lead = []any{marker}
	}
	if len(it.Terms) > 0 {
		err := b.within(b.container("Lbl"), func() error {
			for _, term := range it.Terms {
				if err := b.paragraph(ast.Inlines{&ast.Strong{Content: term}}, depth); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return b.within(b.container("LBody"), func() error {
		rest := it.Blocks
		if len(rest) > 0 {
			if p, ok := rest[0].(*ast.Paragraph); ok && lead != nil {
				if err := b.lead(p.Content, depth, lead); err != nil {
					return err
				}
				rest = rest[1:]
			} else if lead != nil {
				if err := b.lead(nil, depth, lead); err != nil {
					return err
				}
			}
		}
		return b.sequence(rest, depth+1)
	})
}

func slicesConcat(rs ...[]*ast.Row) []*ast.Row {
	var out []*ast.Row
	for _, r := range rs {
		out = append(out, r...)
	}
	return out
}

// blocksText is the text of the paragraphs and verbatim blocks in bs.
func blocksText(bs ast.Blocks) string {
	var parts []string
	for _, blk := range bs {
		switch blk := blk.(type) {
		case *ast.Paragraph:
			parts = append(parts, ast.PlainText(blk.Content))
		case *ast.BlockNode:
			parts = append(parts, blk.Lines, blocksText(blk.Blocks))
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

// inlines converts inline nodes to the items of a Text.
func (b *builder) inlines(in ast.Inlines) []any {
	var out []any
	for _, n := range in {
		out = append(out, b.inline(n)...)
	}
	return out
}

func (b *builder) span(settings frontend.TypesettingSettings, in ast.Inlines) []any {
	t := frontend.NewText()
	for k, v := range settings {
		t.Settings[k] = v
	}
	t.Items = b.inlines(in)
	if len(t.Items) == 0 {
		return nil
	}
	return []any{t}
}

func (b *builder) inline(n ast.Inline) []any {
	th := b.th
	switch n := n.(type) {
	case *ast.Text:
		s := spaces.ReplaceAllString(n.Value, " ")
		if b.inCode {
			s = codeBreaks(s)
		}
		if s == "" {
			return nil
		}
		return []any{s}
	case *ast.Strong:
		return b.span(b.styled(frontend.TypesettingSettings{frontend.SettingFontWeight: frontend.FontWeight700}, n.Span, n.Roles, nil), n.Content)
	case *ast.Emphasis:
		return b.span(b.styled(frontend.TypesettingSettings{frontend.SettingStyle: frontend.FontStyleItalic}, n.Span, n.Roles, nil), n.Content)
	case *ast.Monospace:
		set := frontend.TypesettingSettings{
			frontend.SettingFontFamily: b.fam[th.Code.Font],
			frontend.SettingSize:       th.Base.Size.SP * 9 / 10,
		}
		b.noHyphens(set)
		prev := b.inCode
		b.inCode = true
		defer func() { b.inCode = prev }()
		return b.span(b.styled(set, n.Span, n.Roles, nil), n.Content)
	case *ast.Mark:
		set := markSettings(n.Roles)
		for k, v := range b.roleSettings(n.Roles) {
			set[k] = v
		}
		return b.span(set, n.Content)
	case *ast.Icon:
		return b.icon(n)
	case *ast.Superscript:
		return b.span(b.styled(frontend.TypesettingSettings{
			frontend.SettingSize: th.Base.Size.SP * 7 / 10, frontend.SettingYOffset: th.Base.Size.SP * 35 / 100}, n.Span, n.Roles, nil), n.Content)
	case *ast.Subscript:
		return b.span(b.styled(frontend.TypesettingSettings{
			frontend.SettingSize: th.Base.Size.SP * 7 / 10, frontend.SettingYOffset: -th.Base.Size.SP * 15 / 100}, n.Span, n.Roles, nil), n.Content)
	case *ast.Link:
		content := n.Content
		if len(content) == 0 {
			content = ast.Inlines{&ast.Text{Value: n.Target}}
		}
		return b.span(b.styled(frontend.TypesettingSettings{
			frontend.SettingColor:              linkColor,
			frontend.SettingTextDecorationLine: frontend.TextDecorationUnderline,
			frontend.SettingHyperlink:          document.Hyperlink{URI: n.Target},
		}, n.Span, nil, n.Attributes), content)
	case *ast.Xref:
		content := n.Content
		if t, ok := b.xrefText[n]; ok {
			content = ast.Inlines{&ast.Text{Span: n.Span, Value: t}}
		} else if eq, ok := b.equationRef(n); ok {
			content = eq
		}
		if len(content) == 0 {
			content = ast.Inlines{&ast.Text{Value: n.Target}}
		}
		if n.Ref == "" {
			return b.inlines(content)
		}
		return b.span(b.styled(frontend.TypesettingSettings{
			frontend.SettingColor:     linkColor,
			frontend.SettingHyperlink: document.Hyperlink{Local: n.Ref},
		}, n.Span, nil, n.Attributes), content)
	case *ast.Image:
		img, err := b.loadImage(n.Target, n.Attributes, b.width)
		if err != nil {
			b.report(render.SeverityWarning, "pdf.image", n.Span, "the image %q is left out: %v", n.Target, err)
			return []any{"[" + n.Alt + "]"}
		}
		if title := n.Attributes["title"]; title != "" {
			return []any{b.captioned(img, title)}
		}
		return []any{inlinePicture(img)}
	case *ast.Barcode:
		if pic, err := b.codePicture(n.Name, n.Data, n.Attributes, n.Span, b.width); err == nil {
			return []any{inlinePicture(pic)}
		}
		return []any{n.Data}
	case *ast.Footnote:
		if len(n.Content) > 0 {
			b.footnote(n)
		} else if blk, ok := b.blockNotes[n.ID]; ok && !b.noted[n.ID] {
			b.noted[n.ID] = true
			b.blockNote(n, blk)
		}
		return b.inline(&ast.Superscript{Content: ast.Inlines{&ast.Text{Value: strconv.Itoa(n.Number)}}})
	case *ast.Passthrough:
		return []any{n.Value}
	case *ast.Stem:
		if x, ok := n.Eqref(); ok && b.eqID[x.Ref] != "" { // a link to the equation, as <<id>>
			return b.inline(x)
		}
		return b.inlineFormula(n)
	case *ast.IndexTerm:
		b.pendingTerms = append(b.pendingTerms, termKey(n.Terms))
		if n.Visible {
			return []any{strings.Join(n.Terms, ", ")}
		}
	case *ast.Anchor:
		t := frontend.NewText()
		t.Settings[frontend.SettingDest] = n.ID
		t.Items = []any{"\u200b"}
		return []any{t}
	default:
		return []any{ast.PlainText(ast.Inlines{n})}
	}
	return nil
}

// blockID is the anchor of a block that can be the target of a link.
// blockLang is the language the attribute lang gives to a block and what is
// in it.
func blockLang(blk ast.Block) string {
	var attrs map[string]string
	switch blk := blk.(type) {
	case *ast.Section:
		attrs = blk.Attributes
	case *ast.Paragraph:
		attrs = blk.Attributes
	case *ast.BlockNode:
		attrs = blk.Attributes
	case *ast.List:
		attrs = blk.Attributes
	case *ast.Table:
		attrs = blk.Attributes
	}
	return strings.TrimSpace(attrs["lang"])
}

func blockID(blk ast.Block) string {
	switch blk := blk.(type) {
	case *ast.Paragraph:
		return blk.ID
	case *ast.BlockNode:
		return blk.ID
	case *ast.List:
		return blk.ID
	case *ast.Table:
		return blk.ID
	case *ast.Macro:
		return blk.ID
	}
	return ""
}

// outlineTree nests the headings by level. A heading that skips levels hangs
// from the nearest shallower one.
func (b *builder) outlineTree() []*pdf.Outline {
	var roots []*pdf.Outline
	type open struct {
		level int
		o     *pdf.Outline
	}
	var stack []open
	for _, h := range b.outline {
		o := &pdf.Outline{Title: h.title, Dest: h.id}
		for len(stack) > 0 && stack[len(stack)-1].level >= h.level {
			stack = stack[:len(stack)-1]
		}
		if len(stack) == 0 {
			roots = append(roots, o)
		} else {
			parent := stack[len(stack)-1].o
			parent.Children = append(parent.Children, o)
		}
		stack = append(stack, open{h.level, o})
	}
	return roots
}

// plainTitle is the title of a block that has no place of its own for it: the
// others (sections, figures, tables and the blocks that make a box) set it
// themselves.
func plainTitle(blk ast.Block) ast.Inlines {
	switch blk := blk.(type) {
	case *ast.Paragraph:
		return blk.Title
	case *ast.List:
		return blk.Title
	case *ast.BlockNode:
		if isMermaid(blk) || isPikchr(blk) || barcode.IsBlock(blk.Name, blk.Style) { // the figure has the title as its caption
			return nil
		}
		switch blk.Name {
		case "listing", "literal", "pass", "stem", "open":
			return blk.Title
		}
	}
	return nil
}

var patternsOnce sync.Once

// setLanguage gives the document its language: the lang attribute, English by
// default. Its hyphenation patterns come with the program; a language
// without patterns is set without hyphenation and reported (P-3).
func setLanguage(f *frontend.Document, doc *ast.Document, th *Theme, host render.Host) error {
	patternsOnce.Do(func() { frontend.AddPatternFS(patterns.FS) })
	tag := strings.TrimSpace(doc.Attributes["lang"])
	if tag == "" {
		tag = "en"
	}
	f.Doc.DefaultLanguageTag = tag
	if !th.Base.Hyphenate {
		l, err := frontend.GetLanguage("und")
		f.Doc.DefaultLanguage = l
		return err
	}
	if !frontend.IsHyphenationSupported(tag) {
		host.Report(render.Diagnostic{Severity: render.SeverityInfo, Code: "pdf.lang",
			Message: fmt.Sprintf("there are no hyphenation patterns for the language %q: words are not hyphenated", tag)})
	}
	l, err := frontend.GetLanguage(tag)
	if err != nil {
		return fmt.Errorf("pdf: language %q: %w", tag, err)
	}
	f.Doc.DefaultLanguage = l
	return nil
}

// book says the doctype is book: a title page, and chapters that begin a page.
func (b *builder) book() bool { return b.attrs["doctype"] == "book" }

// hasTitlePage says the document has a page for its title: the attribute
// title-page asks for it, and a book has one anyway.
func hasTitlePage(doc *ast.Document) bool {
	_, set := doc.Attributes["title-page"]
	return set || doc.Attributes["doctype"] == "book"
}

// markSettings are the settings of a span in #...#: with no role it is
// highlighted; the roles underline, overline and line-through draw those
// lines, and the role highlight adds the highlight back; other roles,
// which only a theme could style, change nothing.
func markSettings(roles []string) frontend.TypesettingSettings {
	if len(roles) == 0 {
		return frontend.TypesettingSettings{frontend.SettingBackgroundColor: "#ffff99"}
	}
	var lines frontend.TextDecorationLine
	set := frontend.TypesettingSettings{}
	for _, r := range roles {
		switch r {
		case "highlight":
			set[frontend.SettingBackgroundColor] = "#ffff99"
		case "underline":
			lines |= frontend.TextDecorationUnderline
		case "overline":
			lines |= frontend.TextDecorationOverline
		case "line-through":
			lines |= frontend.TextDecorationLineThrough
		}
	}
	if lines != 0 {
		set[frontend.SettingTextDecorationLine] = lines
	}
	return set
}

// section sets the heading of a section and what is in it.
func (b *builder) section(blk *ast.Section, depth int) error {
	restore := b.overrideHeading(blk) // [colour=red], [.red]: for the title only
	th := b.th
	level := min(max(blk.Level, 0), len(th.Heading.Levels)-1)
	l := th.Heading.Levels[level]
	id := b.ids[blk]
	b.pendingID = id
	if !discrete(blk) {
		b.outline = append(b.outline, heading{level: blk.Level, title: strings.TrimSpace(ast.PlainText(b.sectionTitle(blk))), id: id, chapter: blk.Level == 1 && !frontStyles[blk.Style]})
	}
	vl, err := b.format(b.inlines(b.sectionTitle(blk)), frontend.TypesettingSettings{
		frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(th.Heading.Color),
	}, th.Heading.Font, l.Size.SP, l.Leading.SP, b.width, frontend.HAlignLeft)
	if restore != nil {
		restore()
	}
	if err != nil {
		return err
	}
	if b.book() && blk.Level <= 1 && !discrete(blk) { // chapters and parts begin a page
		b.pageBreak = true
		if blk.Level == 1 && !frontStyles[blk.Style] {
			b.chapter++
			if th.Caption.Numbering == "chapter" {
				b.figures, b.tables, b.examples = 0, 0, 0
			}
			if err := b.chapterOpening(blk); err != nil {
				return err
			}
		}
	}
	bl := b.add(vl, l.SpaceBefore.SP, l.SpaceAfter.SP, 0)
	bl.KeepWithNext, bl.KeepTogether = true, true
	t, _ := bl.Tag.(blockTag)
	t.section = id
	bl.Tag = t
	b.retag(vl, "H"+strconv.Itoa(min(max(blk.Level, 0)+1, 6)), "")
	if blk.Style == "index" {
		if err := b.sequence(blk.Blocks, depth); err != nil {
			return err
		}
		return b.indexEntries(bl)
	}
	return b.sequence(blk.Blocks, depth)
}

// inlinePicture is the item of a line that shows a picture: a drawing sits on
// the baseline in a box of its own.
func inlinePicture(pic *picture) any {
	if rule, ok := pic.node.(*node.Rule); ok {
		box := node.Hpack(rule)
		box.Shift, box.Height, box.Depth = pic.h, pic.h, 0
		return box
	}
	return pic.node
}

// noHyphens keeps the text of set from being hyphenated, as TeX never
// hyphenates typewriter type: code breaks at its spaces, and a word too long
// for the line at its separators (overfull.go), never with a hyphen that is
// not in the source (B-49).
func (b *builder) noHyphens(set frontend.TypesettingSettings) {
	l, err := frontend.NoHyphenation()
	if err != nil {
		if !b.warned["nohyphens"] {
			b.warned["nohyphens"] = true
			b.report(render.SeverityWarning, "pdf.lang", b.at, "code may be hyphenated: %v", err)
		}
		return
	}
	set[frontend.SettingLanguage] = l
}

// codeSeparators are the characters of code after which a line may break.
const codeSeparators = "_/.:-=,;&?#"

// codeBreaks puts a zero width space (a place to break, not drawn and not in
// the text of the PDF) after each run of separators of code that a letter or
// a digit follows: a_long_identifier and a/long/path break there, never
// inside a word and never with a hyphen (B-49).
func codeBreaks(s string) string {
	if !strings.ContainsAny(s, codeSeparators) {
		return s
	}
	var out strings.Builder
	r := []rune(s)
	for i, c := range r {
		out.WriteRune(c)
		if strings.ContainsRune(codeSeparators, c) && i+1 < len(r) &&
			(unicode.IsLetter(r[i+1]) || unicode.IsDigit(r[i+1])) {
			out.WriteRune('\u200b')
		}
	}
	return out.String()
}

// codeBreaksItems applies codeBreaks to the strings of items, in the spans
// of a highlighted listing too.
func codeBreaksItems(items []any) []any {
	for i, it := range items {
		switch v := it.(type) {
		case string:
			items[i] = codeBreaks(v)
		case *frontend.Text:
			v.Items = codeBreaksItems(v.Items)
		}
	}
	return items
}

// mirror gives the left margin of a page when the theme mirrors its margins:
// the inner one on the right hand (odd) sheets, the outer one on the others.
func mirror(th *Theme, inner, outer bag.ScaledPoint, f folios) func(int) bag.ScaledPoint {
	if th.Page.Margin.Inner == nil {
		return nil
	}
	return func(page int) bag.ScaledPoint {
		if f.sheet[page]%2 == 1 {
			return inner
		}
		return outer
	}
}

// chapterOpening sets what comes before the title of a chapter: the start on
// a right hand page, the room at the top and the label.
func (b *builder) chapterOpening(blk *ast.Section) error {
	c := b.th.Heading.Chapter
	if c.Start == "recto" {
		b.pageBreakOdd = true
	}
	if c.Drop.SP > 0 {
		r := node.NewRule()
		r.Hide, r.Height = true, c.Drop.SP
		b.add(node.Vpack(r), 0, 0, 0)
	}
	if c.Label == "" {
		return nil
	}
	label := strings.NewReplacer("{n}", strconv.Itoa(b.chapter), "{title}", ast.PlainText(blk.Title)).Replace(c.Label)
	font, size, ink := c.LabelFont, c.LabelSize.SP, c.LabelColor
	if font == "" {
		font = b.th.Heading.Font
	}
	if size == 0 {
		size = b.th.Base.Size.SP
	}
	if ink == "" {
		ink = b.th.Heading.Color
	}
	vl, err := b.format([]any{label}, frontend.TypesettingSettings{frontend.SettingColor: string(ink)},
		font, size, size+size/4, b.width, frontend.HAlignLeft)
	if err != nil {
		return err
	}
	b.add(vl, 0, c.LabelGap.SP, 0).KeepWithNext = true
	return nil
}

// loadSymbolFont adds the built-in symbol font, as it ships, to the families.
func (b *builder) loadSymbolFont() error {
	faces, ok := fonts.Family("Noto Sans Mono")
	if !ok {
		return nil
	}
	ff := b.f.NewFontFamily(symbolFont)
	for _, face := range faces {
		weight := frontend.FontWeight400
		if face.Bold {
			weight = frontend.FontWeight700
		}
		if err := ff.AddMember(&frontend.FontSource{Name: symbolFont, Data: face.Data}, weight, frontend.FontStyleNormal); err != nil {
			return fmt.Errorf("pdf: font %s: %w", symbolFont, err)
		}
	}
	b.fam[symbolFont] = ff
	return nil
}
