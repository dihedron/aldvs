package mathtex

import (
	"strings"
	"testing"
)

func TestAUD05SingleStepSubstituteBounded(t *testing.T) {
	// 400 copies of #1 applied to a 400-token arg = 160,000 tokens > maxExpanded (100,000).
	// Verify substitute aborts without allocating all 160,000 tokens.
	body := make([]token, 0, 800)
	for range 400 {
		body = append(body, token{kind: tParam}, token{kind: tChar, s: "1"})
	}
	arg := make([]token, 400)
	for i := range arg {
		arg[i] = token{kind: tChar, s: "x"}
	}
	// End-to-end convert test with single-step amplification past maxExpanded.
	src := `\def\a#1{` + strings.Repeat("#1", 400) + `}\a{` + strings.Repeat("x", 400) + `}`
	if _, err := convert(src, false, nil); err == nil {
		t.Fatal("expected expansion error")
	}
	if _, ok := substitute(body, [][]token{arg}, maxExpanded); ok {
		t.Fatal("substitute did not abort when exceeding limit")
	}
}
