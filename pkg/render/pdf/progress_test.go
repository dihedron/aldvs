package pdf

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// recorder is a Watcher that keeps what it is told.
type recorder struct {
	themes []string
	begin  []int
	steps  []int
	phases []string
	pages  int
	diags  []string
}

func (r *recorder) Theme(name string, err error)   { r.themes = append(r.themes, fmt.Sprint(name, err)) }
func (r *recorder) Begin(total int)                { r.begin = append(r.begin, total) }
func (r *recorder) Step(done int)                  { r.steps = append(r.steps, done) }
func (r *recorder) Phase(name string)              { r.phases = append(r.phases, name) }
func (r *recorder) Pages(n int)                    { r.pages = n }
func (r *recorder) Diagnostic(d render.Diagnostic) { r.diags = append(r.diags, d.Code) }

func watched(t *testing.T, d *ast.Document, ref string) (*recorder, error) {
	t.Helper()
	h, err := render.NewDirHost(t.TempDir(), assetDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	rec := &recorder{}
	h.Watch = rec
	return rec, render.Run(context.Background(), New(), render.Request{Document: d, ThemeRef: ref}, h)
}

func TestConversionTellsItsThemesAndProgress(t *testing.T) {
	para := func(s string) ast.Block { return &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: s}}} }
	sec := &ast.Section{Level: 1, Title: ast.Inlines{&ast.Text{Value: "S"}}, Blocks: ast.Blocks{para("a"), para("b")}}
	rec, err := watched(t, &ast.Document{Blocks: ast.Blocks{sec, para("c")}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.themes) == 0 || rec.themes[0] != "default<nil>" {
		t.Errorf("themes: %v", rec.themes)
	}
	if len(rec.begin) == 0 || rec.begin[0] != 4 { // the section, its two paragraphs, the last paragraph
		t.Errorf("total: %v", rec.begin)
	}
	if n := len(rec.steps); n == 0 || rec.steps[n-1] != 4 {
		t.Errorf("the bar does not end full: %v", rec.steps)
	}
	if rec.pages != 1 {
		t.Errorf("pages: %d", rec.pages)
	}
}

func TestAThemeThatCannotBeLoadedIsTold(t *testing.T) {
	rec, err := watched(t, &ast.Document{}, "no-such-theme")
	if err == nil || len(rec.themes) != 1 || rec.themes[0] == "no-such-theme<nil>" {
		t.Errorf("%v %v", err, rec.themes)
	}
}

func TestAWarningIsToldAsSoonAsTheBlockIsBuilt(t *testing.T) {
	bad := &ast.Paragraph{Content: ast.Inlines{&ast.Stem{Notation: "latexmath", Value: `\frac{1}{`}}}
	rec, err := watched(t, &ast.Document{Blocks: ast.Blocks{bad}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rec.diags, "pdf.math") {
		t.Errorf("the watcher was not told while building: %v", rec.diags)
	}
}

func TestAWarningFromInsideABoxIsToldAtOnce(t *testing.T) {
	bad := &ast.Paragraph{Content: ast.Inlines{&ast.Stem{Notation: "latexmath", Value: `\frac{1}{`}}}
	box := &ast.BlockNode{Name: "admonition", Form: "paragraph", BlockMeta: ast.BlockMeta{Style: "NOTE"}, Blocks: ast.Blocks{bad}}
	rec, err := watched(t, &ast.Document{Blocks: ast.Blocks{box}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rec.diags, "pdf.math") {
		t.Errorf("not told while the box was built: %v", rec.diags)
	}
	if len(rec.begin) == 0 || rec.begin[0] != 2 || rec.steps[len(rec.steps)-1] != 2 {
		t.Errorf("the box is counted once: begin %v, steps %v", rec.begin, rec.steps)
	}
}
