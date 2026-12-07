package pdf

import (
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func TestNumbersInEveryStyle(t *testing.T) {
	for _, c := range []struct {
		style string
		n     int
		want  string
	}{
		{"arabic", 7, "7."}, {"loweralpha", 1, "a."}, {"loweralpha", 26, "z."}, {"loweralpha", 27, "aa."},
		{"upperalpha", 28, "AB."}, {"lowerroman", 4, "iv."}, {"upperroman", 1994, "MCMXCIV."},
		{"lowergreek", 1, "α."}, {"lowergreek", 24, "ω."}, {"lowergreek", 25, "αα."},
		{"upperroman", 4000, "4000."}, {"lowerroman", 0, "0."}, {"loweralpha", -2, "-2."},
	} {
		if got := number(c.style, c.n); got != c.want {
			t.Errorf("number(%s, %d) = %q, want %q", c.style, c.n, got, c.want)
		}
	}
}

func list(marker, style string, items int) *ast.List {
	l := &ast.List{Marker: marker, Items: make([]*ast.ListItem, items)}
	l.Style = style
	return l
}

func TestListsAreNumberedByDepthAndStyle(t *testing.T) {
	for i, want := range []string{"arabic", "loweralpha", "lowerroman", "upperalpha", "upperroman", "arabic"} {
		if got := orderedStyle(list(repeat(".", i+1), "", 1)); got != want {
			t.Errorf("depth %d: %s, want %s", i+1, got, want)
		}
	}
	if got := orderedStyle(list(".", "UpperRoman", 1)); got != "upperroman" {
		t.Errorf("the style of the block: %s", got)
	}
	if got := orderedStyle(list(".", "bogus", 1)); got != "arabic" {
		t.Errorf("an unknown style: %s", got)
	}
}

func repeat(s string, n int) string {
	out := ""
	for range n {
		out += s
	}
	return out
}

func TestStartAndReversed(t *testing.T) {
	l := list(".", "", 3)
	l.Attributes = map[string]string{"start": "5"}
	if f, s := firstNumber(l); f != 5 || s != 1 {
		t.Errorf("start: %d %d", f, s)
	}
	l = list(".", "", 3)
	l.Options = []string{"reversed"}
	if f, s := firstNumber(l); f != 3 || s != -1 {
		t.Errorf("reversed: %d %d", f, s)
	}
}

func TestBulletsByDepthAndStyle(t *testing.T) {
	for _, c := range []struct{ marker, style, want string }{
		{"*", "", "•"}, {"**", "", "◦"}, {"***", "", "▪"}, {"*****", "", "▪"},
		{"*", "square", "▪"}, {"*", "circle", "◦"}, {"**", "disc", "•"}, {"*", "no-bullet", ""},
	} {
		if got := bullet(list(c.marker, c.style, 1)); got != c.want {
			t.Errorf("bullet(%q, %q) = %q, want %q", c.marker, c.style, got, c.want)
		}
	}
}

func TestPDFListNumbering(t *testing.T) {
	if pdfListNumbering("lowergreek") != "Ordered" || pdfListNumbering("upperroman") != "UpperRoman" || pdfListNumbering("arabic") != "Decimal" {
		t.Error("the structure tree names")
	}
}
