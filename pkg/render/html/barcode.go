package html

import (
	"errors"
	"regexp"
	"strings"

	"github.com/dihedron/aldvs/internal/barcode"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// widthRx is a width a code takes into its style: a number and a unit,
// nothing that could end the declaration.
var widthRx = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(px|%|mm|cm|in|pt|em|rem)?$`)

// codeSVG draws a QR code or barcode as an inline <svg> a screen reader
// reads as alt, or the data (T-BC-04); "" when it cannot be drawn.
func (d *doc) codeSVG(name, data string, attrs map[string]string, sp ast.Span) string {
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
		return ""
	}
	alt := firstOf(attrs["alt"], data)
	extra := ` role="img" aria-label="` + esc(alt) + `"`
	if m := widthRx.FindStringSubmatch(attrs["width"]); m != nil { // the width scales the whole code
		extra += ` style="width:` + m[1] + firstOf(m[2], "px") + `;height:auto"`
	}
	return strings.Replace(string(svg), "<svg ", "<svg"+extra+" ", 1)
}

// codeBlock writes a [qrcode] or [barcode] block as a figure; false when
// the code cannot be drawn, and the block is then a listing.
func (d *doc) codeBlock(b *ast.BlockNode) bool {
	svg := d.codeSVG(b.Style, b.Lines, b.Attributes, b.Span)
	if svg == "" {
		return false
	}
	class := classes("imageblock", "barcode")
	if a := b.Attributes["align"]; a != "" {
		class = classes("imageblock", "barcode", "text-"+a)
	}
	d.open(b, class)
	d.w(`<div class="content">` + "\n" + svg + "\n</div>\n")
	d.figureTitle(b.Title)
	d.w("</div>\n")
	return true
}

// drawable says a code block is drawn, so that it is numbered as a figure;
// the drawing is cached, and reported when the block is written.
func (d *doc) drawable(b *ast.BlockNode) bool {
	_, _, err := d.codes.Draw(b.Style, b.Lines, b.Attributes)
	return err == nil
}

// inlineCode writes an inline code, or its data when it cannot be drawn.
func (d *doc) inlineCode(n *ast.Barcode) string {
	svg := d.codeSVG(n.Name, n.Data, n.Attributes, n.Span)
	if svg == "" {
		return esc(n.Data)
	}
	return `<span class="` + esc(classes("image", "barcode", n.Attributes["role"])) + `">` + svg + "</span>"
}
