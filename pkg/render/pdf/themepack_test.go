package pdf

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
)

func logoPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func renderPack(t *testing.T, ref string, packs ...render.ThemePack) ([]render.Diagnostic, error) {
	t.Helper()
	h, err := render.NewDirHost(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	d := &ast.Document{Blocks: []ast.Block{&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "body"}}}}}
	err = render.Run(context.Background(), New(), render.Request{Document: d, ThemeRef: ref, ThemePacks: packs}, h)
	return h.Diagnostics(), err
}

func TestThemePackImagesAndExtends(t *testing.T) {
	parent := render.ThemePack{Path: "base-1.0.0.zip", Files: map[string][]byte{
		"theme.yaml":      []byte("name: base\nversion: 1.0.0\npdf:\n  footer:\n    recto: {center: \"image:logo.png[height=12pt]\"}\n    verso: {center: \"image:logo.png[height=12pt]\"}\n"),
		"images/logo.png": logoPNG(t),
	}}
	child := render.ThemePack{Path: "kid-1.0.0.zip", Files: map[string][]byte{
		"theme.yaml": []byte("name: kid\nversion: 1.0.0\nextends: base@1.0.0\n"),
	}}
	diags, err := renderPack(t, "kid", parent, child)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		if d.Code == "pdf.image" {
			t.Errorf("the logo of the parent pack was not found: %s", d.Message)
		}
	}
	// a pack without the image: the same theme warns
	parent.Files = map[string][]byte{"theme.yaml": parent.Files["theme.yaml"]}
	diags, err = renderPack(t, "kid", parent, child)
	if err != nil {
		t.Fatal(err)
	}
	warned := false
	for _, d := range diags {
		warned = warned || d.Code == "pdf.image"
	}
	if !warned {
		t.Error("a missing theme image is not reported")
	}
}

func TestThemeRefErrors(t *testing.T) {
	if _, err := renderPack(t, "nope"); err == nil {
		t.Error("an unknown theme was accepted")
	}
	if _, err := renderPack(t, "Bad Name"); err == nil {
		t.Error("a bad reference was accepted")
	}
	if _, err := renderPack(t, "x", render.ThemePack{Path: "x.zip", Files: map[string][]byte{}}); err == nil {
		t.Error("a pack with no manifest was accepted")
	}
	if _, err := renderPack(t, ""); err != nil {
		t.Errorf("the default theme: %v", err)
	}
}

func TestThemeImageStaysInImages(t *testing.T) {
	p := render.ThemePack{Path: "a-1.0.0.zip", Files: map[string][]byte{
		"theme.yaml": []byte("name: a\nversion: 1.0.0\npdf:\n  footer:\n    recto: {center: \"image:../secret.png[height=12pt]\"}\n    verso: {center: \"image:../secret.png[height=12pt]\"}\n"),
		"secret.png": logoPNG(t),
	}}
	diags, err := renderPack(t, "a", p)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range diags {
		found = found || d.Code == "pdf.image"
	}
	if !found {
		t.Error("an image outside images/ was read")
	}
}
