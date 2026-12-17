package pdf

import (
	"crypto/sha256"
	"fmt"

	mermaid "github.com/dihedron/aldvs/internal/mermaid"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams" // registers the diagram types
	"github.com/dihedron/aldvs/internal/mermaid/text"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

// maxMermaidBytes is the longest diagram source drawn, and maxMermaidDiagrams
// caps the different diagrams drawn in a document (DEP-08).
const (
	maxMermaidBytes    = 64 << 10
	maxMermaidDiagrams = 64
)

type mermaidEntry struct {
	svg []byte
	err error
}

type mermaidCache struct {
	fonts    *text.Fonts
	fontsErr error
	loaded   bool
	svgs     map[[32]byte]mermaidEntry
}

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
	// HTML labels' <code> (eventmodeling's data) asks for monospace.
	mono, ok := fonts.Family("Noto Sans Mono")
	if !ok {
		return nil, fmt.Errorf("no font family Noto Sans Mono")
	}
	for _, f := range mono {
		if err := fs.Add("monospace", f.Data); err != nil {
			return nil, err
		}
	}
	return fs, nil
}

// mermaidRenderSafe runs mermaid.Render with panic recovery so a crash inside
// the diagram engine falls back to showing source instead of aborting the PDF.
func mermaidRenderSafe(src string, fs *text.Fonts) (svg []byte, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("mermaid panicked: %v", p)
		}
	}()
	s, err := mermaid.Render(src, mermaid.Options{Fonts: fs})
	if err != nil {
		return nil, err
	}
	return []byte(s.SVG()), nil
}

func (b *builder) renderMermaidCached(src string) ([]byte, error) {
	if b.mcache == nil {
		b.mcache = &mermaidCache{svgs: map[[32]byte]mermaidEntry{}}
	}
	sum := sha256.Sum256([]byte(src))
	if ent, ok := b.mcache.svgs[sum]; ok {
		return ent.svg, ent.err
	}
	// the cache outlives the passes, so it counts each diagram once
	if len(b.mcache.svgs) >= maxMermaidDiagrams {
		return nil, fmt.Errorf("too many diagrams (limit %d)", maxMermaidDiagrams)
	}
	if !b.mcache.loaded {
		b.mcache.fonts, b.mcache.fontsErr = mermaidFonts()
		b.mcache.loaded = true
	}
	if b.mcache.fontsErr != nil {
		ent := mermaidEntry{err: b.mcache.fontsErr}
		b.mcache.svgs[sum] = ent
		return nil, ent.err
	}
	svg, err := mermaidRenderSafe(src, b.mcache.fonts)
	b.mcache.svgs[sum] = mermaidEntry{svg: svg, err: err}
	return svg, err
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
	svg, err := b.renderMermaidCached(blk.Lines)
	if err != nil {
		return fail(err)
	}
	pic, err := b.picture("diagram.svg", svg, blk.Attributes, b.width-b.indent(depth))
	if err != nil {
		return fail(err)
	}
	return b.figure(pic, "Diagram", blk.Title, depth)
}
