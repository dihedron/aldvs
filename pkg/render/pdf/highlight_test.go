package pdf

import (
	"bytes"
	"fmt"
	"github.com/dihedron/aldvs/pkg/render/common"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func listing(lang, lines string) *ast.BlockNode {
	b := &ast.BlockNode{Name: "listing", Lines: lines}
	if lang != "" {
		b.Attributes = map[string]string{"language": lang}
	}
	return b
}

func colourOps(b []byte) int { return bytes.Count(b, []byte(" rg\n")) + bytes.Count(b, []byte(" rg ")) }

func TestSourceWithALanguageIsColoured(t *testing.T) {
	src := "func main() {\n\treturn 1 // done\n}\n"
	o := map[string]string{"compress": "false"}
	plain := renderDoc(t, &ast.Document{Blocks: ast.Blocks{listing("", src)}}, o, nil)
	hl := renderDoc(t, &ast.Document{Blocks: ast.Blocks{listing("go", src)}}, o, nil)
	if colourOps(hl) <= colourOps(plain)+2 {
		t.Errorf("colour operators: %d with a language, %d without", colourOps(hl), colourOps(plain))
	}
	off := renderDoc(t, &ast.Document{Attributes: map[string]string{"source-highlighter": "none"}, Blocks: ast.Blocks{listing("go", src)}}, o, nil)
	if colourOps(off) != colourOps(plain) {
		t.Errorf("source-highlighter none still colours: %d vs %d", colourOps(off), colourOps(plain))
	}
	text := pdftotext(t, hl)
	if !strings.Contains(text, "func main() {") || !strings.Contains(text, "// done") {
		t.Errorf("the code text changed:\n%s", text)
	}
}

func TestUnknownLanguageAndHugeSourceAreSetPlain(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{listing("nosuchlang", "x = 1"), listing("nosuchlang", "y = 2"), listing("go", strings.Repeat(strings.Repeat("c", 99)+"\n", maxHighlightBytes/100+10))}}
	b, diags := renderDiag(t, d)
	n := 0
	for _, dg := range diags {
		if dg.Code == "pdf.unsupported" && strings.Contains(dg.Message, "nosuchlang") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("unknown language reported %d times, want once", n)
	}
	n = 0
	for _, dg := range diags {
		if dg.Message == common.HighlightLimitMessage {
			n++
		}
	}
	if n != 1 {
		t.Errorf("highlighting limit reported %d times, want once", n)
	}
	if !bytes.HasPrefix(b, []byte("%PDF")) {
		t.Error("no PDF")
	}
}

func TestLongSourceBreaksAcrossPages(t *testing.T) {
	var lines []string
	for i := 0; i < 150; i++ {
		lines = append(lines, fmt.Sprintf("line%03d := %d", i, i))
	}
	d := &ast.Document{Blocks: ast.Blocks{listing("go", strings.Join(lines, "\n"))}}
	b, diags := renderDiag(t, d)
	text := pdftotext(t, b)
	if strings.Count(text, "line") != 150 || strings.Count(text, "\f") < 2 {
		t.Errorf("lines %d, pages %d", strings.Count(text, "line"), strings.Count(text, "\f"))
	}
	for _, dg := range diags {
		if dg.Code == "pdf.overflow" {
			t.Error("overflow")
		}
	}
}

func TestHighlightStyleOfTheThemeIsChecked(t *testing.T) {
	if d, _ := New().CheckTheme(t.Context(), []byte("pdf:\n  block:\n    code:\n      highlight: nope\n")); len(d) != 1 {
		t.Errorf("diagnostics = %v", d)
	}
	if d, _ := New().CheckTheme(t.Context(), []byte("pdf:\n  block:\n    code:\n      highlight: monokai\n")); len(d) != 0 {
		t.Errorf("monokai refused: %v", d)
	}
	if _, err := renderTry(t, &ast.Document{Blocks: ast.Blocks{listing("go", "x := 1")}}, nil, []byte("pdf:\n  block:\n    code:\n      highlight: dracula\n")); err != nil {
		t.Error(err)
	}
}
