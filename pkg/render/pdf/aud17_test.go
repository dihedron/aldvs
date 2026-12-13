package pdf

import (
	"bytes"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/dihedron/aldvs/pkg/theme"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

type countingFS struct {
	fs.FS
	opens int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens++
	return c.FS.Open(name)
}

func TestAUD17MermaidAndThemeImageCached(t *testing.T) {
	t.Run("mermaid fonts and svg cached across passes", func(t *testing.T) {
		b := &builder{mcache: &mermaidCache{svgs: map[[32]byte]mermaidEntry{}}}
		src := "graph LR\nA --> B\n"
		svg1, err := b.renderMermaidCached(src)
		if err != nil || len(svg1) == 0 {
			t.Fatalf("first render: %v", err)
		}
		fontsPtr := b.mcache.fonts
		sub := b.fresh(pageMap{})
		svg2, err := sub.renderMermaidCached(src)
		if err != nil || !bytes.Equal(svg1, svg2) {
			t.Fatalf("cached render mismatch: %v", err)
		}
		if sub.mcache.fonts != fontsPtr {
			t.Fatal("mermaid fonts rebuilt across fresh()")
		}
	})

	t.Run("theme image read and SVG parsed once across pages", func(t *testing.T) {
		rawFS := fstest.MapFS{
			"images/logo.svg": &fstest.MapFile{Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 10"><rect width="20" height="10"/></svg>`)},
		}
		cfs := &countingFS{FS: rawFS}
		f, err := frontend.NewForWriter(&bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		b := &builder{
			f:     f,
			th:    &Theme{Resolved: &theme.Resolved{Chain: []*theme.Pack{{FS: cfs}}}},
			fam:   map[string]*frontend.FontFamily{},
			width: bag.MustSP("400pt"),
			areaH: bag.MustSP("600pt"),
		}
		for range 5 {
			pic, err := b.loadThemeImage("logo.svg", map[string]string{"height": "10pt"}, bag.MustSP("100pt"))
			if err != nil || pic == nil {
				t.Fatalf("loadThemeImage: %v", err)
			}
		}
		if cfs.opens != 1 {
			t.Fatalf("theme logo opened %d times across 5 pages, want 1", cfs.opens)
		}
		if len(b.svgs) != 1 {
			t.Fatalf("expected 1 cached SVG doc, got %d", len(b.svgs))
		}
	})
}
