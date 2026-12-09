package pdf

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func biggestFont(pdf []byte) float64 {
	big := 0.0
	for _, m := range regexp.MustCompile(`([0-9.]+) Tf`).FindAllSubmatch(pdf, -1) {
		if v, _ := strconv.ParseFloat(string(m[1]), 64); v > big {
			big = v
		}
	}
	return big
}

func TestADropCapIsABigFirstLetter(t *testing.T) {
	words := "Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. "
	build := func(roles ...string) *ast.Document {
		p := para(words + words + words)
		p.Roles = roles
		return &ast.Document{Blocks: ast.Blocks{p}}
	}
	opts := map[string]string{"compress": "false"}
	plain := renderDoc(t, build(), opts, nil)
	cap := renderDoc(t, build("dropcap"), opts, nil)
	if biggestFont(cap) < 2*biggestFont(plain) {
		t.Errorf("the first letter is not big: %.1f against %.1f", biggestFont(cap), biggestFont(plain))
	}
	// not a letter: the paragraph is left as it is
	q := para("“" + words)
	q.Roles = []string{"dropcap"}
	if got := renderDoc(t, &ast.Document{Blocks: ast.Blocks{q}}, opts, nil); biggestFont(got) > biggestFont(plain)+1 {
		t.Error("a paragraph that does not start with a letter got a drop cap")
	}
}
