package docx

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // the formats Word shows, read for their size
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"path"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/svgreader"
)

const maxImageBytes = 64 << 20

// medium is a picture in the package.
type medium struct {
	name, ext, mime string
	data            []byte
	w, h            int // pixels
	// svg is the drawing the bitmap in data stands in for, and its name
	svg     []byte
	svgName string
}

var mimes = map[string]string{"png": "image/png", "jpeg": "image/jpeg", "gif": "image/gif"}

// load reads a picture of the document once, however many times it is shown.
func (d *doc) load(target string) (*medium, error) {
	ref := target
	if !strings.Contains(target, "://") && !path.IsAbs(target) {
		if dir := d.attrs["imagesdir"]; dir != "" {
			ref = path.Join(dir, target)
		} else if target != "" {
			ref = path.Clean(target)
		}
	}
	if m, ok := d.media[ref]; ok {
		return m, nil
	}
	rc, err := d.host.Asset(d.ctx, ref)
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
	return d.add(ref, data)
}

// add puts a picture in the package under ref, the key it is found again by.
func (d *doc) add(ref string, data []byte) (*medium, error) {
	m, err := d.decode(ref, data)
	if err != nil {
		return nil, err
	}
	m.name = "image" + itoa(len(d.mediaSeq)+1) + "." + m.ext
	if m.svg != nil {
		m.svgName = "image" + itoa(len(d.mediaSeq)+2) + ".svg"
	}
	d.media[ref] = m
	d.mediaSeq = append(d.mediaSeq, m)
	return m, nil
}

// decode reads a picture: a bitmap Word shows as it is, or an SVG drawing,
// which is kept and given a bitmap to stand in for it (Word 2016 and later
// show the drawing, an older reader and LibreOffice the bitmap).
func (d *doc) decode(ref string, data []byte) (*medium, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil {
		return &medium{ext: format, mime: mimes[format], data: data, w: cfg.Width, h: cfg.Height}, nil
	}
	if !strings.HasSuffix(strings.ToLower(ref), ".svg") && !bytes.Contains(data[:min(len(data), 1024)], []byte("<svg")) {
		return nil, fmt.Errorf("not a PNG, JPEG, GIF or SVG picture")
	}
	doc, err := svgreader.Parse(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("the SVG cannot be read: %w", err)
	}
	wPt, hPt := doc.Width, doc.Height
	if wPt <= 0 || hPt <= 0 {
		wPt, hPt = 300*0.75, 150*0.75
	}
	// the drawing at 96 dpi is its natural size; the bitmap has twice the pixels
	nw, nh := int(math.Ceil(wPt*96/72)), int(math.Ceil(hPt*96/72))
	rw, rh := 2*nw, 2*nh
	for rw*rh > 16<<20 || rw > 8192 || rh > 8192 {
		rw, rh = rw/2, rh/2
	}
	img, err := doc.Rasterize(max(rw, 1), max(rh, 1), func(msg string) { d.note(render.SeverityInfo, "docx.image", ast.Span{}, "%s", msg) })
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return &medium{ext: "png", mime: "image/png", data: buf.Bytes(), svg: data, w: max(nw, 1), h: max(nh, 1)}, nil
}

// emu is a length in English Metric Units: 9525 to the pixel, 12700 to the point.
func emu(s string, whole int) (int, bool) {
	s = strings.TrimSpace(s)
	scale := 9525.0
	switch {
	case strings.HasSuffix(s, "%"):
		s, scale = strings.TrimSuffix(s, "%"), float64(whole)/100
	case strings.HasSuffix(s, "pt"):
		s, scale = strings.TrimSuffix(s, "pt"), 12700
	case strings.HasSuffix(s, "px"):
		s = strings.TrimSuffix(s, "px")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 || v > 1e6 {
		return 0, false
	}
	return int(v * scale), true
}

// image is a picture as a run: its size is the attributes' width and height,
// else its own, never wider than the text. A picture that cannot be read is
// replaced by its alternative text.
func (d *doc) image(target, alt string, attrs map[string]string, sp ast.Span) string {
	run, _ := d.picture(target, alt, attrs, sp)
	return run
}

// picture is image, and the width it has in EMU (0 for the alternative text).
func (d *doc) picture(target, alt string, attrs map[string]string, sp ast.Span) (string, int) {
	if alt == "" {
		alt = attrs["alt"]
	}
	if alt == "" {
		alt = target
	}
	m, err := d.load(target)
	if err != nil {
		d.note(render.SeverityWarning, "docx.image", sp, "the image %q is left out: %v", target, err)
		return run("", t("["+alt+"]")), 0
	}
	return d.drawing(m, alt, attrs)
}

// drawing is the run of a picture of the package, and its width in EMU.
func (d *doc) drawing(m *medium, alt string, attrs map[string]string) (string, int) {
	avail := d.width() * 635
	w, h := m.w*9525, m.h*9525
	ratio := float64(m.h) / float64(m.w)
	if aw, ok := emu(attrs["width"], avail); ok {
		w, h = aw, int(float64(aw)*ratio)
		if ah, ok := emu(attrs["height"], avail); ok {
			h = ah
		}
	} else if ah, ok := emu(attrs["height"], avail); ok {
		w, h = int(float64(ah)/ratio), ah
	}
	if w > avail && avail > 0 {
		w, h = avail, int(float64(avail)*ratio)
	}
	id := d.rels.add("image", "media/"+m.name, false)
	d.drawN++
	n := itoa(d.drawN)
	cx, cy := itoa(w), itoa(h)
	return `<w:r><w:drawing><wp:inline distT="0" distB="0" distL="0" distR="0"><wp:extent cx="` + cx + `" cy="` + cy + `"/>` +
		`<wp:docPr id="` + n + `" name="Picture ` + n + `" descr="` + esc(alt) + `"/>` +
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks noChangeAspect="1"/></wp:cNvGraphicFramePr>` +
		`<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic>` +
		`<pic:nvPicPr><pic:cNvPr id="` + n + `" name="` + esc(m.name) + `" descr="` + esc(alt) + `"/><pic:cNvPicPr/></pic:nvPicPr>` +
		`<pic:blipFill><a:blip r:embed="` + id + `">` + d.svgBlip(m) + `</a:blip><a:stretch><a:fillRect/></a:stretch></pic:blipFill>` +
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` + cx + `" cy="` + cy + `"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr>` +
		`</pic:pic></a:graphicData></a:graphic></wp:inline></w:drawing></w:r>`, w
}

// imageBlock is a picture on a line of its own, with its caption below it.
func (d *doc) imageBlock(m *ast.Macro) {
	if side := floatSide(m); side != "" && d.cell == 0 {
		d.floatImage(m, side)
		return
	}
	d.imageBlockPlain(m)
}

func (d *doc) imageBlockPlain(m *ast.Macro) {
	align := d.pictureAlign(m.Attributes["align"])
	d.para(pOpts{jc: align, keepNext: len(m.Title) > 0, ltr: false}, d.image(m.Target, m.Attributes["alt"], m.Attributes, m.Span))
	if len(m.Title) > 0 {
		d.captionPara("caption.figure", "Figure", &d.fig, m.Title, "Caption", "center", false)
	}
}

// pictureAlign is the justification of a picture's paragraph: centred
// unless the align attribute says left or right.
func (d *doc) pictureAlign(a string) string {
	switch a {
	case "left":
		if d.rtl {
			return "right"
		}
		return "left"
	case "right":
		return d.endAlign()
	}
	return "center"
}

// floatSide is left or right for a picture the text runs round: the float
// attribute, or a role of that name.
func floatSide(m *ast.Macro) string {
	if f := m.Attributes["float"]; f == "left" || f == "right" {
		return f
	}
	side := ""
	for _, r := range strings.Fields(m.Attributes["role"]) {
		if r == "left" || r == "right" {
			side = r
		}
	}
	return side
}

// floatImage sets a picture, and its caption, in a table that floats at the
// margin: the paragraph after it runs round it, as Word does for a table with
// text wrapping. A picture as wide as the text is not floated.
func (d *doc) floatImage(m *ast.Macro, side string) {
	_, w := d.picture(m.Target, m.Attributes["alt"], m.Attributes, m.Span)
	if w == 0 || w/635 >= d.width() {
		d.imageBlockPlain(m)
		return
	}
	width := w/635 + 216
	keep := d.pending
	d.pending = ""
	body := d.capture(w/635, "TableText", style{}, "center", func() {
		d.pending = keep
		d.para(pOpts{jc: "center", keepNext: len(m.Title) > 0}, d.image(m.Target, m.Attributes["alt"], m.Attributes, m.Span))
		if len(m.Title) > 0 {
			d.captionPara("caption.figure", "Figure", &d.fig, m.Title, "Caption", "center", false)
		}
	})
	d.emit(`<w:tbl><w:tblPr><w:tblStyle w:val="AsciiDocTableBare"/><w:tblpPr w:leftFromText="227" w:rightFromText="227" w:vertAnchor="text" w:horzAnchor="margin" w:tblpXSpec="` + side + `" w:tblpY="1"/>` +
		`<w:tblW w:w="` + itoa(width) + `" w:type="dxa"/><w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid><w:gridCol w:w="` + itoa(width) + `"/></w:tblGrid>` +
		`<w:tr><w:tc><w:tcPr><w:tcW w:w="` + itoa(width) + `" w:type="dxa"/></w:tcPr>` + body + `</w:tc></w:tr></w:tbl>`)
}

// svgBlip is the extension that makes Word show the drawing in place of its
// bitmap.
func (d *doc) svgBlip(m *medium) string {
	if m.svg == nil {
		return ""
	}
	id := d.rels.add("image", "media/"+m.svgName, false)
	return `<a:extLst><a:ext uri="{96DAC541-7B7A-43D3-8B79-37D633B846F1}"><asvg:svgBlip xmlns:asvg="http://schemas.microsoft.com/office/drawing/2016/SVG/main" r:embed="` + id + `"/></a:ext></a:extLst>`
}
