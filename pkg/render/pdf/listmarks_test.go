package pdf

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func list(marker, style string, items int) *ast.List {
	l := &ast.List{Marker: marker, Items: make([]*ast.ListItem, items)}
	l.Style = style
	return l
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
