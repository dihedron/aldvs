package common

import (
	"regexp"
	"strconv"
)

var tagRx = regexp.MustCompile(`\\tag(\*?)\s*\{([^{}]*)\}`)

// EquationLabel gives what stands beside a display formula: its \tag{X} as
// (X), \tag*{X} as X, else, when the formula is numbered, the next number
// of count in parentheses; "" for none. A tagged formula takes no number,
// as in amsmath.
func EquationLabel(src string, numbered bool, count *int) string {
	if m := tagRx.FindStringSubmatch(src); m != nil {
		if m[1] == "*" {
			return m[2]
		}
		return "(" + m[2] + ")"
	}
	if !numbered {
		return ""
	}
	*count++
	return "(" + strconv.Itoa(*count) + ")"
}
