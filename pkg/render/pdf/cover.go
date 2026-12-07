package pdf

import (
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// coverTarget is the image file a cover attribute names: front-cover-image
// and back-cover-image take a path or, as in Asciidoctor PDF, a macro
// image:path[].
func coverTarget(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(strings.TrimPrefix(v, "image:"), ":")
	if i := strings.IndexByte(v, '['); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// cover sets the image of the attribute name on a page of its own, as large as
// the text area lets it be and centred, without running head or foot; the
// next block starts a new page; the caller sets pageBreak first for a cover
// that is not the first page. A missing image is reported and left out.
func (b *builder) cover(name, alt string) error {
	target := coverTarget(b.attrs[name])
	if target == "" {
		return nil
	}
	pic, err := b.loadImage(target, map[string]string{"width": "100%"}, b.width)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the %s %q is left out: %v", name, target, err)
		return nil
	}
	bare := blockTag{bare: true}
	if above := (b.areaH - pic.h) / 2; above > 0 { // the room above: the builder drops space at the top of a page
		r := node.NewRule()
		r.Hide, r.Height, r.Width = true, above, 1
		bl := b.add(node.Vpack(r), 0, 0, 0)
		bl.KeepTogether, bl.KeepWithNext, bl.Tag = true, true, bare
	}
	vl := node.Vpack(node.Hpack(pic.node))
	bl := b.add(vl, 0, 0, (b.width-pic.w)/2)
	bl.KeepTogether, bl.Tag = true, bare
	b.retag(vl, "Figure", alt)
	b.pageBreak = true // what follows begins a page
	return nil
}
