// Package mathtex turns the TeX of a formula into MathML, which the math
// engine reads (package mathml). The converter is aldvs's own
// (.specs/aldvs-texmath.md); this package adds what the renderer needs round
// it: the choice of display or inline style, and one error type.
package mathtex

import (
	"fmt"
	"strings"
)

// Newcommand reads a macro definition of the form \newcommand{\name}[n]{body}
// (\renewcommand and \providecommand too) and gives the name, without its
// backslash, and the body. The argument count is not read: the converter counts
// the #1, #2... of the body.
func Newcommand(def string) (name, body string, ok bool) {
	s := strings.TrimSpace(def)
	for _, c := range []string{`\newcommand`, `\renewcommand`, `\providecommand`} {
		if rest, found := strings.CutPrefix(s, c); found {
			s = strings.TrimPrefix(strings.TrimSpace(rest), "*")
			break
		}
	}
	if s == strings.TrimSpace(def) {
		return "", "", false
	}
	s = strings.TrimSpace(s)
	if name, s, ok = group(s); !ok || !strings.HasPrefix(name, `\`) || len(name) < 2 {
		return "", "", false
	}
	if s = strings.TrimSpace(s); strings.HasPrefix(s, "[") { // the argument count
		end := strings.Index(s, "]")
		if end < 0 {
			return "", "", false
		}
		s = strings.TrimSpace(s[end+1:])
	}
	if body, s, ok = group(s); !ok || strings.TrimSpace(s) != "" {
		return "", "", false
	}
	return name[1:], body, true
}

// group reads {...} at the start of s, with its braces balanced, and gives
// what is inside and what follows.
func group(s string) (inner, rest string, ok bool) {
	if !strings.HasPrefix(s, "{") {
		return "", "", false
	}
	depth := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++ // an escaped brace does not count
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return s[1:i], s[i+1:], true
			}
		}
	}
	return "", "", false
}

// ToMathML converts TeX, the content of a formula without its delimiters,
// to a MathML <math> element. display sets display="block". macros are the
// commands the document defines, by name without the backslash (see
// Newcommand). A command the converter does not know becomes an <merror>
// that names it; a formula past the limits of the threat model is an error.
func ToMathML(tex string, display bool, macros map[string]string) (mml string, err error) {
	tex = strings.TrimSpace(tex)
	if tex == "" {
		return "", fmt.Errorf("mathtex: empty formula")
	}
	// T-5: a panic on input nobody foresaw must not stop a document
	defer func() {
		if r := recover(); r != nil {
			mml, err = "", fmt.Errorf("mathtex: cannot read %q: %v", tex, r)
		}
	}()
	if mml, err = convert(tex, display, macros); err != nil {
		return "", fmt.Errorf("%w (in %q)", err, short(tex))
	}
	return mml, nil
}

// short gives the start of a long formula, for an error message.
func short(tex string) string {
	if r := []rune(tex); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return tex
}
