package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
)

// assets writes a PNG and a JPEG into a new directory and makes it the asset
// directory of the test.
func assets(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	im := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for x := 0; x < 200; x++ {
		for y := 0; y < 100; y++ {
			im.Set(x, y, color.RGBA{uint8(x), uint8(y * 2), 128, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "img"), 0o755); err != nil {
		t.Fatal(err)
	}
	must := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	must("img/a.png", b.Bytes())
	b.Reset()
	if err := jpeg.Encode(&b, im, nil); err != nil {
		t.Fatal(err)
	}
	must("img/b.jpg", b.Bytes())
	must("img/bad.png", []byte("not an image"))
	must("img/d.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="100"><rect width="200" height="100" fill="#cde"/><text x="100" y="50" font-family="sans-serif" font-size="20" text-anchor="middle">Label</text></svg>`))
	must("img/bad.svg", []byte("<svg><unclosed>"))
	must("img/sniffed", []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="50" height="50"><circle cx="25" cy="25" r="20"/></svg>`))
	old := assetDir
	assetDir = dir
	t.Cleanup(func() { assetDir = old })
}

func imageDoc(attrs map[string]string, title string) *ast.Document {
	m := &ast.Macro{Name: "image", Target: "a.png"}
	m.Attributes = attrs
	if title != "" {
		m.Title = txt(title)
	}
	return &ast.Document{Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{
		para("before"), m, &ast.Macro{Name: "image", Target: "b.jpg", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"width": "50%"}}},
		&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "inline "}, &ast.Image{Target: "a.png", Alt: "x", Attributes: map[string]string{"width": "20pt"}}}},
	}}
}

func TestImagesAreEmbedded(t *testing.T) {
	assets(t)
	b := renderDoc(t, imageDoc(map[string]string{"width": "200"}, "A picture"), map[string]string{"compress": "false"}, nil)
	if n := bytes.Count(b, []byte("/Subtype /Image")) + bytes.Count(b, []byte("/Subtype/Image")); n < 2 {
		t.Errorf("images in the file = %d", n)
	}
	text := pdftotext(t, b)
	if !strings.Contains(text, "Figure 1. A picture") {
		t.Errorf("no caption:\n%s", text)
	}
}

func TestImageSizes(t *testing.T) {
	assets(t)
	for _, attrs := range []map[string]string{{"width": "9999"}, {"height": "40pt"}, {"width": "10%", "height": "30"}, {"width": "bogus"}, {"width": "-4"}} {
		if _, err := renderTry(t, imageDoc(attrs, ""), nil); err != nil {
			t.Errorf("%v: %v", attrs, err)
		}
	}
}

func TestMissingAndBrokenImagesAreReported(t *testing.T) {
	assets(t)
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.Macro{Name: "image", Target: "img/nope.png", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"alt": "lost"}}},
		&ast.Macro{Name: "image", Target: "img/bad.png"},
		&ast.Paragraph{Content: ast.Inlines{&ast.Image{Target: "img/nope.png", Alt: "inline lost"}}},
	}}
	b, diags := renderDiag(t, d)
	text := pdftotext(t, b)
	for _, want := range []string{"[lost]", "[img/bad.png]", "[inline lost]"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	n := 0
	for _, dg := range diags {
		if dg.Code == "pdf.image" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("pdf.image diagnostics = %d, want 3", n)
	}
}

func TestSVGImagesAreDrawnAsVectors(t *testing.T) {
	assets(t)
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.Macro{Name: "image", Target: "img/d.svg", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"width": "50%"}, Title: txt("Vector")}},
		&ast.Macro{Name: "image", Target: "img/sniffed", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"height": "40pt"}}},
		&ast.Macro{Name: "image", Target: "img/bad.svg"},
		&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "inline "}, &ast.Image{Target: "img/d.svg", Alt: "d", Attributes: map[string]string{"width": "40pt"}}, &ast.Text{Value: " done"}}},
	}}
	b, diags := renderDiag(t, d)
	text := pdftotext(t, b)
	for _, want := range []string{"Label", "Figure 1. Vector", "inline", "done"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
	bad := 0
	for _, dg := range diags {
		if dg.Code == "pdf.image" {
			bad++
		}
	}
	if bad != 1 {
		t.Errorf("pdf.image diagnostics = %d, want 1 (the broken SVG)", bad)
	}
}

func TestImagePlacementAndWrap(t *testing.T) {
	assets(t)
	img := func(attrs map[string]string, title string) *ast.Macro {
		m := &ast.Macro{Name: "image", Target: "a.png", BlockMeta: ast.BlockMeta{Attributes: attrs}}
		if title != "" {
			m.Title = txt(title)
		}
		return m
	}
	long := strings.Repeat("running round the picture ", 60)
	d := &ast.Document{Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{
		img(map[string]string{"align": "right", "width": "30%"}, "Right"),
		img(map[string]string{"align": "left", "width": "30%"}, ""),
		img(map[string]string{"float": "left", "width": "30%"}, "Wrapped"),
		para(long),
		img(map[string]string{"role": "right", "width": "30%"}, ""),
		para("short"),
		img(map[string]string{"float": "left", "width": "30%"}, ""), // no paragraph follows
		block("sidebar", "", "", para("box")),
		img(map[string]string{"float": "right"}, "Last"), // last in the document
	}}
	theme := []byte("pdf: {block: {image: {align: left, width: 80%, border-width: 1pt, border-colour: \"#cc0000\", wrap-gap: 6pt}}}")
	text := pdftotext(t, renderDoc(t, d, nil, theme))
	for _, want := range []string{"Figure 1. Right", "Figure 2. Wrapped", "Figure 3. Last", "running round the picture", "short", "box"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
}

func TestThemeRejectsBadImageValues(t *testing.T) {
	for _, y := range []string{"pdf: {block: {image: {align: middle}}}", "pdf: {block: {image: {width: 120%}}}", "pdf: {block: {image: {width: 50}}}", "pdf: {block: {image: {width: 0%}}}"} {
		if _, err := load([]byte(y)); err == nil {
			t.Errorf("%s accepted", y)
		}
	}
	if _, err := load([]byte("pdf: {block: {image: {align: right, width: 50%}}}")); err != nil {
		t.Error(err)
	}
}

func TestCaptionAlignment(t *testing.T) {
	assets(t)
	m := &ast.Macro{Name: "image", Target: "a.png", BlockMeta: ast.BlockMeta{Title: txt("Caption here"), Attributes: map[string]string{"width": "20%", "align": "right"}}}
	w := &ast.Macro{Name: "image", Target: "a.png", BlockMeta: ast.BlockMeta{Title: txt("Wrapped caption"), Attributes: map[string]string{"width": "20%", "float": "left"}}}
	for _, a := range []string{"left", "center", "right"} {
		d := &ast.Document{Attributes: map[string]string{"imagesdir": "img"}, Blocks: ast.Blocks{m, w, para("text")}}
		text := pdftotext(t, renderDoc(t, d, nil, []byte("pdf: {block: {image: {caption: {align: "+a+"}}}}")))
		if !strings.Contains(text, "Caption") || !strings.Contains(text, "Wrapped") {
			t.Errorf("%s: caption missing in %q", a, text)
		}
	}
	if _, err := load([]byte("pdf: {block: {image: {caption: {align: justify}}}}")); err == nil {
		t.Error("caption.align justify accepted")
	}
}

// TestDimensionUnits checks the lengths of width and height: a percentage, a
// bare number (pixels) and every unit of bag.SP, which a document gives as
// it would to any AsciiDoc processor (B-46: 60mm was ignored).
func TestDimensionUnits(t *testing.T) {
	b := &builder{}
	whole := bag.MustSP("400pt")
	for _, c := range []struct {
		in   string
		want string
		ok   bool
	}{
		{"50%", "200pt", true},
		{"100", "75pt", true},
		{"100px", "75pt", true},
		{"60pt", "60pt", true},
		{"25.4mm", "72pt", true},
		{"2.54cm", "72pt", true},
		{"1in", "72pt", true},
		{"1pc", "12pt", true},
		{" 1in ", "72pt", true},
		{"", "", false},
		{"0mm", "", false},
		{"-3cm", "", false},
		{"60furlongs", "", false},
		{"wide", "", false},
		{"1e9in", "", false},
	} {
		got, ok := b.dimension(c.in, whole)
		if ok != c.ok {
			t.Errorf("dimension(%q): ok = %v, want %v", c.in, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		want := bag.MustSP(c.want)
		if d := got - want; d < -bag.Factor/100 || d > bag.Factor/100 {
			t.Errorf("dimension(%q) = %v, want %v", c.in, got, want)
		}
	}
}
