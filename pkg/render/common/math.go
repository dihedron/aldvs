package common

import (
	"regexp"
	"sort"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render/pdf/mathtex"
)

var eqrefRx = regexp.MustCompile(`\\eqref\{([^{}]*)\}`)

// MathNotation returns the effective math notation for a formula: explicit if
// non-empty, otherwise "latexmath" when the document's stem attribute asks for
// LaTeX/TeX, else "asciimath".
func MathNotation(explicit string, attrs map[string]string) string {
	if explicit != "" {
		return explicit
	}
	switch attrs["stem"] {
	case "latexmath", "tex", "latex":
		return "latexmath"
	}
	return "asciimath"
}

// TexMacros collects TeX macros defined via document attributes whose names
// start with "tex-macro", in sorted attribute-name order. For any attribute
// whose value is not a valid \newcommand{\name}{definition}, onInvalid is
// called (when non-nil) with the attribute name.
func TexMacros(attrs map[string]string, onInvalid func(attr string)) map[string]string {
	macros := map[string]string{}
	var names []string
	for k := range attrs {
		if strings.HasPrefix(k, "tex-macro") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		if name, body, ok := mathtex.Newcommand(attrs[k]); ok {
			macros[name] = body
		} else if onInvalid != nil {
			onInvalid(k)
		}
	}
	return macros
}

// ExpandEqrefs replaces \eqref{id} in TeX source with \text{<label>} for known
// equation IDs or \text{(?)} when unknown.
func ExpandEqrefs(src string, eqID map[string]string) string {
	return eqrefRx.ReplaceAllStringFunc(src, func(m string) string {
		if label, ok := eqID[eqrefRx.FindStringSubmatch(m)[1]]; ok {
			return `\text{` + label + `}`
		}
		return `\text{(?)}`
	})
}

// HasEquationNumber reports whether a display formula block is numbered:
// either the document sets eqnums to a value other than "none", or the block
// has an explicit ID.
func HasEquationNumber(attrs map[string]string, b *ast.BlockNode) bool {
	if v, ok := attrs["eqnums"]; ok && v != "none" {
		return true
	}
	return b.ID != ""
}
