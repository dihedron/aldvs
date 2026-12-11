package pdf

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/rendertest"
)

// assetDir is the asset directory renderTry gives the host.
var assetDir string

func TestConformance(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")
	rendertest.Run(t, func() render.Renderer { return New() })
}

func txt(s string) ast.Inlines { return ast.Inlines{&ast.Text{Value: s}} }

func para(s string) *ast.Paragraph { return &ast.Paragraph{Content: txt(s)} }

func sampleDoc(paragraphs int) *ast.Document {
	d := &ast.Document{Title: txt("Sample title"), Attributes: map[string]string{"author": "A. Writer"}}
	sec := &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Title: txt("First section")}}
	for i := 0; i < paragraphs; i++ {
		sec.Blocks = append(sec.Blocks, ast.Block(&ast.Paragraph{Content: ast.Inlines{
			&ast.Text{Value: "Words in a paragraph with "}, &ast.Strong{Content: txt("bold")},
			&ast.Text{Value: ", "}, &ast.Emphasis{Content: txt("italic")}, &ast.Text{Value: ", "},
			&ast.Monospace{Content: txt("mono")}, &ast.Text{Value: " and a "},
			&ast.Link{Target: "https://example.org/", Content: txt("link")},
			&ast.Text{Value: " that runs on for a while so that it wraps over more than one line of the page."},
			&ast.Footnote{Number: 1, Content: txt("The note.")},
		}}))
	}
	sec.Blocks = append(sec.Blocks,
		&ast.List{Variant: "unordered", Items: []*ast.ListItem{
			{Blocks: ast.Blocks{para("one"), &ast.List{Variant: "ordered", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("nested")}}}}}},
			{Blocks: ast.Blocks{para("two")}},
		}},
		&ast.List{Variant: "description", Items: []*ast.ListItem{{Terms: []ast.Inlines{txt("term")}, Blocks: ast.Blocks{para("meaning")}}}},
		&ast.BlockNode{Name: "listing", Lines: "line one\n  indented\n"},
		&ast.Break{Variant: "thematic"},
		&ast.Break{Variant: "page"},
		&ast.BlockNode{Name: "admonition", BlockMeta: ast.BlockMeta{Style: "NOTE"}, Blocks: ast.Blocks{para("take note")}},
		&ast.Table{Body: []*ast.Row{{Cells: []*ast.Cell{{Blocks: ast.Blocks{para("a")}}, {Blocks: ast.Blocks{para("b")}}}}}},
		&ast.Macro{Name: "image", Target: "x.png"},
	)
	d.Blocks = ast.Blocks{sec}
	return d
}

func renderDoc(t *testing.T, d *ast.Document, opts map[string]string, theme []byte) []byte {
	t.Helper()
	b, err := renderTry(t, d, opts, theme)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func renderTry(t *testing.T, d *ast.Document, opts map[string]string, theme ...[]byte) ([]byte, error) {
	t.Helper()
	var th []byte
	if len(theme) > 0 {
		th = theme[0]
	}
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	defer func() { _ = h.Close() }()
	err = render.Run(context.Background(), New(), render.Request{Document: d, Options: opts, Theme: th}, h)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(dest, "document.pdf"))
}

func pdftotext(t *testing.T, b []byte) string {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	f := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(f, b, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("pdftotext", "-enc", "UTF-8", "-layout", f, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	// pdftotext ends lines with CR LF on Windows
	return strings.ReplaceAll(string(out), "\r\n", "\n")
}

func TestTheSampleIsAPDFWithItsText(t *testing.T) {
	b := renderDoc(t, sampleDoc(3), nil, nil)
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("not a PDF: %q", b[:8])
	}
	text := pdftotext(t, b)
	if !regexp.MustCompile(`•\s+one`).MatchString(text) {
		t.Errorf("no bullet before one:\n%s", text)
	}
	for _, want := range []string{"Sample title", "First section", "Words in a paragraph", "1. nested", "line one", "take note", "The note."} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestALongDocumentHasSeveralPages(t *testing.T) {
	b := renderDoc(t, sampleDoc(120), map[string]string{"creation-date": "2024-01-02T03:04:05Z"}, nil)
	if n := bytes.Count(b, []byte("/Type /Page\n")) + bytes.Count(b, []byte("/Type /Page ")) + bytes.Count(b, []byte("/Type/Page/")); n < 3 {
		t.Errorf("pages found = %d", n)
	}
	again := renderDoc(t, sampleDoc(120), map[string]string{"creation-date": "2024-01-02T03:04:05Z"}, nil)
	if !bytes.Equal(b, again) {
		t.Error("output differs between runs with a fixed creation date")
	}
}

func TestThemeChecks(t *testing.T) {
	r := New()
	ctx := context.Background()
	if d, err := r.CheckTheme(ctx, nil); err != nil || len(d) != 0 {
		t.Errorf("the empty theme: %v, %v", d, err)
	}
	d, err := r.CheckTheme(ctx, []byte("pdf:\n  page:\n    size: A4\n  bogus: 1\n"))
	if err != nil || len(d) != 1 || d[0].Code != "theme.invalid" || d[0].Span.Start.Line == 0 {
		t.Errorf("unknown key: %+v, %v", d, err)
	}
	for _, bad := range []string{"pdf:\n  page:\n    size: A9\n", "pdf:\n  text:\n    font: nope\n", "pdf:\n  text:\n    size: 12\n", "pdf:\n  text:\n    colour: crimson\n"} {
		if d, _ := r.CheckTheme(ctx, []byte(bad)); len(d) == 0 {
			t.Errorf("no diagnostic for %q", bad)
		}
	}
}

func TestOptions(t *testing.T) {
	for _, bad := range []map[string]string{{"creation-date": "yesterday"}, {"compress": "maybe"}, {"page-size": "A9"}} {
		if _, err := renderTry(t, sampleDoc(1), bad); err == nil {
			t.Errorf("options %v: no error", bad)
		}
	}
	a, err := renderTry(t, sampleDoc(1), map[string]string{"page-size": "Letter", "compress": "false", "creation-date": "2024-01-02T03:04:05Z"})
	if err != nil || !bytes.Contains(a, []byte("612")) {
		t.Errorf("letter: %v", err)
	}
}

func TestEveryInlineAndBlockKindIsHandled(t *testing.T) {
	in := ast.Inlines{
		&ast.Mark{Content: txt("m")}, &ast.Subscript{Content: txt("s")}, &ast.Xref{Target: "x"},
		&ast.Xref{Target: "y", Content: txt("named")}, &ast.Anchor{ID: "a"}, &ast.Image{Alt: "alt"},
		&ast.Passthrough{Value: "pass"}, &ast.Stem{Value: "e=mc2"}, &ast.IndexTerm{Terms: []string{"t"}, Visible: true},
		&ast.IndexTerm{Terms: []string{"hidden"}}, &ast.UI{}, &ast.LineBreak{}, &ast.Link{Target: "u"},
		&ast.Footnote{Number: 2},
	}
	yes := true
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.Paragraph{Content: in},
		&ast.BlockNode{Name: "quote", Blocks: ast.Blocks{para("q")}},
		&ast.BlockNode{Name: "example", Blocks: ast.Blocks{para("e")}},
		&ast.BlockNode{Name: "weird", Blocks: ast.Blocks{para("w")}},
		&ast.BlockNode{Name: "listing"},
		&ast.List{Variant: "callout", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("c")}}, {}}},
		&ast.List{Variant: "unordered", Items: []*ast.ListItem{{Checked: &yes, Blocks: ast.Blocks{&ast.BlockNode{Name: "listing", Lines: "x"}}}}},
		&ast.Section{Level: 9, BlockMeta: ast.BlockMeta{Title: txt("deep")}},
	}}
	b, err := renderTry(t, d, nil)
	if err != nil {
		t.Fatal(err)
	}
	text := pdftotext(t, b)
	for _, want := range []string{"named", "alt", "=", "pass", "c", "deep"} {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q", want)
		}
	}
}

func TestCancellationBetweenBlocks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h, _ := render.NewDirHost(t.TempDir(), "")
	t.Cleanup(func() { _ = h.Close() })
	defer func() { _ = h.Close() }()
	if err := render.Run(ctx, New(), render.Request{Document: sampleDoc(2)}, h); err == nil {
		t.Error("no error for a cancelled context")
	}
}

func TestADocumentTheThemeCannotFit(t *testing.T) {
	theme := []byte("pdf:\n  page:\n    margin:\n      left: 100mm\n      right: 100mm\n")
	if _, err := renderTry(t, sampleDoc(1), nil, theme); err == nil {
		t.Error("margins that leave no room were accepted")
	}
}

func TestOutlineLinksAndAnchors(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.Paragraph{Content: ast.Inlines{&ast.Xref{Target: "b", Ref: "b", Content: txt("to b")}, &ast.Xref{Target: "far"},
			&ast.Link{Target: "https://example.org/"}, &ast.Anchor{ID: "inline"}}},
		&ast.Section{Level: 1, BlockMeta: ast.BlockMeta{ID: "a", Title: txt("Alpha")}, Blocks: ast.Blocks{
			&ast.Section{Level: 3, BlockMeta: ast.BlockMeta{ID: "b", Title: txt("Skips")}},
			&ast.Paragraph{BlockMeta: ast.BlockMeta{ID: "para"}, Content: txt("target")},
		}},
		&ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Title: txt("No ID")}},
	}}
	b := renderDoc(t, d, map[string]string{"compress": "false"}, nil)
	for _, want := range []string{"/Outlines", "(Alpha)", "(Skips)", "(No ID)", "/Subtype /Link", "/URI", "(inline)", "(para)", "(_section_1)"} {
		if !bytes.Contains(b, []byte(want)) && !bytes.Contains(b, []byte(strings.ReplaceAll(want, " /", "/"))) {
			t.Errorf("the file lacks %q", want)
		}
	}
}

func TestListMarkersHang(t *testing.T) {
	long := strings.Repeat("word ", 60)
	d := &ast.Document{Blocks: ast.Blocks{&ast.List{Variant: "unordered", Items: []*ast.ListItem{{Blocks: ast.Blocks{para(long)}}}}}}
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "•") || !strings.HasPrefix(lines[1], "   ") {
		t.Errorf("the list does not hang:\n%s", text)
	}
}

// renderDiag renders and returns the diagnostics too.
func renderDiag(t *testing.T, d *ast.Document) ([]byte, []render.Diagnostic) {
	t.Helper()
	return renderDiagTheme(t, d, nil)
}

func renderDiagTheme(t *testing.T, d *ast.Document, theme []byte) ([]byte, []render.Diagnostic) {
	t.Helper()
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: d, Theme: theme}, h); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "document.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return b, h.Diagnostics()
}

func TestFootnotesStandAtTheFootOfTheirPage(t *testing.T) {
	d := &ast.Document{}
	for i := 1; i <= 60; i++ {
		d.Blocks = append(d.Blocks, &ast.Paragraph{Content: ast.Inlines{
			&ast.Text{Value: fmt.Sprintf("Paragraph %d has a footnote", i)},
			&ast.Footnote{Number: i, Content: txt(fmt.Sprintf("Note text %d", i))},
			&ast.Footnote{Number: i, ID: "again"}, // a repeated reference has no text of its own
		}})
	}
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	pages := strings.Split(strings.TrimRight(text, "\f"), "\f")
	if len(pages) < 2 {
		t.Fatalf("pages = %d", len(pages))
	}
	for i := 1; i <= 60; i++ {
		var at int
		for n, pg := range pages {
			if strings.Contains(pg, fmt.Sprintf("Paragraph %d has", i)) {
				at = n
			}
		}
		pg := pages[at]
		if strings.Count(text, fmt.Sprintf("Note text %d\n", i)) != 1 {
			t.Fatalf("note %d shows %d times", i, strings.Count(text, fmt.Sprintf("Note text %d\n", i)))
		}
		if !strings.Contains(pg, fmt.Sprintf("Note text %d", i)) {
			t.Errorf("note %d is not on page %d, where its paragraph is", i, at+1)
		}
		if strings.Index(pg, fmt.Sprintf("Note text %d", i)) < strings.Index(pg, fmt.Sprintf("Paragraph %d has", i)) {
			t.Errorf("note %d is above its paragraph", i)
		}
	}
}

func TestSourceDateEpoch(t *testing.T) {
	t.Setenv("SOURCE_DATE_EPOCH", "1700000000")
	o, err := readOptions(nil)
	if err != nil || !o.fixed || o.created.Unix() != 1700000000 {
		t.Fatalf("got %v %v %v", o.created, o.fixed, err)
	}
	t.Setenv("SOURCE_DATE_EPOCH", "2026-12-01")
	if _, err := readOptions(nil); err == nil || !strings.Contains(err.Error(), "SOURCE_DATE_EPOCH") {
		t.Fatalf("a date that is not seconds is refused: %v", err)
	}
}
