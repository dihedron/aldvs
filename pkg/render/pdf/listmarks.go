package pdf

import (
	"strconv"
	"strings"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

// orderedStyles are the numbering styles of an ordered list by depth.
var orderedStyles = []string{"arabic", "loweralpha", "lowerroman", "upperalpha", "upperroman"}

// bullets are the markers of an unordered list by depth.
var bullets = []string{"•", "◦", "▪"}

// listLevel is the depth of a list from its marker: one for "." or "*", two
// for "..", and so on.
func listLevel(l *ast.List) int {
	if m := l.Marker; m != "" && strings.Trim(m, m[:1]) == "" {
		return len(m)
	}
	return 1
}

// orderedStyle is the numbering style of an ordered list: the style of its
// block, or the one of its depth.
func orderedStyle(l *ast.List) string {
	switch s := strings.ToLower(l.Style); s {
	case "arabic", "decimal", "loweralpha", "upperalpha", "lowerroman", "upperroman", "lowergreek":
		return s
	}
	return orderedStyles[(listLevel(l)-1)%len(orderedStyles)]
}

// pdfListNumbering is the ListNumbering value of the structure tree for a
// numbering style; Greek has none of its own.
func pdfListNumbering(style string) string {
	switch style {
	case "arabic", "decimal":
		return "Decimal"
	case "loweralpha":
		return "LowerAlpha"
	case "upperalpha":
		return "UpperAlpha"
	case "lowerroman":
		return "LowerRoman"
	case "upperroman":
		return "UpperRoman"
	}
	return "Ordered"
}

// firstNumber is the number of the first item: start=N, or, for a list that
// counts down, the number of its items.
func firstNumber(l *ast.List) (first int, step int) {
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

// bullet is the marker of an item of an unordered list.
func bullet(l *ast.List) string {
	switch strings.ToLower(l.Style) {
	case "disc":
		return bullets[0]
	case "circle":
		return bullets[1]
	case "square":
		return bullets[2]
	case "no-bullet", "none":
		return ""
	}
	return bullets[min(listLevel(l), len(bullets))-1]
}

// number writes n in a numbering style, followed by a full stop. A number the
// style cannot write (zero or below, or a roman number over 3999) is arabic.
func number(style string, n int) string {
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
