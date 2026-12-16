package pdf

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/node"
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

// coverFit reads fit=contain (the default: all of the picture, with bars when
// its shape is not the page's) or fit=cover (the page is filled and what
// overflows is cut) from the attribute value, image:a.jpg[fit=cover].
func coverFit(v, def string) string {
	if def == "" {
		def = "contain"
	}
	i := strings.IndexByte(v, '[')
	if i < 0 {
		return def
	}
	for _, item := range strings.Split(strings.TrimSuffix(strings.TrimSpace(v[i+1:]), "]"), ",") {
		if k, val, ok := strings.Cut(item, "="); ok && strings.EqualFold(strings.TrimSpace(k), "fit") {
			return strings.ToLower(strings.Trim(strings.TrimSpace(val), `"`))
		}
	}
	return def
}

// fill makes a bitmap cover the page: it is scaled until both sides reach the
// edges, and the part that overflows, equal on both sides, is clipped off. It
// returns false for a drawing, which is left as it is.
func (b *builder) fill(pic *picture) bool {
	img, ok := pic.node.(*node.Image)
	if !ok || img.ImageFile == nil || img.ImageFile.W <= 0 || img.ImageFile.H <= 0 {
		return false
	}
	natW, natH := float64(img.ImageFile.W), float64(img.ImageFile.H)
	cropW, cropH := natW, natH
	if natW*float64(b.pageH) > natH*float64(b.pageW) { // wider than the page: cut the sides
		cropW = natH * float64(b.pageW) / float64(b.pageH)
	} else { // taller: cut top and bottom
		cropH = natW * float64(b.pageH) / float64(b.pageW)
	}
	img.Crop = &node.ImageCrop{X: (natW - cropW) / 2, Y: (natH - cropH) / 2, Width: cropW, Height: cropH}
	img.Width, img.Height, img.Depth = b.pageW, b.pageH, 0
	pic.w, pic.h = b.pageW, b.pageH
	return true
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
	fit := coverFit(b.attrs[name], b.th.Page.CoverFit)
	if fit != "contain" && fit != "cover" {
		b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the %s has fit=%q, which is not known: use contain or cover; contain is used", name, fit)
		fit = "contain"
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
	if fit == "cover" {
		if !b.fill(pic) {
			b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the %s %q is a drawing: fit=cover crops bitmaps only, and it is set to fit the page", name, target)
		}
	}
	line := node.Hpack(pic.node)
	if gap := b.pageW - pic.w; gap > 0 { // narrower than the page: centred, bars on both sides
		g := fixedGlue(gap / 2)
		line = node.Hpack(node.InsertAfter(g, g, pic.node))
	}
	vl := node.Vpack(line)
	bl := b.add(vl, 0, 0, 0)
	bl.KeepTogether, bl.Bleed, bl.Bare, bl.Tag = true, true, true, blockTag{bare: true}
	b.retag(vl, "Figure", alt)
	b.pageBreak = true // what follows begins a page
	return nil
}
