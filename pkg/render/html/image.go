package html

import (
	"encoding/base64"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

const maxImageBytes = 64 << 20

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".svg": "image/svg+xml", ".webp": "image/webp"}

// imageSrc is the value of the src of a picture: the path under imagesdir, or
// with data-uri the picture itself as a data URI. A target that cannot be
// shown is "".
func (d *doc) imageSrc(target string, sp ast.Span) string {
	if strings.Contains(target, "://") {
		return d.url(target, sp)
	}
	ref := target
	if dir := d.attrs["imagesdir"]; dir != "" && !path.IsAbs(target) {
		ref = path.Join(dir, target)
	}
	if !d.has("data-uri") {
		if d.req.Options["copy-images"] == "true" {
			d.copyImage(ref, sp)
		}
		return d.url(ref, sp)
	}
	return d.dataURI(ref, sp)
}

// copyImage writes a picture of the document's directory beside the page, at
// the same relative path, once.
func (d *doc) copyImage(ref string, sp ast.Span) {
	if path.IsAbs(ref) {
		return
	}
	ref = path.Clean(ref)
	if ref == "." || strings.HasPrefix(ref, "..") || d.copied[ref] {
		return
	}
	if d.copied == nil {
		d.copied = map[string]bool{}
	}
	d.copied[ref] = true
	rc, err := d.host.Asset(d.ctx, ref)
	if err != nil {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not copied: %v", ref, err)
		return
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not copied: it cannot be read, or it is larger than %d MiB", ref, maxImageBytes>>20)
		return
	}
	w, err := d.host.Create(d.ctx, ref)
	if err != nil {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not copied: %v", ref, err)
		return
	}
	if _, err := w.Write(data); err != nil {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not copied: %v", ref, err)
	}
	_ = w.Close()
}

// dataURI is a picture of the document's directory as a data URI; when it
// cannot be read, its path.
func (d *doc) dataURI(ref string, sp ast.Span) string {
	safe := d.url(ref, sp)
	if safe == "" {
		return ""
	}
	mime, ok := imageTypes[strings.ToLower(path.Ext(ref))]
	if !ok {
		mime, ok = map[string]string{".ico": "image/x-icon"}[strings.ToLower(path.Ext(ref))]
	}
	if !ok {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not a PNG, JPEG, GIF, SVG, WebP or ICO file: it is not embedded", ref)
		return safe
	}
	rc, err := d.host.Asset(d.ctx, ref)
	if err != nil {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not embedded: %v", ref, err)
		return safe
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		d.note(render.SeverityWarning, "html.image", sp, "the picture %q is not embedded: it cannot be read, or it is larger than %d MiB", ref, maxImageBytes>>20)
		return safe
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func altOf(alt, target string) string {
	if alt != "" {
		return alt
	}
	base := path.Base(target)
	return strings.ReplaceAll(strings.TrimSuffix(base, path.Ext(base)), "_", " ")
}

func (d *doc) img(target, alt string, a map[string]string, sp ast.Span) string {
	src := d.imageSrc(target, sp)
	if src == "" {
		return esc(altOf(alt, target))
	}
	alt = firstOf(alt, a["alt"])
	decorative := a["opts"] == "decorative"
	altText := altOf(alt, target)
	if decorative {
		altText = ""
	}
	return `<img src="` + esc(src) + `" alt="` + esc(altText) + `"` +
		attrList("width", a["width"], "height", a["height"], "title", a["title"], "loading", a["loading"]) + ">"
}

func (d *doc) inlineImage(n *ast.Image) string {
	out := d.img(n.Target, n.Alt, n.Attributes, n.Span)
	if l := n.Attributes["link"]; l != "" {
		if u := d.url(l, n.Span); u != "" {
			out = `<a class="image" href="` + esc(u) + `">` + out + "</a>"
		}
	}
	return `<span class="` + esc(classes("image", n.Attributes["role"])) + `">` + out + "</span>"
}

func (d *doc) imageBlock(m *ast.Macro) {
	class := classes("imageblock", m.Attributes["align"], floatClass(m.Attributes["float"]))
	if a := m.Attributes["align"]; a != "" {
		class = classes("imageblock", "text-"+a, floatClass(m.Attributes["float"]))
	}
	d.open(m, class)
	out := d.img(m.Target, m.Attributes["alt"], m.Attributes, m.Span)
	if l := m.Attributes["link"]; l != "" {
		if u := d.url(l, m.Span); u != "" {
			out = `<a class="image" href="` + esc(u) + `">` + out + "</a>"
		}
	}
	d.w(`<div class="content">` + "\n" + out + "\n</div>\n")
	d.figureTitle(m.Title)
	d.w("</div>\n")
}

// figureTitle writes the numbered caption of a figure.
func (d *doc) figureTitle(title ast.Inlines) {
	if len(title) == 0 {
		return
	}
	d.w(`<div class="title">`)
	if !d.isUnset("caption.figure") {
		d.fig++
		d.w(esc(d.label("caption.figure")) + " " + strconv.Itoa(d.fig) + ". ")
	}
	d.w(d.inlines(title) + "</div>\n")
}
