// Package mathtex turns the TeX of a formula into MathML, which the math
// engine reads (package mathml). The conversion is done by treeblood
// (github.com/wyatt915/treeblood, MIT); this package adds what the renderer
// needs round it: the choice of display or inline style, and one error type.
package mathtex

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/wyatt915/treeblood"
)

// variation drops the variation selectors that treeblood appends to the
// script letters (\mathcal{L} is U+2112 U+FE00): the math font has no glyph
// for a selector, and has the chancery forms already.
var variation = strings.NewReplacer("\uFE00", "", "\uFE01", "")

// annotation is the copy of the TeX source that treeblood puts in the MathML.
// It holds the source as it is, with its & and <, which makes the MathML not
// well-formed for matrices and aligned equations; the engine does not read
// annotations, and the renderer has the source, so it is cut out.
var annotation = regexp.MustCompile(`(?s)<annotation[^>]*>.*?</annotation>`)

// Newcommand reads a macro definition of the form \newcommand{\name}[n]{body}
// (\renewcommand and \providecommand too) and gives the name, without its
// backslash, and the body. The argument count is not read: treeblood counts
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
// to a MathML <math> element, without annotations. display sets
// display="block". macros are the commands the document defines, by name
// without the backslash (see Newcommand). A TeX that treeblood cannot read
// is an error that names the source.
func ToMathML(tex string, display bool, macros map[string]string) (mml string, err error) {
	tex = strings.TrimSpace(tex)
	if tex == "" {
		return "", fmt.Errorf("mathtex: empty formula")
	}
	// treeblood reports most faults as an error, but a panic in its parser
	// on input it did not foresee must not stop a document.
	defer func() {
		if r := recover(); r != nil {
			mml, err = "", fmt.Errorf("mathtex: cannot read %q: %v", tex, r)
		}
	}()
	if display {
		mml, err = treeblood.DisplayStyle(tex, macros)
	} else {
		mml, err = treeblood.InlineStyle(tex, macros)
	}
	if err != nil {
		return "", fmt.Errorf("mathtex: cannot read %q: %w", tex, err)
	}
	return variation.Replace(annotation.ReplaceAllString(mml, "")), nil
}
