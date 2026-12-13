package html

import (
	"sync"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestAUD08ConcurrentRenderSharedAST(t *testing.T) {
	doc := adoc(t, "= T\n:sectnums:\n:xrefstyle: short\n\n== One\n\nSee <<two>>.\n\n[[two]]\n== Two\n\nText.\n")
	orig := ast.PlainText(doc.Blocks[0].(*ast.Section).Blocks[0].(*ast.Paragraph).Content)

	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			files, _ := run(t, doc, nil, "")
			if files["document.html"] == "" {
				t.Error("empty html output")
			}
		}()
	}
	wg.Wait()

	after := ast.PlainText(doc.Blocks[0].(*ast.Section).Blocks[0].(*ast.Paragraph).Content)
	if after != orig {
		t.Fatalf("caller AST mutated by Render: %q -> %q", orig, after)
	}
}
