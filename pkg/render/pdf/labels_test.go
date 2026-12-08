package pdf

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/locale"
	"github.com/dihedron/galley/pkg/render"
)

func renderLabels(t *testing.T, d *ast.Document, labels map[string]string, theme []byte) ([]byte, []render.Diagnostic) {
	t.Helper()
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: d, Theme: theme, Labels: labels}, h); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "document.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return b, h.Diagnostics()
}

func italian(t *testing.T) map[string]string {
	t.Helper()
	c, errs := locale.NewCatalog(nil)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	l, err := c.Labels("it")
	if err != nil {
		t.Fatal(err)
	}
	return l.All()
}

func labelDoc(attrs map[string]string) *ast.Document {
	tb := &ast.Table{
		BlockMeta: ast.BlockMeta{Title: txt("Prezzi")},
		Columns:   []ast.Column{{Width: 1}},
		Body:      []*ast.Row{row("mela")},
	}
	bs := ast.Blocks{
		block("admonition", "NOTE", "", para("una nota")),
		block("admonition", "WARNING", "", para("un avviso")),
		block("admonition", "CAUTION", "", para("una cautela")),
		block("example", "", "Esempio uno", para("testo")),
		tb,
		sec(1, "Extra", "appendix"),
	}
	markNumbered(bs)
	return &ast.Document{Attributes: attrs, Blocks: bs}
}

func TestLabelsComeFromTheRequest(t *testing.T) {
	out, diags := renderLabels(t, labelDoc(map[string]string{"sectnums": "", "toc": ""}), italian(t), nil)
	for _, d := range diags {
		if d.Code == "pdf.glyph" {
			t.Errorf("Italian is drawn by the embedded fonts: %v", d)
		}
	}
	text := pdftotext(t, out)
	for _, want := range []string{"NOTA", "AVVERTENZA", "ATTENZIONE", "Esempio 1. Esempio uno", "Tabella 1. Prezzi", "Appendice A: Extra", "Indice"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for _, not := range []string{"WARNING", "Table 1", "Appendix", "Table of Contents"} {
		if strings.Contains(text, not) {
			t.Errorf("English %q is left in\n%s", not, text)
		}
	}
}

func TestAttributesOfTheDocumentBeatTheLabels(t *testing.T) {
	d := labelDoc(map[string]string{"note-caption": "Annotazione", "table-caption": "Tav.", "toc": "", "toc-title": "Sommario"})
	text := pdftotext(t, renderLabelsOnly(t, d, italian(t)))
	for _, want := range []string{"ANNOTAZIONE", "Tav. 1. Prezzi", "Sommario", "AVVERTENZA"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

func renderLabelsOnly(t *testing.T, d *ast.Document, labels map[string]string) []byte {
	t.Helper()
	out, _ := renderLabels(t, d, labels, nil)
	return out
}

func TestALabelTheRequestLacksIsEnglish(t *testing.T) {
	text := pdftotext(t, renderLabelsOnly(t, labelDoc(nil), map[string]string{"admonition.note": "Nota"}))
	for _, want := range []string{"NOTA", "WARNING", "Table 1. Prezzi", "Example 1."} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

func TestAdmonitionLabelTextTransform(t *testing.T) {
	for transform, want := range map[string]string{"none": "Avvertenza", "lowercase": "avvertenza", "uppercase": "AVVERTENZA"} {
		theme := []byte("pdf: {block: {admonition: {label: {text-transform: " + transform + "}}}}")
		text := pdftotext(t, func() []byte { out, _ := renderLabels(t, labelDoc(nil), italian(t), theme); return out }())
		if !strings.Contains(text, want) {
			t.Errorf("%s: no %q in\n%s", transform, want, text)
		}
	}
	if _, err := load([]byte("pdf: {block: {admonition: {label: {text-transform: shout}}}}")); err == nil || !strings.Contains(err.Error(), "text-transform") {
		t.Errorf("a bad text-transform: %v", err)
	}
	if _, err := load([]byte("pdf: {block: {admonition: {label: {size: 3pt}}}}")); err == nil {
		t.Error("an unknown key of the label was accepted")
	}
	th, err := load(nil)
	if err != nil || th.Admonition.LabelTransform != "uppercase" {
		t.Errorf("the default is uppercase: %q, %v", th.Admonition.LabelTransform, err)
	}
}

func TestAGlyphTheFontLacksIsReportedOnce(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{
		block("admonition", "CAUTION", "", para("one")),
		block("admonition", "CAUTION", "", para("two")),
	}}
	out, diags := renderLabels(t, d, map[string]string{"admonition.caution": "注意"}, nil)
	if len(out) == 0 {
		t.Fatal("no output")
	}
	var got []render.Diagnostic
	for _, dg := range diags {
		if dg.Code == "pdf.glyph" {
			got = append(got, dg)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0].Message, "admonition.caution") || got[0].Severity != render.SeverityWarning {
		t.Errorf("want one warning that names the label, got %v", got)
	}
}
