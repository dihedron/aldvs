package pdf

import (
	"fmt"

	mermaid "github.com/f1sherb0y/mermaid-go"
	_ "github.com/f1sherb0y/mermaid-go/diagrams" // registers the diagram types
	"github.com/f1sherb0y/mermaid-go/text"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

// maxMermaidBytes is the longest diagram source drawn, and maxMermaidDiagrams
// caps the number of diagrams rendered per document.
const (
	maxMermaidBytes    = 64 << 10
	maxMermaidDiagrams = 64
)

// isMermaid says a listing is a Mermaid diagram: the block style mermaid
// ([mermaid]) or the source language mermaid ([source,mermaid]).
func isMermaid(blk *ast.BlockNode) bool {
	return blk.Name == "listing" && (blk.Style == "mermaid" || blk.Attributes["language"] == "mermaid")
}

// mermaidFonts are the fonts that measure the text of a diagram: Noto Sans
// answers to the names the Mermaid themes use.
func mermaidFonts() (*text.Fonts, error) {
	faces, ok := fonts.Family("Noto Sans")
	if !ok {
		return nil, fmt.Errorf("no font family Noto Sans")
	}
	fs := text.NewFonts()
	for _, name := range []string{"trebuchet ms", "verdana", "arial", "sans-serif"} {
		for _, f := range faces {
			if err := fs.Add(name, f.Data); err != nil {
				return nil, err
			}
		}
	}
	return fs, nil
}

func renderMermaidSafe(src string, fs *text.Fonts) (svg string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("mermaid renderer panicked: %v", r)
		}
	}()
	s, err := mermaid.Render(src, mermaid.Options{Fonts: fs})
	if err != nil {
		return "", err
	}
	return s.SVG(), nil
}

// mermaid draws a diagram as vectors, centred, with its title as a caption.
// A diagram that cannot be drawn is reported, and its source is shown.
func (b *builder) mermaid(blk *ast.BlockNode, depth int) error {
	fail := func(err error) error {
		b.report(render.SeverityWarning, "pdf.mermaid", blk.Span, "the diagram is shown as source: %v", err)
		return b.code(blk.Lines, "", blk.Span, depth)
	}
	if len(blk.Lines) > maxMermaidBytes { // too long to draw, and to show
		b.report(render.SeverityWarning, "pdf.mermaid", blk.Span, "the diagram is left out: the source is longer than %d KiB", maxMermaidBytes>>10)
		return b.paragraph(ast.Inlines{&ast.Text{Value: "[diagram]"}}, depth)
	}
	if b.mermaidCount >= maxMermaidDiagrams {
		return fail(fmt.Errorf("too many mermaid diagrams (limit %d)", maxMermaidDiagrams))
	}
	b.mermaidCount++
	if b.mermaidFnts == nil {
		fs, err := mermaidFonts()
		if err != nil {
			return fail(err)
		}
		b.mermaidFnts = fs
	}
	svg, err := renderMermaidSafe(blk.Lines, b.mermaidFnts)
	if err != nil {
		return fail(err)
	}
	pic, err := b.picture("diagram.svg", []byte(svg), blk.Attributes, b.width-b.indent(depth))
	if err != nil {
		return fail(err)
	}
	return b.figure(pic, "Diagram", blk.Title, depth)
}
