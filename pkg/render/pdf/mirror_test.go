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

// firstWordX returns the left edge of the first word of each page, in points.
func firstWordX(t *testing.T, pdf []byte) []float64 {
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
	var xs []float64
	for _, page := range strings.Split(string(out), "<page ")[1:] {
		m := regexp.MustCompile(`<word xMin="([0-9.]+)"`).FindStringSubmatch(page)
		x, _ := strconv.ParseFloat(m[1], 64)
		xs = append(xs, x)
	}
	return xs
}

func TestMirroredMarginsFollowThePageSide(t *testing.T) {
	doc, _ := parser.Parse(context.Background(), "m.adoc", []byte("= T\n\nword\n\n<<<\n\nword\n\n<<<\n\nword\n"), parser.Options{})
	xs := firstWordX(t, renderDoc(t, doc, nil, []byte("pdf:\n  page:\n    margin:\n      inner: 30mm\n      outer: 10mm\n")))
	if len(xs) != 3 {
		t.Fatalf("pages: %v", xs)
	}
	inner, outer := 30/25.4*72, 10/25.4*72
	for i, want := range []float64{inner, outer, inner} {
		if d := xs[i] - want; d < -1 || d > 1 {
			t.Errorf("page %d starts at %.1f, want %.1f", i+1, xs[i], want)
		}
	}
	for _, bad := range []string{"inner: 30mm\n", "inner: 100mm\n      outer: 100mm\n"} {
		_, err := renderTry(t, doc, nil, []byte("pdf:\n  page:\n    margin:\n      "+bad))
		if err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
