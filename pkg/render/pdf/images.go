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
	"unicode"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/svgreader"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/color"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// maxImageBytes is the largest image file read (rule P-10).
const maxImageBytes = 64 << 20

// picture is an image ready to set: its node and its size.
type picture struct {
	node node.Node
	w, h bag.ScaledPoint
	// hangs: the drawing hangs below its origin (an SVG), a bitmap stands on it
	hangs bool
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

type cachedThemeImg struct {
	data  []byte
	err   error
	found bool
}

// loadThemeImage loads a picture the theme names: from images/ of the packs of
// the theme, the one that extends first, else as the document's own.
func (b *builder) loadThemeImage(target string, attrs map[string]string, max bag.ScaledPoint) (*picture, error) {
	if res := b.th.Resolved; res != nil && !strings.Contains(target, "://") && !path.IsAbs(target) {
		ent, cached := b.themeImgs[target]
		if !cached {
			for i := len(res.Chain) - 1; i >= 0; i-- {
				name := path.Join("images", target)
				if !strings.HasPrefix(name, "images/") {
					break
				}
				f, err := res.Chain[i].FS.Open(name)
				if err != nil {
					continue
				}
				data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
				_ = f.Close()
				ent.found = true
				switch {
				case err != nil:
					ent.err = fmt.Errorf("%s: %w", name, err)
				case len(data) > maxImageBytes:
					ent.err = fmt.Errorf("the file is larger than %d MiB", maxImageBytes>>20)
				default:
					ent.data = data
				}
				break
			}
			if b.themeImgs == nil {
				b.themeImgs = map[string]cachedThemeImg{}
			}
			b.themeImgs[target] = ent
		}
		if ent.found {
			if ent.err != nil {
				return nil, ent.err
			}
			return b.picture(target, ent.data, attrs, max)
		}
	}
	return b.loadImage(target, attrs, max)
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
		sum := sha256.Sum256(data)
		var ok bool
		if svg, ok = b.svgs[sum]; !ok {
			if svg, err = svgreader.Parse(bytes.NewReader(data)); err != nil {
				return nil, err
			}
			if b.svgs == nil {
				b.svgs = map[[32]byte]*svgreader.Document{}
			}
			b.svgs[sum] = svg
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
		tr.DefaultFamily = b.fam[fontSans]
		tr.FamilyAliases = map[string]string{"sans-serif": fontSans, "serif": fontSerif, "monospace": fontMono}
		rule := b.f.Doc.CreateSVGNodeFromDocument(svg, w, h, tr)
		if rule == nil {
			return nil, errors.New("the SVG cannot be drawn")
		}
		// the drawing hangs from the rule's origin: put the origin at the
		// top of the box, so that the box holds it
		rule.Height, rule.Depth = 0, h
		return &picture{rule, w, h, true}, nil
	}
	img.Width, img.Height = w, h
	return &picture{img, w, h, false}, nil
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
	// a bare number is in pixels; a unit is one of bag.SP's (pt, px, mm, cm,
	// in, pc, m, sp)
	scale := 0.75 * float64(bag.MustSP("1pt"))
	if n, ok := strings.CutSuffix(s, "%"); ok {
		s, scale = n, float64(whole)/100
	} else if i := strings.LastIndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) }) + 1; i < len(s) {
		unit, err := bag.SP("1" + s[i:])
		if err != nil {
			return 0, false
		}
		s, scale = s[:i], float64(unit)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || v > 1e6 {
		return 0, false
	}
	return bag.ScaledPoint(v * scale), true
}

// imageBlock sets a block image as the theme and its attributes say: aligned,
// with a border, and with its caption below it. With float=left or float=right
// the text that follows runs round it.
func (b *builder) imageBlock(m *ast.Macro, depth int) error {
	avail := b.width - b.indent(depth)
	pic, err := b.loadImage(m.Target, m.Attributes, bag.ScaledPoint(float64(avail)*float64(b.th.Image.Width)/100))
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
	align := m.Attributes["align"]
	if align != "left" && align != "center" && align != "right" {
		align = b.th.Image.Align
	}
	fl := m.Attributes["float"]
	if fl == "" {
		for _, r := range strings.Fields(m.Attributes["role"]) {
			if r == "left" || r == "right" {
				fl = r
			}
		}
	}
	if (fl == "left" || fl == "right") && pic.w < avail {
		b.float = &floated{pic: pic, alt: alt, title: m.Title, depth: depth, right: fl == "right", id: b.takeID()}
		return nil
	}
	return b.figureAligned(pic, alt, m.Title, depth, align)
}

// figure sets a picture where the theme says, with its caption below it.
func (b *builder) figure(pic *picture, alt string, title ast.Inlines, depth int) error {
	return b.figureAligned(pic, alt, title, depth, b.th.Image.Align)
}

// framed is the picture followed by its border, if the theme has one.
func (b *builder) framed(pic *picture) *node.HList {
	w := b.th.Image.BorderWidth.SP
	if w <= 0 || b.th.Image.BorderColor == "" {
		return node.Hpack(pic.node)
	}
	c := rgb(b.th.Image.BorderColor)
	bw, pw, ph := w.ToPT(), pic.w.ToPT(), pic.h.ToPT()
	y := 0.0
	if pic.hangs {
		y = -ph
	}
	r := node.NewRule()
	r.Hide = true
	r.Pre = fmt.Sprintf("q %.4f %.4f %.4f RG %.3f w %.3f %.3f %.3f %.3f re S Q", c.R, c.G, c.B, bw,
		-pw+bw/2, y+bw/2, pw-bw, ph-bw)
	if st := b.th.Image.BorderStyle.Style(); st > frontend.BorderStyleSolid {
		r.Pre = imageFrame(c, st, bw, -pw, y, pw, ph)
	}
	r.Attributes = node.H{"origin": "image border"}
	return node.Hpack(node.InsertAfter(pic.node, pic.node, r))
}

// figureAligned sets a picture against the left or right edge or in the
// middle, tagged as a figure with the alternative text alt.
func (b *builder) figureAligned(pic *picture, alt string, title ast.Inlines, depth int, align string) error {
	avail := b.width - b.indent(depth)
	vl := node.Vpack(b.framed(pic))
	hasCaption := len(title) > 0
	above := hasCaption && b.th.Caption.Position == "above"
	after := b.th.Base.SpaceAfter.SP
	if hasCaption && !above {
		after = b.th.Caption.Gap.SP
	}
	x := b.indent(depth)
	switch align {
	case "center":
		x += (avail - pic.w) / 2
	case "right":
		x += avail - pic.w
	}
	var full ast.Inlines
	if hasCaption {
		label := ast.Inlines{&ast.Text{Value: b.numbered("caption.figure", &b.figures)}}
		full = append(label, title...)
		b.listed("lof", full)
	}
	if above { // the caption comes first and keeps with the picture
		if err := b.figureCaption(full, depth, x, pic.w, avail, true); err != nil {
			return err
		}
	}
	b.takeID() // a destination on the figure comes with its caption
	bl := b.add(vl, 0, after, x)
	bl.KeepTogether = true
	b.retag(vl, "Figure", alt)
	bl.KeepWithNext = hasCaption && !above
	if hasCaption && !above {
		return b.figureCaption(full, depth, x, pic.w, avail, false)
	}
	return nil
}

// caption sets the title of a table of width tableW that starts at x, aligned
// against the table as the theme says.
func (b *builder) caption(in ast.Inlines, depth int, above bool, x, tableW bag.ScaledPoint) error {
	w, cx := b.captionPlace(b.th.Table.Caption.Align, depth, x, tableW, b.width-b.indent(depth))
	vl, err := b.tableCaptionBox(in, w)
	if err != nil {
		return err
	}
	c := b.th.Caption
	if above { // the title of a table stays with it
		b.add(vl, 0, c.Gap.SP, cx).KeepWithNext = true
		return nil
	}
	b.add(vl, 0, b.th.Base.SpaceAfter.SP, cx)
	return nil
}

// captionBox formats a caption w wide.
func (b *builder) captionBox(in ast.Inlines, w bag.ScaledPoint, ha frontend.HorizontalAlignment) (*node.VList, error) {
	return b.captionBoxStyled(in, w, ha, "italic")
}

// tableCaptionBox formats the title of a table w wide, as pdf.block.table.caption says.
func (b *builder) tableCaptionBox(in ast.Inlines, w bag.ScaledPoint) (*node.VList, error) {
	c := b.th.Table.Caption
	return b.captionBoxStyled(in, w, textAlign(c.Align), c.Style)
}

func (b *builder) captionBoxStyled(in ast.Inlines, w bag.ScaledPoint, ha frontend.HorizontalAlignment, style string) (*node.VList, error) {
	c := b.th.Caption
	set := frontend.TypesettingSettings{frontend.SettingColor: string(c.Color)}
	switch style {
	case "italic":
		set[frontend.SettingStyle] = frontend.FontStyleItalic
	case "bold":
		set[frontend.SettingFontWeight] = frontend.FontWeight700
	}
	return b.format(b.inlines(in), set, b.partFont(c.Font), c.Size.SP, c.Leading.SP, w, ha)
}

// textAlign is the alignment of text in a box for a theme value.
func textAlign(align string) frontend.HorizontalAlignment {
	switch align {
	case "left":
		return frontend.HAlignLeft
	case "right":
		return frontend.HAlignRight
	}
	return frontend.HAlignCenter
}

// figureCaption sets the caption of a figure under it. The caption is as
// wide as the picture, or half the text if the picture is narrower, and sits
// against the picture's left edge, its middle or its right edge as
// caption.align says; it is narrowed where the text ends, never moved.
func (b *builder) figureCaption(in ast.Inlines, depth int, x, picW, avail bag.ScaledPoint, above bool) error {
	w, cx := b.captionPlace(b.th.Caption.Align, depth, x, picW, avail)
	vl, err := b.captionBox(in, w, textAlign(b.th.Caption.Align))
	if err != nil {
		return err
	}
	if above { // the caption stays with the picture under it
		b.add(vl, 0, b.th.Caption.Gap.SP, cx).KeepWithNext = true
		return nil
	}
	b.add(vl, 0, b.th.Base.SpaceAfter.SP, cx)
	return nil
}

// captionPlace says how wide a caption is and where it starts, for a box (a
// picture or a table) picW wide that starts at x: it is as wide as the box,
// or half the text if that is more, and sits against the left or the right
// edge of the box or in the middle of it, as far as the text allows.
func (b *builder) captionPlace(align string, depth int, x, picW, avail bag.ScaledPoint) (w, cx bag.ScaledPoint) {
	left := b.indent(depth)
	right := left + avail
	w = min(max(picW, avail/2), avail)
	cx = x
	switch align {
	case "left":
		w = min(w, right-x)
	case "right":
		w = min(w, x+picW-left)
		cx = x + picW - w
	default: // centre on the box, as wide as the text allows on both sides
		w = min(w, picW+2*min(x-left, right-x-picW))
		cx = x + (picW-w)/2
	}
	return w, cx
}

// captioned is an inline picture with its title under it, in the type of a
// caption, as one box on the line: the picture in the middle, the caption as
// wide as the picture or a few words, whichever is more.
func (b *builder) captioned(pic *picture, title string) any {
	c := b.th.Caption
	w := min(max(pic.w, c.Size.SP*8), b.width)
	cap, err := b.captionBox(ast.Inlines{&ast.Text{Value: title}}, w, frontend.HAlignCenter)
	if err != nil || cap.List == nil {
		return inlinePicture(pic)
	}
	row := inlinePicture(pic).(node.Node)
	if gap := (w - pic.w) / 2; gap > 0 {
		g := fixedGlue(gap)
		node.InsertAfter(g, g, row)
		row = g
	}
	line := node.Hpack(row)
	node.InsertAfter(line, line, fixedGlue(c.Gap.SP))
	last := line.Next()
	node.InsertAfter(line, last, cap.List)
	vl := node.Vpack(line)
	box := node.Hpack(vl)
	box.Height, box.Depth = vl.Height+vl.Depth, 0
	return box
}

// imageFrame draws the border of a picture in a line style other than solid:
// the four sides are stroked one by one along the middle of the line, a
// double line as two lines.
func imageFrame(c *color.Color, st frontend.BorderStyle, bw, x, y, w, h float64) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "q %.4f %.4f %.4f RG ", c.R, c.G, c.B)
	in := bw / 2
	top, bottom, left, right := y+h-in, y+in, x+in, x+w-in
	for _, s := range [][4]float64{{left, top, right, top}, {right, top, right, bottom}, {right, bottom, left, bottom}, {left, bottom, left, top}} {
		sb.WriteString(frontend.StrokeOps(st, bw, s[0], s[1], s[2], s[3]))
	}
	sb.WriteString("Q")
	return sb.String()
}
