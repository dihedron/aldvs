package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// maxImageBytes is the largest image file read (rule P-10).
const maxImageBytes = 64 << 20

// loadImage reads an image through the host and returns its node, scaled to
// the width and height the attributes ask for and never wider than max or
// taller than the text area.
func (b *builder) loadImage(target string, attrs map[string]string, max bag.ScaledPoint) (*node.Image, error) {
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
	file, err := b.f.Doc.LoadImageFromReader(bytes.NewReader(data), "", 1)
	if err != nil {
		return nil, err
	}
	img := b.f.Doc.CreateImageNodeFromImagefile(file, 1, "")
	if img == nil || img.Width <= 0 || img.Height <= 0 {
		return nil, errors.New("the image has no size")
	}
	ratio := float64(img.Height) / float64(img.Width)
	if w, ok := b.dimension(attrs["width"], b.width); ok {
		img.Width = w
		img.Height = bag.ScaledPoint(float64(w) * ratio)
		if h, ok := b.dimension(attrs["height"], b.areaH); ok {
			img.Height = h
		}
	} else if h, ok := b.dimension(attrs["height"], b.areaH); ok {
		img.Height = h
		img.Width = bag.ScaledPoint(float64(h) / ratio)
	}
	limitW, limitH := max, b.areaH
	if img.Width > limitW {
		img.Width, img.Height = limitW, bag.ScaledPoint(float64(limitW)*ratio)
	}
	if img.Height > limitH {
		img.Height, img.Width = limitH, bag.ScaledPoint(float64(limitH)/ratio)
	}
	return img, nil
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
	img, err := b.loadImage(m.Target, m.Attributes, avail)
	if err != nil {
		b.report(render.SeverityWarning, "pdf.image", m.Span, "the image %q is left out: %v", m.Target, err)
		alt := m.Attributes["alt"]
		if alt == "" {
			alt = m.Target
		}
		return b.paragraph(ast.Inlines{&ast.Text{Value: "[" + alt + "]"}}, depth)
	}
	vl := node.Vpack(node.Hpack(img))
	hasCaption := len(m.Title) > 0
	after := b.th.Base.SpaceAfter.SP
	if hasCaption {
		after = b.th.Caption.Gap.SP
	}
	b.takeID() // a destination on the figure comes with its caption
	bl := b.add(vl, 0, after, b.indent(depth)+(avail-img.Width)/2)
	bl.KeepTogether = true
	bl.KeepWithNext = hasCaption
	if hasCaption {
		b.figures++
		label := ast.Inlines{&ast.Text{Value: "Figure " + strconv.Itoa(b.figures) + ". "}}
		return b.caption(append(label, m.Title...), depth, false)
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
