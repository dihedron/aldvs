package render

import (
	"slices"
	"testing"
	"unicode/utf8"
)

func TestSVGWrap(t *testing.T) {
	fit := func(s string) bool { return utf8.RuneCountInString(s) <= 6 }
	for in, want := range map[string][]string{
		"aa bb cc":  {"aa bb", "cc"},
		"abcdefghi": {"abcdef", "ghi"},
		"a   b":     {"a b"},
		"":          nil,
	} {
		if got := svgWrap(in, fit); !slices.Equal(got, want) {
			t.Errorf("svgWrap(%q) = %q, want %q", in, got, want)
		}
	}
	// Nothing fits: a character a line.
	if got := svgWrap("ab", func(string) bool { return false }); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("svgWrap = %q", got)
	}
}
