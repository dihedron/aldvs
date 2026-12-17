package pdf

import (
	"errors"

	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
)

// drawCode draws a QR code or barcode, reporting the attributes it ignored
// and why it cannot be drawn.
func (b *builder) drawCode(name, data string, attrs map[string]string, sp ast.Span) ([]byte, error) {
	if b.codes == nil {
		b.codes = &barcode.Cache{}
	}
	svg, warns, err := b.codes.Draw(name, data, attrs)
	for _, w := range warns {
		b.report(render.SeverityWarning, w.Code, sp, "%s", w.Message)
	}
	if err != nil {
		code := "barcode.invalid"
		if e := (*barcode.Error)(nil); errors.As(err, &e) {
			code = e.Code
		}
		b.report(render.SeverityWarning, code, sp, "the %s is shown as text: %v", name, err)
	}
	return svg, err
}

// codePicture is the picture of a code: width scales it; its height
// attribute is the height of the bars, not of the picture.
func (b *builder) codePicture(name, data string, attrs map[string]string, sp ast.Span, max bag.ScaledPoint) (*picture, error) {
	svg, err := b.drawCode(name, data, attrs, sp)
	if err != nil {
		return nil, err
	}
	pic, err := b.picture("code.svg", svg, map[string]string{"width": attrs["width"]}, max)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.barcode", sp, "the %s is shown as text: %v", name, err)
	}
	return pic, err
}

// codeBlock draws a [qrcode] or [barcode] block as a figure; one that
// cannot be drawn shows its data as a listing.
func (b *builder) codeBlock(blk *ast.BlockNode, depth int) error {
	pic, err := b.codePicture(blk.Style, blk.Lines, blk.Attributes, blk.Span, b.width-b.indent(depth))
	if err != nil {
		return b.code(blk.Lines, "", blk.Span, depth)
	}
	align := blk.Attributes["align"]
	if align != "left" && align != "center" && align != "right" {
		align = b.th.Image.Align
	}
	return b.figureAligned(pic, codeAlt(blk.Attributes, blk.Lines), blk.Title, depth, align)
}

// codeAlt is the text of a code for a reader that cannot see it: alt, or
// the data (T-BC-04).
func codeAlt(attrs map[string]string, data string) string {
	if alt := attrs["alt"]; alt != "" {
		return alt
	}
	return data
}
