package docx

import (
	"fmt"
	"regexp"
	"sort"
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

// texMacros are the TeX commands the document defines in its attributes
// whose names start with tex-macro.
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
			d.note(render.SeverityWarning, "docx.math", ast.Span{}, "the attribute %s is not a \\newcommand{\\name}{definition}: it is ignored", k)
		}
	}
	return d.macros
}

var eqrefRx = regexp.MustCompile(`\\eqref\{([^{}]*)\}`)

func (d *doc) eqrefs(src string) string {
	return eqrefRx.ReplaceAllStringFunc(src, func(m string) string {
		if n, ok := d.eqID[eqrefRx.FindStringSubmatch(m)[1]]; ok {
			return fmt.Sprintf(`\text{(%d)}`, n)
		}
		return `\text{(?)}`
	})
}

// formula is the Office Math of a formula, from the MathML aldvs makes of it.
func (d *doc) formula(notation, src string, display bool) (string, error) {
	var mml string
	var err error
	switch notation {
	case "latexmath":
		mml, err = mathtex.ToMathML(d.eqrefs(src), display, d.texMacros())
	case "asciimath":
		mml, err = asciimath.ToMathML(src, display)
	default:
		err = fmt.Errorf("the notation %s is not supported yet", notation)
	}
	if err != nil {
		return "", err
	}
	return omml(mml, d.look.maths)
}

func (d *doc) inlineMath(n *ast.Stem) string {
	m, err := d.formula(d.notation(n.Notation), n.Value, false)
	if err != nil {
		d.note(render.SeverityWarning, "docx.math", n.Span, "the formula %q is shown as it was written: %v", n.Value, err)
		return d.text(n.Value, style{mono: true})
	}
	return `<m:oMath>` + m + `</m:oMath>`
}

// formulaBlock is display math: centred, and with its number at the end of the
// line when the formula is numbered.
func (d *doc) formulaBlock(b *ast.BlockNode) {
	src := strings.TrimSpace(b.Lines)
	if src == "" {
		return
	}
	m, err := d.formula(d.notation(b.Attributes["notation"]), src, true)
	if err != nil {
		d.note(render.SeverityWarning, "docx.math", b.Span, "the formula is shown as it was written: %v", err)
		d.code(b.Lines, "", b.Span)
		return
	}
	if n, ok := d.eq[b]; ok {
		w := d.width()
		d.para(pOpts{tabs: `<w:tabs><w:tab w:val="center" w:pos="` + itoa(w/2) + `"/><w:tab w:val="right" w:pos="` + itoa(w) + `"/></w:tabs>`},
			run("", `<w:tab/>`)+`<m:oMath>`+m+`</m:oMath>`+run("", `<w:tab/>`+t("("+itoa(n)+")")))
		return
	}
	d.para(pOpts{}, `<m:oMathPara><m:oMathParaPr><m:jc m:val="center"/></m:oMathParaPr><m:oMath>`+m+`</m:oMath></m:oMathPara>`)
}
