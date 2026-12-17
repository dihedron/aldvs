package docx

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// codeMedium draws a QR code or barcode into the package: its SVG and the
// bitmap that stands in for it. nil when it cannot be drawn (reported).
func (d *doc) codeMedium(name, data string, attrs map[string]string, sp ast.Span) *medium {
	svg, warns, err := d.codes.Draw(name, data, attrs)
	for _, w := range warns {
		d.note(render.SeverityWarning, w.Code, sp, "%s", w.Message)
	}
	if err != nil {
		code := "barcode.invalid"
		if e := (*barcode.Error)(nil); errors.As(err, &e) {
			code = e.Code
		}
		d.note(render.SeverityWarning, code, sp, "the %s is shown as text: %v", name, err)
		return nil
	}
	sum := sha256.Sum256(svg)
	ref := "barcode:" + hex.EncodeToString(sum[:])
	if m, ok := d.media[ref]; ok {
		return m
	}
	m, err := d.add(ref, svg)
	if err != nil {
		d.note(render.SeverityWarning, "docx.barcode", sp, "the %s is shown as text: %v", name, err)
		return nil
	}
	return m
}

// codeRun is the picture of a code: width scales it; its height attribute
// is the height of the bars, not of the picture. alt, else the data, is
// what a reader that cannot see it gets (T-BC-04).
func (d *doc) codeRun(m *medium, data string, attrs map[string]string) string {
	alt := attrs["alt"]
	if alt == "" {
		alt = data
	}
	r, _ := d.drawing(m, alt, map[string]string{"width": attrs["width"]})
	return r
}

// drawable says a code block is drawn, so that it is numbered as a figure.
func (d *doc) drawable(b *ast.BlockNode) bool {
	_, _, err := d.codes.Draw(b.Style, b.Lines, b.Attributes)
	return err == nil
}

// codeBlock writes a [qrcode] or [barcode] block as a figure; false when
// the code cannot be drawn, and the block is then a listing.
func (d *doc) codeBlock(b *ast.BlockNode) bool {
	m := d.codeMedium(b.Style, b.Lines, b.Attributes, b.Span)
	if m == nil {
		return false
	}
	d.para(pOpts{jc: d.pictureAlign(b.Attributes["align"]), keepNext: len(b.Title) > 0}, d.codeRun(m, b.Lines, b.Attributes))
	if len(b.Title) > 0 {
		d.captionPara("caption.figure", "Figure", &d.fig, b.Title, "Caption", "center", false)
	}
	return true
}

// inlineCode is an inline code, or its data when it cannot be drawn.
func (d *doc) inlineCode(n *ast.Barcode, s style) string {
	m := d.codeMedium(n.Name, n.Data, n.Attributes, n.Span)
	if m == nil {
		return d.text(n.Data, s)
	}
	return d.codeRun(m, n.Data, n.Attributes)
}
