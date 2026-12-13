package parser

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestAUD12FreshIDLinearOnDuplicateHeadings(t *testing.T) {
	const n = 5000
	src := strings.Repeat("== A\n\n", n)
	start := time.Now()
	doc, _ := Parse(context.Background(), "t.adoc", []byte(src), Options{MaxBlocks: n * 2})
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Parse took %v on %d duplicate headings, expected linear time", elapsed, n)
	}
	if len(doc.Blocks) != n {
		t.Fatalf("got %d sections, want %d", len(doc.Blocks), n)
	}
	first := doc.Blocks[0].(*ast.Section).ID
	last := doc.Blocks[n-1].(*ast.Section).ID
	if first != "_a" || last != "_a_5000" {
		t.Fatalf("IDs = %q .. %q, want _a .. _a_5000", first, last)
	}
}
