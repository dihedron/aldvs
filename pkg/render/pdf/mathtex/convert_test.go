package mathtex

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

// wellFormed says whether s reads as XML from start to end.
func wellFormed(s string) error {
	dec := xml.NewDecoder(strings.NewReader(s))
	dec.Entity = xml.HTMLEntity
	for {
		if _, err := dec.Token(); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

func TestTheLimitsOfTheThreatModel(t *testing.T) {
	for _, c := range []struct {
		name, tex string
		macros    map[string]string
		fails     bool
		has       string
	}{
		{"T-1 input", strings.Repeat("x", maxInput+1), nil, true, ""},
		{"T-2 depth", strings.Repeat("{", 200) + "x" + strings.Repeat("}", 200), nil, false, "<merror>"},
		{"T-2 depth of fractions", strings.Repeat(`\frac{`, 200) + "x" + strings.Repeat("}{y}", 200), nil, false, "<merror>"},
		{"T-3 recursion", `\a`, map[string]string{"a": `\a\a`}, true, ""},
		{"T-3 def recursion", `\def\a{\a x}\a`, nil, true, ""},
		{"T-3 growth", `\b`, map[string]string{"b": strings.Repeat("x", 60_000) + `\b`}, true, ""},
		{"T-4 output", `\c\c\c\c\c\c\c\c\c\c\c\c\c\c\c\c\c\c\c\c`, map[string]string{"c": strings.Repeat(`\vphantom x`, 2000)}, true, ""},
		{"T-6 escaping", `\text{<b>&"}`, nil, false, "&lt;b&gt;&amp;&quot;"},
		{"T-7 colour", `\color{red;evil}x`, nil, false, "<mi>x</mi>"},
		{"T-7 length", `\hspace{1e9pt}x`, nil, false, "<mi>x</mi>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			mml, err := convert(c.tex, false, c.macros)
			if c.fails {
				if err == nil {
					t.Fatalf("no error, %d bytes", len(mml))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if werr := wellFormed(mml); werr != nil {
				t.Fatalf("not well-formed: %v", werr)
			}
			if !strings.Contains(mml, c.has) {
				t.Errorf("no %q in %s", c.has, short(mml))
			}
			if strings.Contains(mml, "evil") || strings.Contains(mml, "1e9") {
				t.Errorf("an unchecked value reached the MathML: %s", mml)
			}
		})
	}
}

func TestConvert(t *testing.T) {
	for _, c := range []struct{ tex, want string }{
		{`\frac12`, `<mfrac><mn>1</mn><mn>2</mn></mfrac>`},
		{`\lim\limits_{n} a`, `movablelimits="false"`},
		{`\liminf x`, `>lim inf</mi>`},
		{`\overline{AB}`, `<menclose notation="top">`},
		{`\underline{x}`, `<menclose notation="bottom"><mi>x</mi></menclose>`},
		{`a \triangleleft b`, `<mo>◁</mo>`},
		{`\notacommand{x}`, `<merror><mtext>\notacommand</mtext></merror>`},
		{`\newcommand{\sq}[1]{#1^2}\sq{y}`, `<msup><mi>y</mi><mn>2</mn></msup>`},
		{`\newcommand{\pair}[2][0]{(#1,#2)}\pair{b}`, `<mn>0</mn><mo>,</mo><mi>b</mi>`},
		{`\mathbf{\Gamma}`, `<mi>𝚪</mi>`},
		{`\mathbb{R}`, `<mi>ℝ</mi>`},
		{`\color{#f00}x`, `mathcolor="#f00"`},
		{`\textcolor{blue}{x}`, `mathcolor="blue"`},
		{`a \kern2pt b`, `<mspace width="`},
		{`\begin{array}{l|r} a & b \\ \hline c & d \end{array}`, `columnlines="solid"`},
		{`\begin{foo} x \end{foo}`, `<merror><mtext>\begin{foo}</mtext></merror>`},
		{`\char"41`, `<mi>A</mi>`},
		{`\unicode{x3b1}`, `<mi>α</mi>`},
		{`x}y`, `<mi>y</mi>`}, // a stray } is read past
		{`\ce{H2O}`, `<msub><mi mathvariant="normal">H</mi><mn>2</mn></msub><mi mathvariant="normal">O</mi>`},
		{`\ce{SO4^2-}`, `<msubsup><mi mathvariant="normal">O</mi><mn>4</mn><mrow><mn>2</mn><mo>−</mo></mrow></msubsup>`},
		{`\ce{A ->[\Delta][x] B}`, `<munderover>`},
		{`\ce{1/2 O2}`, `<mfrac><mn>1</mn><mn>2</mn></mfrac>`},
		{`\ce{CH3-CH2-OH}`, `<mo lspace="0" rspace="0">−</mo>`},
		{`\ce{HC#CH}`, `≡`},
		{`\ce{Zn(OH)2 v}`, `<mo>↓</mo>`},
		{`\ce{CO2 ^}`, `<mo>↑</mo>`},
		{`\ce{^{14}C}`, `<mmultiscripts><mi mathvariant="normal">C</mi><mprescripts></mprescripts><none></none><mn>14</mn></mmultiscripts>`},
		{`\ce{_{6}C}`, `<mmultiscripts><mi mathvariant="normal">C</mi><mprescripts></mprescripts><mn>6</mn><none></none></mmultiscripts>`},
		{`\ce{NaCl $x$}`, `<mi>x</mi>`},
		{`\pu{123 kJ/mol}`, `<mi mathvariant="normal">kJ</mi><mo>/</mo>`},
		{`\pu{8.314 J K-1 mol-1}`, `<msup><mi mathvariant="normal">K</mi><mn>−1</mn></msup>`},
	} {
		mml, err := convert(c.tex, false, nil)
		if err != nil {
			t.Errorf("%s: %v", c.tex, err)
			continue
		}
		if !strings.Contains(mml, c.want) {
			t.Errorf("%s: no %s in\n%s", c.tex, c.want, mml)
		}
		if werr := wellFormed(mml); werr != nil {
			t.Errorf("%s: not well-formed: %v", c.tex, werr)
		}
	}
}

func TestAnUnclosedGroupOrEnvironmentIsAnError(t *testing.T) {
	for _, tex := range []string{`\frac{1}{`, `\begin{pmatrix}a`, `\begin{a}\begin{b}\end{b}`} {
		if mml, err := convert(tex, false, nil); err == nil {
			t.Errorf("%q accepted: %s", tex, mml)
		}
	}
	for _, tex := range []string{`x}`, `\{`, `\begin{a}x\end{a}`} {
		if _, err := convert(tex, false, nil); err != nil {
			t.Errorf("%q: %v", tex, err)
		}
	}
}

func TestToMathMLNamesTheFormulaInItsErrors(t *testing.T) {
	_, err := ToMathML(strings.Repeat("y", maxInput+1), false, nil)
	if err == nil || !strings.Contains(err.Error(), "yyy…") {
		t.Errorf("error %v", err)
	}
}

// FuzzToMathML: no input stops the converter or makes MathML that is not
// well-formed (T-5, T-6).
func FuzzToMathML(f *testing.F) {
	for _, tex := range readCorpus(f) {
		f.Add(tex)
	}
	f.Fuzz(func(t *testing.T, tex string) {
		mml, err := ToMathML(tex, false, harnessMacros)
		if err != nil {
			if strings.Contains(err.Error(), "cannot read") {
				t.Fatalf("panic: %v", err)
			}
			return
		}
		if werr := wellFormed(mml); werr != nil {
			t.Fatalf("%q: not well-formed: %v\n%s", tex, werr, mml)
		}
	})
}
