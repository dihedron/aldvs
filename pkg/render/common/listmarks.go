package common

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

// orderedStyles are the numbering styles of an ordered list by depth.
var orderedStyles = []string{"arabic", "loweralpha", "lowerroman", "upperalpha", "upperroman"}

// ListLevel is the depth of a list from its marker: one for "." or "*", two
// for "..", and so on.
func ListLevel(l *ast.List) int {
	if m := l.Marker; m != "" && strings.Trim(m, m[:1]) == "" {
		return len(m)
	}
	return 1
}

// ExplicitStyle is the numbering style the block of an ordered list asks for,
// "" when it asks for none, or for one that does not exist.
func ExplicitStyle(l *ast.List) string {
	switch s := strings.ToLower(l.Style); s {
	case "arabic", "decimal", "loweralpha", "upperalpha", "lowerroman", "upperroman", "lowergreek":
		return s
	}
	return ""
}

// OrderedStyle is the numbering style of an ordered list: the style of its
// block, or the one of its depth.
func OrderedStyle(l *ast.List) string {
	if s := ExplicitStyle(l); s != "" {
		return s
	}
	return orderedStyles[(ListLevel(l)-1)%len(orderedStyles)]
}

// FirstNumber is the number of the first item: start=N, or, for a list that
// counts down, the number of its items.
func FirstNumber(l *ast.List) (first int, step int) {
	first, step = 1, 1
	if v, err := strconv.Atoi(l.Attributes["start"]); err == nil {
		first = v
	}
	for _, o := range l.Options {
		if o == "reversed" {
			step = -1
			if l.Attributes["start"] == "" {
				first = len(l.Items)
			}
		}
	}
	return first, step
}

// Number writes n in a numbering style, followed by a full stop. A number the
// style cannot write (zero or below, or a roman number over 3999) is arabic.
func Number(style string, n int) string {
	var s string
	switch style {
	case "loweralpha":
		s = letters(n, "abcdefghijklmnopqrstuvwxyz")
	case "upperalpha":
		s = letters(n, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	case "lowergreek":
		s = letters(n, "αβγδεζηθικλμνξοπρστυφχψω")
	case "lowerroman":
		s = strings.ToLower(roman(n))
	case "upperroman":
		s = roman(n)
	}
	if s == "" {
		s = strconv.Itoa(n)
	}
	return s + "."
}

// letters writes n as a, b, ..., z, aa, ab, ... in the alphabet; "" when n < 1.
func letters(n int, alphabet string) string {
	a := []rune(alphabet)
	var out []rune
	for ; n > 0; n = (n - 1) / len(a) {
		out = append([]rune{a[(n-1)%len(a)]}, out...)
	}
	return string(out)
}

// roman writes n in upper case roman numerals; "" when n is not in 1..3999.
func roman(n int) string {
	if n < 1 || n > 3999 {
		return ""
	}
	var sb strings.Builder
	for _, d := range []struct {
		v int
		s string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for ; n >= d.v; n -= d.v {
			sb.WriteString(d.s)
		}
	}
	return sb.String()
}
