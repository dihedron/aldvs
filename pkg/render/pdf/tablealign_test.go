package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func narrowTable(attrs map[string]string) *ast.Table {
	attrs["width"] = "40%"
	return &ast.Table{
		BlockMeta: ast.BlockMeta{Attributes: attrs},
		Columns:   []ast.Column{{Width: 1}, {Width: 1}},
		Body:      []*ast.Row{row("CELLX", "CELLY")},
	}
}

// indentOf is the number of spaces before the first word of the line of the
// text that holds marker, as pdftotext -layout sets it.
func indentOf(text, marker string) int {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, marker) {
			return len(l) - len(strings.TrimLeft(l, " "))
		}
	}
	return -1
}

func TestANarrowTableCanBeCenteredOrAtTheRight(t *testing.T) {
	at := func(attrs map[string]string, theme string) int {
		// a line at the left edge gives pdftotext a margin to count from
		out := pdftotext(t, renderDoc(t, &ast.Document{Blocks: ast.Blocks{para("REFERENCE"), narrowTable(attrs)}}, nil, []byte(theme)))
		return indentOf(out, "CELLX") - indentOf(out, "REFERENCE")
	}
	left, mid, right := at(map[string]string{}, ""), at(map[string]string{"align": "center"}, ""), at(map[string]string{"align": "right"}, "")
	if left < 0 || left >= mid || mid >= right {
		t.Errorf("indents: left %d, center %d, right %d", left, mid, right)
	}
	// the theme sets the default, the table its own
	if got := at(map[string]string{}, "pdf:\n  block:\n    table:\n      align: center\n"); got != mid {
		t.Errorf("a theme with align: center puts the table at %d, want %d", got, mid)
	}
	if got := at(map[string]string{"align": "left"}, "pdf:\n  block:\n    table:\n      align: center\n"); got != left {
		t.Errorf("align=left over a centered theme: %d, want %d", got, left)
	}
}

func TestATableCanFloatAndTheTextRunsRoundIt(t *testing.T) {
	text := strings.Repeat("Words of the paragraph that runs beside the floating table and goes on. ", 12)
	doc := func(attrs map[string]string) *ast.Document {
		return &ast.Document{Blocks: ast.Blocks{narrowTable(attrs), para(text)}}
	}
	// the cell and the first words of the paragraph are on the same line
	out := pdftotext(t, renderDoc(t, doc(map[string]string{"float": "left"}), nil, nil))
	if line := lineWith(out, "CELLX"); !strings.Contains(line, "Words") {
		t.Errorf("the text does not run beside the table: %q", line)
	}
	out = pdftotext(t, renderDoc(t, doc(map[string]string{"float": "right"}), nil, nil))
	if line := lineWith(out, "CELLX"); !strings.Contains(line, "Words") || strings.Index(line, "Words") > strings.Index(line, "CELLX") {
		t.Errorf("a right float: %q", line)
	}
	// a table that is too wide stays where it is, with a warning
	wide := narrowTable(map[string]string{"float": "left"})
	wide.Attributes["width"] = "100%"
	_, diags := renderDiag(t, &ast.Document{Blocks: ast.Blocks{wide, para(text)}})
	n := 0
	for _, d := range diags {
		if d.Code == "pdf.table" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d warnings for a table too wide to float: %v", n, diags)
	}
}

func lineWith(text, marker string) string {
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, marker) {
			return l
		}
	}
	return ""
}
