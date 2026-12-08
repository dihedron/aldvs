package pdf

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func chapters(n int, attrs map[string]string) *ast.Document {
	d := &ast.Document{Title: txt("Book"), Attributes: attrs}
	for i := 1; i <= n; i++ {
		sec := &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Title: txt(fmt.Sprintf("Chapter %d", i))}}
		sub := &ast.Section{Level: 2, BlockMeta: ast.BlockMeta{Title: txt(fmt.Sprintf("Part %d", i))}}
		deep := &ast.Section{Level: 3, BlockMeta: ast.BlockMeta{Title: txt(fmt.Sprintf("Detail %d", i))}, Blocks: ast.Blocks{para("deep")}}
		for k := 0; k < 25; k++ {
			sec.Blocks = append(sec.Blocks, para(strings.Repeat("running text ", 40)))
		}
		sub.Blocks = ast.Blocks{para("sub"), deep}
		sec.Blocks = append(sec.Blocks, sub)
		d.Blocks = append(d.Blocks, sec)
	}
	return d
}

var tocLine = regexp.MustCompile(`(?m)^\s*(Chapter \d+|Part \d+|Detail \d+)[ .]*\. ?(\d+)\s*$`)

func TestTheContentsNameThePagesWhereSectionsBegin(t *testing.T) {
	skipOnXpdf(t)
	text := pdftotext(t, renderDoc(t, chapters(8, map[string]string{"toc": ""}), nil, nil))
	pages := strings.Split(text, "\f")
	entries := tocLine.FindAllStringSubmatch(text, -1)
	if len(entries) != 16 { // chapters and parts, not the third level
		t.Fatalf("entries = %d:\n%s", len(entries), pages[0])
	}
	for _, e := range entries {
		n, _ := strconv.Atoi(e[2])
		if n < 1 || n > len(pages) {
			t.Fatalf("%s: page %d", e[1], n)
		}
		// the heading stands alone on a line of its page, after the contents
		heading := regexp.MustCompile(`(?m)^` + e[1] + `\s*$`)
		if !heading.MatchString(pages[n-1]) {
			t.Errorf("%s is not on page %d", e[1], n)
		}
	}
	if !strings.Contains(text, "Table of Contents") {
		t.Error("no title for the contents")
	}
}

func TestTheContentsDepthTitleAndPlacement(t *testing.T) {
	skipOnXpdf(t)
	deep := pdftotext(t, renderDoc(t, chapters(2, map[string]string{"toc": "", "toclevels": "3", "toc-title": "Contents"}), nil, nil))
	if !strings.Contains(deep, "Contents") || len(tocLine.FindAllString(deep, -1)) != 6 {
		t.Errorf("toclevels 3:\n%s", deep)
	}
	shallow := pdftotext(t, renderDoc(t, chapters(2, map[string]string{"toc": "", "toclevels": "bogus"}), nil, nil))
	if len(tocLine.FindAllString(shallow, -1)) != 4 {
		t.Errorf("default levels:\n%s", shallow)
	}
	// placement macro: no contents until the macro, none without the macro
	d := chapters(2, map[string]string{"toc": "", "toc-placement": "macro"})
	if got := pdftotext(t, renderDoc(t, d, nil, nil)); strings.Contains(got, "Table of Contents") {
		t.Error("contents set without the macro")
	}
	d.Blocks = append(ast.Blocks{&ast.Macro{Name: "toc"}}, d.Blocks...)
	if got := pdftotext(t, renderDoc(t, d, nil, nil)); !strings.Contains(got, "Table of Contents") {
		t.Error("the toc macro set nothing")
	}
	// the macro without the attribute sets nothing
	d.Attributes = nil
	if got := pdftotext(t, renderDoc(t, d, nil, nil)); strings.Contains(got, "Table of Contents") {
		t.Error("the toc macro worked without toc")
	}
}

func TestTheContentsOfADocumentWithoutSectionsIsJustATitle(t *testing.T) {
	if _, err := renderTry(t, &ast.Document{Attributes: map[string]string{"toc": ""}, Blocks: ast.Blocks{para("x")}}, nil); err != nil {
		t.Error(err)
	}
}

func TestOutputWithContentsIsReproducible(t *testing.T) {
	o := map[string]string{"creation-date": "2024-01-02T03:04:05Z"}
	a := renderDoc(t, chapters(6, map[string]string{"toc": ""}), o, nil)
	b := renderDoc(t, chapters(6, map[string]string{"toc": ""}), o, nil)
	if string(a) != string(b) {
		t.Error("two runs differ")
	}
}

// skipOnXpdf skips a test that reads the layout of the text with pdftotext
// when that is Xpdf's pdftotext, as on some Windows machines, and not
// Poppler's: Xpdf 4.06 leaves out the page numbers of the lines past the
// sixth chapter of the contents (-layout), which Poppler keeps.
func skipOnXpdf(t *testing.T) {
	t.Helper()
	if out, err := exec.Command("pdftotext", "-v").CombinedOutput(); err == nil && strings.Contains(string(out), "xpdfreader") {
		t.Skip("this pdftotext is Xpdf's and lays the contents out differently from Poppler's")
	}
}

func TestProbeKeepPDF(t *testing.T) {
	_ = os.MkdirAll("probe-out", 0o755)
	_ = os.WriteFile("probe-out/ch8.pdf", renderDoc(t, chapters(8, map[string]string{"toc": ""}), nil, nil), 0o600)
	_ = os.WriteFile("probe-out/ch2.pdf", renderDoc(t, chapters(2, map[string]string{"toc": ""}), nil, nil), 0o600)
	v, _ := exec.Command("pdftotext", "-v").CombinedOutput()
	t.Logf("VERSION %s", v)
}
