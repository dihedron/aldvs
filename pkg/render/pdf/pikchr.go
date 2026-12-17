package pdf

import (
	"cmp"
	"errors"

	"github.com/dihedron/aldvs/internal/pikchr"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
)

// isPikchr says a block is a Pikchr diagram.
func isPikchr(blk *ast.BlockNode) bool {
	return pikchr.IsBlock(blk.Name, blk.Style, blk.Attributes["language"])
}

// pikchrAlt is the text of a diagram for a reader that cannot see it
// (T-PK-05).
func pikchrAlt(blk *ast.BlockNode) string {
	return cmp.Or(blk.Attributes["alt"], ast.PlainText(blk.Title), "Diagram")
}

// pikchrPicture is the picture of a diagram at most max wide; nil when it
// cannot be drawn, reported.
func (b *builder) pikchrPicture(blk *ast.BlockNode, max bag.ScaledPoint) *picture {
	svg, err := b.pikchrs.Draw(blk.Lines)
	if err != nil {
		code := "pikchr.invalid"
		if e := (*pikchr.Error)(nil); errors.As(err, &e) {
			code = e.Code
		}
		b.report(render.SeverityWarning, code, blk.Span, "the diagram is shown as source: %v", err)
		return nil
	}
	pic, err := b.picture("diagram.svg", svg, map[string]string{"width": blk.Attributes["width"]}, max)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.pikchr", blk.Span, "the diagram is shown as source: %v", err)
		return nil
	}
	return pic
}

// pikchrBlock draws a diagram as a figure; one that cannot be drawn shows
// its source.
func (b *builder) pikchrBlock(blk *ast.BlockNode, depth int) error {
	pic := b.pikchrPicture(blk, b.width-b.indent(depth))
	if pic == nil {
		return b.code(blk.Lines, "", blk.Span, depth)
	}
	align := blk.Attributes["align"]
	if align != "left" && align != "center" && align != "right" {
		align = b.th.Image.Align
	}
	return b.figureAligned(pic, pikchrAlt(blk), blk.Title, depth, align)
}
