package html

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/pdf/asciimath"
	"github.com/dihedron/aldvs/pkg/render/pdf/mathtex"
)

func (d *doc) notation(n string) string {
	if n != "" {
		return n
	}
	switch d.attrs["stem"] {
	case "latexmath", "tex", "latex":
		return "latexmath"
	}
	return "asciimath"
}

func (d *doc) texMacros() map[string]string {
	if d.macros != nil {
		return d.macros
	}
	d.macros = map[string]string{}
	var names []string
	for k := range d.attrs {
		if strings.HasPrefix(k, "tex-macro") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	for _, k := range names {
		if name, body, ok := mathtex.Newcommand(d.attrs[k]); ok {
			d.macros[name] = body
		} else {
			d.note(render.SeverityWarning, "html.math", ast.Span{}, "the attribute %s is not a \\newcommand{\\name}{definition}: it is ignored", k)
		}
	}
	return d.macros
}

var eqrefRx = regexp.MustCompile(`\\eqref\{([^{}]*)\}`)

// mathml converts a formula to MathML; an error is a formula aldvs cannot read.
func (d *doc) mathml(notation, src string, display bool) (string, error) {
	var mml string
	var err error
	switch notation {
	case "latexmath":
		mml, err = mathtex.ToMathML(d.eqrefs(src), display, d.texMacros())
	case "asciimath":
		mml, err = asciimath.ToMathML(src, display)
	default:
		return "", fmt.Errorf("the notation %s is not supported yet", notation)
	}
	return squeeze.ReplaceAllString(strings.TrimSpace(mml), "><"), err
}

// squeeze is the white space between two tags of the MathML, which the
// converters indent.
var squeeze = regexp.MustCompile(`>\s+<`)

// eqrefs replaces \eqref{id} in TeX by the number of the equation with that id.
func (d *doc) eqrefs(src string) string {
	return eqrefRx.ReplaceAllStringFunc(src, func(m string) string {
		if n, ok := d.eqID[eqrefRx.FindStringSubmatch(m)[1]]; ok {
			return fmt.Sprintf(`\text{(%d)}`, n)
		}
		return `\text{(?)}`
	})
}

// formula writes a formula in the way the option stem asks: MathML (the
// default, no script), the source in MathJax delimiters, or the source as code.
func (d *doc) formula(notation, src string, display bool, sp ast.Span) string {
	mode := d.req.Options["stem"]
	src = strings.TrimSpace(src)
	if mode == "source" {
		return "<code>" + esc(src) + "</code>"
	}
	if mode == "mathjax" && notation == "latexmath" {
		d.mathJax = true
		if display {
			return `\[` + esc(src) + `\]`
		}
		return `\(` + esc(src) + `\)`
	}
	mml, err := d.mathml(notation, src, display)
	if err != nil {
		d.note(render.SeverityWarning, "html.math", sp, "the formula %q is shown as it was written: %v", src, err)
		return "<code>" + esc(src) + "</code>"
	}
	if mode == "mathjax" {
		d.mathJax = true
	}
	return mml
}

func (d *doc) inlineMath(n *ast.Stem) string {
	return `<span class="stem">` + d.formula(d.notation(n.Notation), n.Value, false, n.Span) + "</span>"
}

func (d *doc) formulaBlock(b *ast.BlockNode) {
	if strings.TrimSpace(b.Lines) == "" {
		return
	}
	n := d.eq[b]
	d.open(b, classes("stemblock", map[bool]string{true: "numbered"}[n > 0]))
	d.title(b)
	d.w(`<div class="content">` + "\n")
	if n > 0 {
		d.w(`<span class="eqno">(` + strconv.Itoa(n) + `)</span>`)
	}
	d.w(d.formula(d.notation(b.Attributes["notation"]), b.Lines, true, b.Span) + "\n</div>\n</div>\n")
}
