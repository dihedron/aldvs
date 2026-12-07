package pdf

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/svgreader"
	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// maxImageBytes is the largest image file read (rule P-10).
const maxImageBytes = 64 << 20

// picture is an image ready to set: its node and its size.
type picture struct {
	node node.Node
	w, h bag.ScaledPoint
}

// maxSVGBytes is the largest SVG read (rule P-10); svgreader bounds the rest.
const maxSVGBytes = 8 << 20

// loadImage reads an image through the host and returns it scaled to the
// width and height the attributes ask for and never wider than max or taller
// than the text area. PNG and JPEG are bitmaps; an SVG is drawn as vectors.
func (b *builder) loadImage(target string, attrs map[string]string, max bag.ScaledPoint) (*picture, error) {
	ref := target
	if dir := b.attrs["imagesdir"]; dir != "" && !strings.Contains(target, "://") && !path.IsAbs(target) {
		ref = path.Join(dir, target)
	}
	rc, err := b.host.Asset(b.ctx, ref)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, fmt.Errorf("the file is larger than %d MiB", maxImageBytes>>20)
	}
	return b.picture(ref, data, attrs, max)
}

// picture makes the drawing or bitmap of a file's content, ref being its
// name, scaled like loadImage does.
func (b *builder) picture(ref string, data []byte, attrs map[string]string, max bag.ScaledPoint) (*picture, error) {
	var err error
	var svg *svgreader.Document
	var img *node.Image
	var w, h bag.ScaledPoint
	if isSVG(ref, data) {
		if len(data) > maxSVGBytes {
			return nil, fmt.Errorf("the SVG is larger than %d MiB", maxSVGBytes>>20)
		}
		if svg, err = svgreader.Parse(bytes.NewReader(data)); err != nil {
			return nil, err
		}
		w, h = bag.ScaledPointFromFloat(svg.Width), bag.ScaledPointFromFloat(svg.Height)
	} else {
		// the same file is embedded once, however many times it is shown
		sum := sha256.Sum256(data)
		file, ok := b.files[sum]
		if !ok {
			var err error
			if file, err = b.f.Doc.LoadImageFromReader(bytes.NewReader(data), "", 1); err != nil {
				return nil, err
			}
			b.files[sum] = file
		}
		if img = b.f.Doc.CreateImageNodeFromImagefile(file, 1, ""); img != nil {
			w, h = img.Width, img.Height
		}
	}
	if w <= 0 || h <= 0 {
		return nil, errors.New("the image has no size")
	}
	ratio := float64(h) / float64(w)
	if aw, ok := b.dimension(attrs["width"], b.width); ok {
		w, h = aw, bag.ScaledPoint(float64(aw)*ratio)
		if ah, ok := b.dimension(attrs["height"], b.areaH); ok {
			h = ah
		}
	} else if ah, ok := b.dimension(attrs["height"], b.areaH); ok {
		w, h = bag.ScaledPoint(float64(ah)/ratio), ah
	}
	if w > max {
		w, h = max, bag.ScaledPoint(float64(max)*ratio)
	}
	if h > b.areaH {
		w, h = bag.ScaledPoint(float64(b.areaH)/ratio), b.areaH
	}
	if svg != nil {
		tr := frontend.NewSVGTextRenderer(b.f)
		tr.DefaultFamily = b.fam["sans"]
		tr.FamilyAliases = map[string]string{"sans-serif": "sans", "serif": "serif", "monospace": "mono"}
		rule := b.f.Doc.CreateSVGNodeFromDocument(svg, w, h, tr)
		if rule == nil {
			return nil, errors.New("the SVG cannot be drawn")
		}
		// the drawing hangs from the rule's origin: put the origin at the
		// top of the box, so that the box holds it
		rule.Height, rule.Depth = 0, h
		return &picture{rule, w, h}, nil
	}
	img.Width, img.Height = w, h
	return &picture{img, w, h}, nil
}

// isSVG says whether a file is an SVG by its name or its start.
func isSVG(ref string, data []byte) bool {
	if strings.HasSuffix(strings.ToLower(ref), ".svg") {
		return true
	}
	head := data[:min(len(data), 512)]
	return bytes.Contains(head, []byte("<svg"))
}

// dimension reads a width or height: a number of pixels (a pixel is 0.75pt),
// a number of points with "pt", or a percentage of whole.
func (b *builder) dimension(s string, whole bag.ScaledPoint) (bag.ScaledPoint, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	scale := 0.75 * float64(bag.MustSP("1pt"))
	switch {
	case strings.HasSuffix(s, "%"):
		s, scale = strings.TrimSuffix(s, "%"), float64(whole)/100
	case strings.HasSuffix(s, "pt"):
		s, scale = strings.TrimSuffix(s, "pt"), float64(bag.MustSP("1pt"))
	case strings.HasSuffix(s, "px"):
		s = strings.TrimSuffix(s, "px")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || v > 1e6 {
		return 0, false
	}
	return bag.ScaledPoint(v * scale), true
}

// imageBlock sets a block image centred, with its caption below it.
func (b *builder) imageBlock(m *ast.Macro, depth int) error {
	avail := b.width - b.indent(depth)
	pic, err := b.loadImage(m.Target, m.Attributes, avail)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.image", m.Span, "the image %q is left out: %v", m.Target, err)
		alt := m.Attributes["alt"]
		if alt == "" {
			alt = m.Target
		}
		return b.paragraph(ast.Inlines{&ast.Text{Value: "[" + alt + "]"}}, depth)
	}
	alt := m.Attributes["alt"]
	if alt == "" {
		alt = m.Target
	}
	return b.figure(pic, alt, m.Title, depth)
}

// figure sets a picture centred, with its caption below it, tagged as a
// figure with the alternative text alt.
func (b *builder) figure(pic *picture, alt string, title ast.Inlines, depth int) error {
	avail := b.width - b.indent(depth)
	vl := node.Vpack(node.Hpack(pic.node))
	hasCaption := len(title) > 0
	after := b.th.Base.SpaceAfter.SP
	if hasCaption {
		after = b.th.Caption.Gap.SP
	}
	b.takeID() // a destination on the figure comes with its caption
	bl := b.add(vl, 0, after, b.indent(depth)+(avail-pic.w)/2)
	bl.KeepTogether = true
	b.retag(vl, "Figure", alt)
	bl.KeepWithNext = hasCaption
	if hasCaption {
		b.figures++
		label := ast.Inlines{&ast.Text{Value: "Figure " + strconv.Itoa(b.figures) + ". "}}
		return b.caption(append(label, title...), depth, false)
	}
	return nil
}

// caption sets the title of a figure, centred and small.
func (b *builder) caption(in ast.Inlines, depth int, above bool) error {
	c := b.th.Caption
	vl, err := b.format(b.inlines(in), frontend.TypesettingSettings{
		frontend.SettingStyle: frontend.FontStyleItalic, frontend.SettingColor: string(c.Color),
	}, b.th.Base.Font, c.Size.SP, c.Leading.SP, b.width-b.indent(depth), frontend.HAlignCenter)
	if err != nil {
		return err
	}
	if above { // the title of a table stays with it
		b.add(vl, 0, c.Gap.SP, b.indent(depth)).KeepWithNext = true
		return nil
	}
	b.add(vl, 0, b.th.Base.SpaceAfter.SP, b.indent(depth))
	return nil
}
