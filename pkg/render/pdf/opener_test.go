package pdf

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
)

type boxedWord struct {
	page int
	text string
	x, y float64
}

// words lists the words of a PDF with their page and top edge, in points.
func words(t *testing.T, pdf []byte) []boxedWord {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	f := filepath.Join(t.TempDir(), "x.pdf")
	if err := os.WriteFile(f, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "x.html")
	if msg, err := exec.Command("pdftotext", "-bbox", f, dst).CombinedOutput(); err != nil {
		if strings.Contains(string(msg), "xpdfreader") { // the Windows runners have Xpdf, which has no -bbox
			t.Skip("pdftotext is Xpdf: -bbox needs poppler")
		}
		t.Fatalf("pdftotext: %v: %s", err, msg)
	}
	out, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	var ws []boxedWord
	re := regexp.MustCompile(`<word xMin="([0-9.]+)" yMin="([0-9.]+)" xMax="[0-9.]+" yMax="[0-9.]+">([^<]*)</word>`)
	for i, page := range strings.Split(string(out), "<page ")[1:] {
		for _, m := range re.FindAllStringSubmatch(page, -1) {
			x, _ := strconv.ParseFloat(m[1], 64)
			y, _ := strconv.ParseFloat(m[2], 64)
			ws = append(ws, boxedWord{i + 1, m[3], x, y})
		}
	}
	return ws
}

func TestChapterOpener(t *testing.T) {
	src := "= Book\n:doctype: book\n\n[preface]\n== Foreword\n\ntext\n\n== Alpha\n\ntext\n\n== Beta\n\ntext\n"
	doc, _ := parser.Parse(context.Background(), "b.adoc", []byte(src), parser.Options{})
	theme := "pdf:\n  block:\n    heading:\n      chapter:\n        label: \"CHAPTER {n}: {title}\"\n        label-size: 9pt\n        drop: 40mm\n        start: recto\n"
	ws := words(t, renderDoc(t, doc, nil, []byte(theme)))
	var labels []boxedWord
	for _, w := range ws {
		if w.text == "CHAPTER" {
			labels = append(labels, w)
		}
	}
	if len(labels) != 2 {
		t.Fatalf("labels: %v in %v", labels, ws)
	}
	for i, l := range labels {
		if (l.page-1)%2 == 0 { // the title page has no folio: it is not counted
			t.Errorf("chapter %d begins on the left hand page %d", i+1, l.page)
		}
		if l.y < 60/25.4*72 { // top margin 25mm, drop 40mm: the label is at 65mm; undropped it is at 25mm
			t.Errorf("chapter %d label at %.0fpt: not dropped", i+1, l.y)
		}
	}
	for _, bad := range []string{"start: never", "drop: 400mm", "label: \"{nope}\""} {
		if _, err := load([]byte("pdf:\n  block:\n    heading:\n      chapter:\n        " + bad + "\n")); err == nil || !strings.Contains(err.Error(), "chapter") {
			t.Errorf("%q: %v", bad, err)
		}
	}
}
