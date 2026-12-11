package docx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
)

// xsdCheck is tools/xsdcheck/check.py: the Word parts against the ECMA-376
// Transitional schema. It needs python3 with lxml; where they are missing the
// check is skipped (CI installs lxml, so it runs there).
func xsdCheck(t *testing.T, dir string) (string, error) {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3: the schema check is skipped")
	}
	if err := exec.Command(py, "-c", "import lxml").Run(); err != nil {
		t.Skip("no lxml for python3: the schema check is skipped")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "..", "tools", "xsdcheck", "check.py"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(py, script, dir).CombinedOutput()
	return string(out), err
}

// writeParts puts the parts of a package in a directory.
func writeParts(t *testing.T, p map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range p {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestShowcasesAreValidAgainstTheSchema: Word refuses a part that the schema
// refuses, and says only that the file cannot be opened.
func TestShowcasesAreValidAgainstTheSchema(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "testdata", "example")
	for _, name := range []string{"book.adoc", "article.adoc", "article-rtl.adoc"} {
		t.Run(name, func(t *testing.T) {
			p := showcaseParts(t, dir, name)
			if out, err := xsdCheck(t, writeParts(t, p)); err != nil {
				t.Errorf("not valid against wml.xsd:\n%s", out)
			}
		})
	}
}

// TestSchemaCheckRefusesWhatWordRefuses keeps the check honest: it must fail
// on the nested m:e that Word did not open.
func TestSchemaCheckRefusesWhatWordRefuses(t *testing.T) {
	p := showcaseParts(t, filepath.Join("..", "..", "..", "testdata", "example"), "article.adoc")
	doc := p["word/document.xml"]
	if !strings.Contains(doc, "<w:body>") {
		t.Fatal("no body")
	}
	p["word/document.xml"] = strings.Replace(doc, "<w:body>", "<w:body><w:notAWordElement/>", 1)
	out, err := xsdCheck(t, writeParts(t, p))
	if err == nil || !strings.Contains(out, "notAWordElement") {
		t.Errorf("an element that is not in the schema was accepted: %v\n%s", err, out)
	}
}

// showcaseParts converts a showcase of testdata/example and returns the parts
// of the package.
func showcaseParts(t *testing.T, dir, name string) map[string]string {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Skip("no showcases here")
	}
	defer func() { _ = root.Close() }()
	src, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := parser.Parse(context.Background(), name, src, parser.Options{Root: root})
	resolve.Document(doc)
	p, _ := convert(t, doc, nil, dir)
	return p
}
