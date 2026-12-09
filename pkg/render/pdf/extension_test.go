package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestIndexMacroSetsTheEntriesWhereItStands(t *testing.T) {
	p := &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "words "}, &ast.IndexTerm{Terms: []string{"zebra"}, Visible: false}}}
	out := pdftotext(t, renderDoc(t, formulaDoc(nil, p, &ast.Macro{Name: "index", Extension: true}), nil, nil))
	if !strings.Contains(out, "zebra") {
		t.Errorf("the index entries are not set:\n%s", out)
	}
}
