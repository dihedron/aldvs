package html

import (
	"cmp"
	"errors"
	"strings"

	"github.com/dihedron/aldvs/internal/pikchr"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

func isPikchr(b *ast.BlockNode) bool {
	return pikchr.IsBlock(b.Name, b.Style, b.Attributes["language"])
}

// pikchrSVG is the inline <svg> of a diagram, read as alt, else the title,
// else "Diagram" (T-PK-05); "" when it cannot be drawn, reported.
func (d *doc) pikchrSVG(b *ast.BlockNode) string {
	svg, err := d.pikchrs.Draw(b.Lines)
	if err != nil {
		code := "pikchr.invalid"
		if e := (*pikchr.Error)(nil); errors.As(err, &e) {
			code = e.Code
		}
		d.note(render.SeverityWarning, code, b.Span, "the diagram is shown as source: %v", err)
		return ""
	}
	alt := cmp.Or(b.Attributes["alt"], ast.PlainText(b.Title), "Diagram")
	s := strings.Replace(string(svg), "<svg ", `<svg role="img" aria-label="`+esc(alt)+`" `, 1)
	if m := widthRx.FindStringSubmatch(b.Attributes["width"]); m != nil { // into Pikchr's own style: one attribute
		s = strings.Replace(s, "style='font-size:initial;'", "style='font-size:initial;width:"+m[1]+cmp.Or(m[2], "px")+";height:auto'", 1)
	}
	return s
}

// pikchrBlock writes a diagram as a figure; false when it cannot be drawn,
// and the block is then a listing.
func (d *doc) pikchrBlock(b *ast.BlockNode) bool {
	svg := d.pikchrSVG(b)
	if svg == "" {
		return false
	}
	class := classes("imageblock", "pikchr")
	if a := b.Attributes["align"]; a != "" {
		class = classes("imageblock", "pikchr", "text-"+a)
	}
	d.open(b, class)
	d.w(`<div class="content">` + "\n" + svg + "\n</div>\n")
	d.figureTitle(b.Title)
	d.w("</div>\n")
	return true
}

// pikchrDrawable says a diagram is drawn, so that it is numbered as a
// figure; the drawing is cached, and reported when the block is written.
func (d *doc) pikchrDrawable(b *ast.BlockNode) bool {
	_, err := d.pikchrs.Draw(b.Lines)
	return err == nil
}
