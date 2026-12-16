package pdf

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// A theme may replace the mono font with one that has no arrows or bullets:
// the built-in symbol font still backs up every family.
func TestSymbolFontBacksUpEveryFamily(t *testing.T) {
	crimson, err := os.ReadFile("../../../testdata/fonts/CrimsonPro-Regular.ttf")
	if err != nil {
		t.Skip("no test font")
	}
	pack := render.ThemePack{Path: "nomono-1.0.0.zip", Files: map[string][]byte{
		"theme.yaml":  []byte("name: nomono\nversion: 1.0.0\nfonts:\n  default-mono-font: fonts/c.ttf\n"),
		"fonts/c.ttf": crimson,
	}}
	d := &ast.Document{Blocks: ast.Blocks{
		para("arrows \u2192 \u21d2 \u2190 and a \u25aa square"),
		&ast.List{Variant: "unordered", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("one"),
			&ast.List{Variant: "unordered", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("two")}}}}}}}},
	}}
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: d, ThemeRef: "nomono", ThemePacks: []render.ThemePack{pack}, Options: map[string]string{"compress": "false"}}, h); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "document.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "NotoSansMono") { // text extraction says nothing about a glyph that is not drawn
		t.Error("the symbol font is not in the PDF: the arrows are drawn with a font that has none")
	}
	text := pdftotext(t, b)
	for _, want := range []string{"\u2192", "\u21d2", "\u2190", "\u25aa"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is lost: %q", want, text)
		}
	}
}
