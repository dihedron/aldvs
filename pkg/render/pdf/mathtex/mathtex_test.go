package mathtex

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	pdf "github.com/dihedron/aldvs/pkg/pdf"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/font"
	"github.com/dihedron/aldvs/pkg/typeset/frontend/math/mathml"
)

// corpus is the set of formulas M2 has to lay out: each one is converted to
// MathML and set by the engine in the embedded font, with no error.
var corpus = []struct{ name, tex string }{
	{"quadratic", `x=\frac{-b\pm\sqrt{b^2-4ac}}{2a}`},
	{"integral", `\int_0^\infty e^{-x^2}\,dx=\frac{\sqrt\pi}{2}`},
	{"sum", `\sum_{i=1}^{n} i=\frac{n(n+1)}{2}`},
	{"product-limits", `\prod_{k=1}^{n}\left(1+\frac1k\right)`},
	{"matrix", `\begin{pmatrix}a&b\\c&d\end{pmatrix}`},
	{"bmatrix", `\begin{bmatrix}1&0\\0&1\end{bmatrix}`},
	{"cases", `f(x)=\begin{cases}1&x>0\\0&\text{otherwise}\end{cases}`},
	{"aligned", `\begin{aligned}a&=b+c\\&=d\end{aligned}`},
	{"accents", `\hat{x}+\vec{v}+\bar{y}+\tilde{z}`},
	{"greek", `\alpha\beta\gamma\Gamma\Omega\varepsilon`},
	{"text", `n\text{ is even}`},
	{"limit", `\lim_{x\to 0}\frac{\sin x}{x}=1`},
	{"binom", `\binom{n}{k}=\frac{n!}{k!(n-k)!}`},
	{"scripts", `x_i^2+y_{j}^{k}`},
	{"fences", `\left\{\frac{a}{b}\right\}`},
	{"boxed", `\boxed{E=mc^2}`},
	{"braces", `\overbrace{a+b}^{n}+\underbrace{c}_{m}`},
	{"script letters", `\mathcal{L}+\mathfrak{g}`},
	{"chem water", `\ce{H2O}`},
	{"chem reaction", `\ce{2H2 + O2 -> 2H2O}`},
	{"chem equilibrium", `\ce{CO2 + C <=> 2CO}`},
	{"chem ion", `\ce{SO4^2-}`},
	{"chem hydrate", `\ce{CuSO4*5H2O}`},
	{"chem isotope", `\ce{^{227}_{90}Th+}`},
	{"chem arrow text", `\ce{A ->[\text{cat}] B}`},
	{"ampersand-text", `\text{x \& y}`},
}

func loadFont(t *testing.T) *font.Font {
	t.Helper()
	pw := pdf.NewPDFWriter(io.Discard)
	face, err := pw.LoadFace(filepath.Join("..", "..", "..", "typeset", "frontend", "math", "mathfont", "latinmodern-math.otf"), 0)
	if err != nil {
		t.Fatal(err)
	}
	return font.NewFont(face, bag.MustSP("10pt"))
}

func TestCorpusLaysOut(t *testing.T) {
	fnt := loadFont(t)
	for _, c := range corpus {
		for _, display := range []bool{true, false} {
			mml, err := ToMathML(c.tex, display, nil)
			if err != nil {
				t.Errorf("%s: %v", c.name, err)
				continue
			}
			hl, err := mathml.Render([]byte(mml), fnt)
			if err != nil {
				t.Errorf("%s (display %v): %v", c.name, display, err)
				continue
			}
			if hl.Width <= 0 || hl.Height+hl.Depth <= 0 {
				t.Errorf("%s (display %v): empty box %v x %v", c.name, display, hl.Width, hl.Height+hl.Depth)
			}
		}
	}
}

func TestDisplayFlag(t *testing.T) {
	d, err := ToMathML(`x`, true, nil)
	if err != nil || !strings.Contains(d, `display="block"`) {
		t.Errorf("display: %v %s", err, d)
	}
	i, err := ToMathML(`x`, false, nil)
	if err != nil || strings.Contains(i, `display="block"`) {
		t.Errorf("inline: %v %s", err, i)
	}
}

func TestErrors(t *testing.T) {
	if _, err := ToMathML("  ", false, nil); err == nil {
		t.Error("an empty formula was accepted")
	}
	for _, bad := range []string{`\frac{1}{`, `\begin{pmatrix}a`, `\notacommand{x}`} {
		if mml, err := ToMathML(bad, false, nil); err == nil {
			t.Logf("%q accepted with an <merror> (%d bytes)", bad, len(mml))
		} else if !strings.Contains(err.Error(), "mathtex:") {
			t.Errorf("%q: error %v does not come from mathtex", bad, err)
		}
	}
}

func TestChemistryKeepsTheCoefficientAfterAStar(t *testing.T) {
	mml, err := ToMathML(`\ce{CuSO4*5H2O}`, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mml, "<mn>5</mn>") {
		t.Errorf("the 5 of 5H2O is lost: %s", mml)
	}
}

func TestNewcommandReadsAMacroDefinition(t *testing.T) {
	for _, c := range []struct {
		def, name, body string
		ok              bool
	}{
		{`\newcommand{\R}{\mathbb{R}}`, "R", `\mathbb{R}`, true},
		{`\renewcommand*{\abs}[1]{\left|#1\right|}`, "abs", `\left|#1\right|`, true},
		{` \providecommand{\x}{a\{b} `, "x", `a\{b`, true},
		{`\newcommand{\R}`, "", "", false},
		{`\newcommand{R}{x}`, "", "", false},
		{`\newcommand{\R}{x} trailing`, "", "", false},
		{`\def\R{x}`, "", "", false},
	} {
		name, body, ok := Newcommand(c.def)
		if name != c.name || body != c.body || ok != c.ok {
			t.Errorf("%q: got %q %q %v, want %q %q %v", c.def, name, body, ok, c.name, c.body, c.ok)
		}
	}
}

func TestToMathMLExpandsTheMacrosOfTheDocument(t *testing.T) {
	mml, err := ToMathML(`\R + \abs{x}`, false, map[string]string{"R": `\mathbb{R}`, "abs": `\left|#1\right|`})
	if err != nil || !strings.Contains(mml, "ℝ") || strings.Contains(mml, `\R`) {
		t.Errorf("macros not expanded: %v\n%s", err, mml)
	}
}

// The scripts before an element in \ce are its prescripts, right aligned by
// the renderer.
func TestChemPrescripts(t *testing.T) {
	m, err := ToMathML(`\ce{^{227}_{90}Th}`, false, nil)
	if err != nil || !strings.Contains(m, `<mmultiscripts><mi mathvariant="normal">Th</mi><mprescripts`) {
		t.Errorf("got %s %v", m, err)
	}
}
