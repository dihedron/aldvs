package docx

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/dihedron/aldvs/internal/pikchr"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

func isPikchr(b *ast.BlockNode) bool {
	return pikchr.IsBlock(b.Name, b.Style, b.Attributes["language"])
}

// pikchrMedium draws a diagram into the package: its SVG and the bitmap that
// stands in for it, without the text. nil when it cannot be drawn, reported.
func (d *doc) pikchrMedium(b *ast.BlockNode) *medium {
	svg, err := d.pikchrs.Draw(b.Lines)
	if err != nil {
		code := "pikchr.invalid"
		if e := (*pikchr.Error)(nil); errors.As(err, &e) {
			code = e.Code
		}
		d.note(render.SeverityWarning, code, b.Span, "the diagram is shown as source: %v", err)
		return nil
	}
	sum := sha256.Sum256(svg)
	ref := "pikchr:" + hex.EncodeToString(sum[:])
	if m, ok := d.media[ref]; ok {
		return m
	}
	m, err := d.add(ref, svg)
	if err != nil {
		d.note(render.SeverityWarning, "docx.pikchr", b.Span, "the diagram is shown as source: %v", err)
		return nil
	}
	return m
}

// pikchrBlock writes a diagram as a figure; false when it cannot be drawn,
// and the block is then a listing.
func (d *doc) pikchrBlock(b *ast.BlockNode) bool {
	m := d.pikchrMedium(b)
	if m == nil {
		return false
	}
	alt := cmp.Or(b.Attributes["alt"], ast.PlainText(b.Title), "Diagram") // T-PK-05
	r, _ := d.drawing(m, alt, map[string]string{"width": b.Attributes["width"]})
	d.para(pOpts{jc: d.pictureAlign(b.Attributes["align"]), keepNext: len(b.Title) > 0}, r)
	if len(b.Title) > 0 {
		d.captionPara("caption.figure", "Figure", &d.fig, b.Title, "Caption", "center", false)
	}
	return true
}

// pikchrDrawable says a diagram is drawn, so that it is numbered as a figure.
func (d *doc) pikchrDrawable(b *ast.BlockNode) bool {
	_, err := d.pikchrs.Draw(b.Lines)
	return err == nil
}
