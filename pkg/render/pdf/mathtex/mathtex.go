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

// ToMathML converts TeX, the content of a formula without its delimiters,
// to a MathML <math> element, without annotations. display sets
// display="block". A TeX that treeblood cannot read is an error that names
// the source.
func ToMathML(tex string, display bool) (mml string, err error) {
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
		mml, err = treeblood.DisplayStyle(tex, nil)
	} else {
		mml, err = treeblood.InlineStyle(tex, nil)
	}
	if err != nil {
		return "", fmt.Errorf("mathtex: cannot read %q: %w", tex, err)
	}
	return variation.Replace(annotation.ReplaceAllString(mml, "")), nil
}
