package pdf

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// TestVeraPDFAcceptsTheFiles checks the PDF/A and PDF/UA files with veraPDF
// (PA-6). The test runs where VERAPDF names the program, as the CI does.
func TestVeraPDFAcceptsTheFiles(t *testing.T) {
	prog := os.Getenv("VERAPDF")
	if prog == "" {
		t.Skip("VERAPDF is not set")
	}
	item := func(s string) *ast.ListItem { return &ast.ListItem{Blocks: ast.Blocks{para(s)}} }
	var body []*ast.Row
	for i := 0; i < 80; i++ {
		body = append(body, row("row", "value"))
	}
	numbered := stemBlock("latexmath", `e^{i\pi}+1=0`)
	numbered.ID = "euler"
	d := &ast.Document{Title: txt("Checked"), Attributes: map[string]string{"toc": "", "lang": "en"}, Blocks: ast.Blocks{
		&ast.Section{Level: 1, Title: txt("Maths"), Blocks: ast.Blocks{
			&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "Inline "}, &ast.Stem{Notation: "latexmath", Value: `\sum_{i=1}^n i^2`},
				&ast.Text{Value: ", "}, &ast.Stem{Notation: "asciimath", Value: "sqrt(a^2+b^2)"}, &ast.Text{Value: " and "},
				&ast.Stem{Notation: "latexmath", Value: `\ce{H2O}`}, &ast.Text{Value: "."}}},
			stemBlock("latexmath", `\lim_{n\to\infty}\left(1+\frac1n\right)^n=e`),
			stemBlock("asciimath", "[[a,b],[c,d]] = (a+b)/c"),
			stemBlock("latexmath", `\ce{2H2 + O2 -> 2H2O}`),
			numbered,
		}},
		&ast.Section{Level: 1, Title: txt("Lists"), Blocks: ast.Blocks{
			&ast.List{Variant: "ordered", Items: []*ast.ListItem{item("one"), item("two")}},
			&ast.List{Variant: "description", Items: []*ast.ListItem{{Terms: []ast.Inlines{txt("term")}, Blocks: ast.Blocks{para("def")}}}},
			listing("go", "func main() {}\n"),
		}},
		&ast.Section{Level: 1, Title: txt("Table"), Blocks: ast.Blocks{
			&ast.Table{Header: []*ast.Row{row("H1", "H2")}, Body: body},
		}},
		&ast.Section{Level: 1, Title: txt("Sign-off"), Blocks: ast.Blocks{
			&ast.Macro{
				Name:      "signature",
				Target:    "approver",
				Extension: true,
				BlockMeta: ast.BlockMeta{Attributes: map[string]string{
					"label": "Technical Approver",
					"name":  "Jane Doe",
					"role":  "Lead Architect",
					"date":  "true",
				}},
			},
		}},
	}}
	for flavour, opts := range map[string]map[string]string{
		"3b":  {"pdfa": "3b"},
		"ua1": {"pdfua": "1"},
	} {
		t.Run(flavour, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "x.pdf")
			if err := os.WriteFile(file, renderDoc(t, d, opts, nil), 0o600); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command(prog, "--flavour", flavour, file).CombinedOutput() //nolint:gosec // the program is the one the test is told to use
			if !bytes.Contains(out, []byte(`isCompliant="true"`)) {
				t.Errorf("veraPDF rejects the file:\n%s", firstLines(string(out), 40))
			}
		})
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}
