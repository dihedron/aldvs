package pdf

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// termKey names an index entry by its path of terms.
func termKey(path []string) string { return strings.Join(path, "\x1f") }

// maxIndexTerms bounds the entries of the index (rule P-10).
const maxIndexTerms = 20_000

// collectTerms finds every index term of the tree: the entries of the index.
func collectTerms(bs ast.Blocks) map[string][]string {
	m := map[string][]string{}
	var inl func(in ast.Inlines)
	var blks func(bs ast.Blocks)
	inl = func(in ast.Inlines) {
		for _, n := range in {
			switch n := n.(type) {
			case *ast.IndexTerm:
				if len(m) < maxIndexTerms && len(n.Terms) > 0 {
					m[termKey(n.Terms)] = n.Terms
				}
			case *ast.Strong:
				inl(n.Content)
			case *ast.Emphasis:
				inl(n.Content)
			case *ast.Monospace:
				inl(n.Content)
			case *ast.Mark:
				inl(n.Content)
			case *ast.Superscript:
				inl(n.Content)
			case *ast.Subscript:
				inl(n.Content)
			case *ast.Link:
				inl(n.Content)
			case *ast.Xref:
				inl(n.Content)
			case *ast.Footnote:
				inl(n.Content)
			}
		}
	}
	blks = func(bs ast.Blocks) {
		for _, blk := range bs {
			switch blk := blk.(type) {
			case *ast.Section:
				inl(blk.Title)
				blks(blk.Blocks)
			case *ast.Paragraph:
				inl(blk.Content)
			case *ast.BlockNode:
				blks(blk.Blocks)
			case *ast.List:
				for _, it := range blk.Items {
					for _, t := range it.Terms {
						inl(t)
					}
					blks(it.Blocks)
				}
			case *ast.Table:
				for _, rows := range [][]*ast.Row{blk.Header, blk.Body, blk.Footer} {
					for _, r := range rows {
						for _, c := range r.Cells {
							blks(c.Blocks)
						}
					}
				}
			}
		}
	}
	blks(bs)
	return m
}

// hasIndexSection says whether the document has a section for the index, or
// the macro index::[] that stands for its entries.
func hasIndexSection(bs ast.Blocks) bool {
	for _, blk := range bs {
		switch blk := blk.(type) {
		case *ast.Section:
			if blk.Style == "index" || hasIndexSection(blk.Blocks) {
				return true
			}
		case *ast.BlockNode:
			if hasIndexSection(blk.Blocks) {
				return true
			}
		case *ast.Macro:
			if blk.Name == "index" {
				return true
			}
		}
	}
	return false
}

// indexEntries sets the index: the terms in order, a heading for each
// initial, the pages of each term after it, and the lower terms indented.
func (b *builder) indexEntries(heading *flow.Block) error {
	paths := make([][]string, 0, len(b.terms)*2)
	have := map[string]bool{}
	for _, p := range b.terms { // a lower term needs its upper terms, with or without pages
		for i := 1; i <= len(p); i++ {
			if k := termKey(p[:i]); !have[k] {
				have[k] = true
				paths = append(paths, p[:i])
			}
		}
	}
	slices.SortFunc(paths, func(x, y []string) int {
		for i := 0; i < min(len(x), len(y)); i++ {
			if c := strings.Compare(strings.ToLower(x[i]), strings.ToLower(y[i])); c != 0 {
				return c
			}
			if c := strings.Compare(x[i], y[i]); c != 0 {
				return c
			}
		}
		return len(x) - len(y)
	})
	th := b.th
	letter := ""
	// in columns, the entries are made for a column and put on pages below
	cols, colW := th.Index.Columns, b.width
	if cols > 1 {
		if (b.width-th.Index.ColumnGap.SP*bag.ScaledPoint(cols-1))/bag.ScaledPoint(cols) < bag.MustSP("30mm") {
			b.report(render.SeverityWarning, "pdf.index", ast.Span{}, "the index is set in one column: %d columns would each be less than 30mm wide", cols)
			cols = 1
		}
	}
	if cols > 1 {
		colW = (b.width - th.Index.ColumnGap.SP*bag.ScaledPoint(cols-1)) / bag.ScaledPoint(cols)
	}
	var items []flow.Block
	put := func(vl *node.VList, before, after, indent bag.ScaledPoint, keep bool) {
		if cols <= 1 {
			b.add(vl, before, after, indent).KeepWithNext = keep
			return
		}
		vl.ShiftX = indent
		if b.rtl { // the entry keeps its distance from the right edge of the column
			vl.ShiftX = colW - indent - vl.Width
		}
		items = append(items, flow.Block{Content: vl, SpaceBefore: before, SpaceAfter: after, KeepWithNext: keep})
	}
	defer func() {
		if cols > 1 {
			b.indexColumns(heading, items, colW)
		}
	}()
	for _, p := range paths {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		if len(p) == 1 {
			if l := initial(p[0]); l != letter {
				letter = l
				vl, err := b.format([]any{l}, frontend.TypesettingSettings{
					frontend.SettingFontWeight: frontend.FontWeight700, frontend.SettingColor: string(th.Heading.Color),
				}, th.Heading.Font, th.Base.Size.SP*12/10, th.Base.Leading.SP, colW, frontend.HAlignLeft)
				if err != nil {
					return err
				}
				put(vl, th.Base.SpaceAfter.SP, th.List.Space.SP, 0, true)
			}
		}
		line := p[len(p)-1]
		if pages := b.pages.terms[termKey(p)]; len(pages) > 0 {
			strs := make([]string, len(pages))
			for i, n := range pages {
				strs[i] = strconv.Itoa(n)
			}
			line += ", " + strings.Join(strs, ", ")
		}
		vl, err := b.format([]any{line}, frontend.TypesettingSettings{frontend.SettingColor: string(th.Base.Color)},
			th.Base.Font, th.Base.Size.SP, th.Base.Leading.SP, colW-b.indent(len(p)-1), frontend.HAlignLeft)
		if err != nil {
			return err
		}
		put(vl, 0, 0, b.indent(len(p)-1), false)
	}
	return nil
}

// initial is the capital letter an entry is filed under, "#" for a term that
// does not begin with a letter.
func initial(term string) string {
	if r, _ := utf8.DecodeRuneInString(term); unicode.IsLetter(r) {
		return string(unicode.ToUpper(r))
	}
	return "#"
}
