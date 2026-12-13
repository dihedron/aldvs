package epub

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/rendertest"
)

func TestConformance(t *testing.T) {
	rendertest.Run(t, func() render.Renderer { return New() })
}

func TestAUD15RejectsNonImageAndMetaInfAssets(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "style.css"), []byte("body{}"), 0o600)
	_ = os.MkdirAll(filepath.Join(dir, "META-INF"), 0o750)
	_ = os.WriteFile(filepath.Join(dir, "META-INF", "a.png"), []byte("png"), 0o600)

	zr, _, _ := convert(t, "= T\n:front-cover-image: style.css\n\n== S\n\nimage::style.css[]\n\nimage::META-INF/a.png[]\n", nil, dir)
	seen := map[string]int{}
	for _, f := range zr.File {
		seen[f.Name]++
		if seen[f.Name] > 1 {
			t.Fatalf("duplicate ZIP entry %q in EPUB", f.Name)
		}
		if f.Name == "META-INF/a.png" {
			t.Fatalf("image escaped into META-INF/: %q", f.Name)
		}
	}
}
