package pdf

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// watermark makes the word of pdf.watermark, drawn behind the text of every
// page but the pages that have no head or foot (covers). It is an SVG as large
// as the page: the text turned about the centre, in a pale ink. Nil when the
// theme has no watermark.
func (b *builder) watermark() func(pw, ph bag.ScaledPoint) *node.VList {
	w := b.th.Watermark
	if w.Text == "" {
		return nil
	}
	size, angle, opacity := w.Size.SP, w.Angle, w.Opacity
	if size == 0 {
		size = bag.MustSP("180pt")
	}
	if angle == 0 {
		angle = 55
	}
	if opacity <= 0 || opacity > 1 {
		opacity = 0.12
	}
	colour := string(w.Color)
	if colour == "" {
		colour = string(b.th.Heading.Color)
	}
	fontKey := w.Font
	if fontKey == "" {
		fontKey = b.th.Heading.Font
	}
	if b.fam[fontKey] == nil {
		fontKey = b.th.Base.Font
	}
	capEm := b.capHeight(fontKey)
	paint := fmt.Sprintf(`fill="%s" fill-opacity="%.3f"`, colour, opacity)
	if w.Outline.SP > 0 { // only the outline of the letters
		paint = fmt.Sprintf(`fill="none" stroke="%s" stroke-opacity="%.3f" stroke-width="%.2f"`, colour, opacity, w.Outline.SP.ToPT())
	}
	var esc bytes.Buffer
	if err := xml.EscapeText(&esc, []byte(w.Text)); err != nil {
		return nil
	}
	pt := func(v bag.ScaledPoint) float64 { return float64(v) / float64(bag.MustSP("1pt")) }
	return b.onEachPage(func(pw, ph bag.ScaledPoint) *picture {
		cx, cy := pt(pw)/2, pt(ph)/2
		// the origin goes to the middle of the page, then the text is turned about it
		// and set with its middle on the origin and its capitals centred on the line
		svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.2f %.2f" width="%.2fpt" height="%.2fpt">`+
			`<text x="0" y="%.2f" font-family="%s" font-size="%.2f" %s text-anchor="middle" transform="translate(%.2f %.2f) rotate(%.2f)">%s</text></svg>`,
			pt(pw), pt(ph), pt(pw), pt(ph), capEm*pt(size)/2, fontKey, pt(size), paint, cx, cy, -angle, esc.String())
		defer func(h bag.ScaledPoint) { b.areaH = h }(b.areaH)
		b.areaH = ph // picture keeps a drawing inside the text area, and this one is as large as the page
		pic, err := b.picture("watermark.svg", []byte(svg), nil, pw)
		if err != nil {
			b.report(render.SeverityWarning, "pdf.watermark", ast.Span{}, "the watermark is left out: %v", err)
			return nil
		}
		return pic
	})
}

// onEachPage gives the picture that draw makes for a page size again on every
// page of that size: draw runs once per size, and an SVG is a form the file
// holds once. A nil picture is left out.
func (b *builder) onEachPage(draw func(pw, ph bag.ScaledPoint) *picture) func(pw, ph bag.ScaledPoint) *node.VList {
	made := map[[2]bag.ScaledPoint]func() node.Node{}
	return func(pw, ph bag.ScaledPoint) *node.VList {
		again, ok := made[[2]bag.ScaledPoint{pw, ph}]
		if !ok {
			if pic := draw(pw, ph); pic != nil {
				if r, isRule := pic.node.(*node.Rule); isRule {
					form := b.f.Doc.SVGForm(r)
					again = func() node.Node { return form() }
				} else {
					again = pic.node.Copy
				}
			}
			made[[2]bag.ScaledPoint{pw, ph}] = again
		}
		if again == nil {
			return nil
		}
		return node.Vpack(node.Hpack(again()))
	}
}

// background makes the picture of :background-image: (or :page-background-image:) for a page, scaled
// to the width of the page, or to its height if it is taller. Nil when the
// attribute is not set.
func (b *builder) background() func(pw, ph bag.ScaledPoint) *node.VList {
	target := coverTarget(b.attrs["background-image"])
	if target == "" { // the name Asciidoctor PDF gives it
		target = coverTarget(b.attrs["page-background-image"])
	}
	if target == "" {
		return nil
	}
	pt := func(w bag.ScaledPoint) map[string]string {
		return map[string]string{"width": strconv.FormatFloat(float64(w)/float64(bag.MustSP("1pt")), 'f', 3, 64) + "pt"}
	}
	return b.onEachPage(func(pw, ph bag.ScaledPoint) *picture {
		defer func(h bag.ScaledPoint) { b.areaH = h }(b.areaH)
		b.areaH = ph // loadImage keeps a picture inside the text area; a background is not held to it
		pic, err := b.loadImage(target, pt(pw), pw)
		if err == nil && pic.h > ph {
			pic, err = b.loadImage(target, pt(pw*ph/pic.h), pw)
		}
		if err != nil {
			b.report(render.SeverityWarning, "pdf.image", ast.Span{}, "the background image %q is left out: %v", target, err)
			return nil
		}
		return pic
	})
}

// underlay is what goes behind the text of each page: the background picture
// and the watermark of the theme, on every page but those with no head or
// foot (covers). Nil when there is neither.
func (b *builder) underlay(ps []flow.Placement) func(int, bag.ScaledPoint, bag.ScaledPoint) []*node.VList {
	makers := []func(pw, ph bag.ScaledPoint) *node.VList{}
	for _, m := range []func(pw, ph bag.ScaledPoint) *node.VList{b.background(), b.watermark()} {
		if m != nil {
			makers = append(makers, m)
		}
	}
	if len(makers) == 0 {
		return nil
	}
	bare := map[int]bool{}
	for _, p := range ps {
		if tag, ok := p.Tag.(blockTag); ok && tag.bare {
			bare[p.Page] = true
		}
	}
	return func(page int, pw, ph bag.ScaledPoint) []*node.VList {
		if bare[page] {
			return nil
		}
		var out []*node.VList
		for _, m := range makers {
			if vl := m(pw, ph); vl != nil {
				out = append(out, vl)
			}
		}
		return out
	}
}

// capHeight is the height of a capital letter of a theme font in em: from the
// font itself, 0.7 when it does not say.
func (b *builder) capHeight(key string) float64 {
	if f, err := ot.ParseFont(b.fontData[key], 0); err == nil {
		if face, err := ot.NewFace(f); err == nil && face.Upem() > 0 && face.CapHeight() > 0 {
			return float64(face.CapHeight()) / float64(face.Upem())
		}
	}
	return capHeight
}
