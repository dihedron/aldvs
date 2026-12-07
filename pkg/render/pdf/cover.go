package pdf

import (
	"strconv"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/typeset/bag"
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
// the page lets it be, to its edges, without running head or foot; the next
// block starts a new page; the caller sets pageBreak first for a cover that is
// not the first page. A missing image is reported and left out.
func (b *builder) cover(name, alt string) error {
	target := coverTarget(b.attrs[name])
	if target == "" {
		return nil
	}
	pt := func(w bag.ScaledPoint) map[string]string {
		return map[string]string{"width": strconv.FormatFloat(float64(w)/float64(bag.MustSP("1pt")), 'f', 3, 64) + "pt"}
	}
	defer func(h bag.ScaledPoint) { b.areaH = h }(b.areaH)
	b.areaH = b.pageH // loadImage keeps a picture inside the text area; a cover is not held to it
	pic, err := b.loadImage(target, pt(b.pageW), b.pageW)
	if err == nil && pic.h > b.pageH { // taller than the page: fit the height
		pic, err = b.loadImage(target, pt(b.pageW*b.pageH/pic.h), b.pageW)
	}
	if err != nil {
		b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the %s %q is left out: %v", name, target, err)
		return nil
	}
	vl := node.Vpack(node.Hpack(pic.node))
	bl := b.add(vl, 0, 0, 0)
	bl.KeepTogether, bl.Bleed, bl.Tag = true, true, blockTag{bare: true}
	b.retag(vl, "Figure", alt)
	b.pageBreak = true // what follows begins a page
	return nil
}
