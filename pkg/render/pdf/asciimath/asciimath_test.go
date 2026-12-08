package asciimath

import (
	"encoding/xml"
	"strings"
	"testing"
)

// corpus: examples of the AsciiMath reference, with a fragment each must produce.
var corpus = []struct{ src, want string }{
	{"a/b", "<mfrac><mi>a</mi><mi>b</mi></mfrac>"},
	{"(a+b)/c", "<mfrac><mrow><mi>a</mi><mo>+</mo><mi>b</mi></mrow><mi>c</mi></mfrac>"},
	{"x^2", "<msup><mi>x</mi><mn>2</mn></msup>"},
	{"x_1^2", "<msubsup>"},
	{"x^2_1", "<msubsup>"},
	{"sqrt x", "<msqrt><mi>x</mi></msqrt>"},
	{"root 3 x", "<mroot><mi>x</mi><mn>3</mn></mroot>"},
	{"frac a b", "<mfrac><mi>a</mi><mi>b</mi></mfrac>"},
	{"sum_(i=1)^n i^3", "∑"},
	{"int_0^1 f(x) dx", "<msubsup>"},
	{"lim_(n->oo) 1/n", "<mi>lim</mi>"},
	{"[[a,b],[c,d]]", "<mtable>"},
	{"hat x", `<mover accent="true">`},
	{`"if" x`, "<mtext>if</mtext>"},
	{"text(and) x", "<mtext>and</mtext>"},
	{"abs(x)", "<mo"},
	{"alpha + beta <= pi", "α"},
	{"cancel(x)", "<menclose"},
	{"bb x", `mathvariant="bold"`},
	{"3.14", "<mn>3.14</mn>"},
	{"{: a :}", "<mi>a</mi>"},
	{"a & b < c", "&amp;"},
}

func TestReferenceExamplesGiveMathMLThatLaysOut(t *testing.T) {
	for _, c := range corpus {
		for _, display := range []bool{false, true} {
			got, err := ToMathML(c.src, display)
			if err != nil {
				t.Errorf("%q: %v", c.src, err)
				continue
			}
			if !strings.Contains(got, c.want) {
				t.Errorf("%q: %s lacks %s", c.src, got, c.want)
			}
			if err := xml.Unmarshal([]byte(got), new(struct{ XMLName xml.Name })); err != nil {
				t.Errorf("%q: not well-formed: %v", c.src, err)
			}
		}
	}
}

func TestDisplayTakesLimits(t *testing.T) {
	d, _ := ToMathML("sum_1^n a", true)
	i, _ := ToMathML("sum_1^n a", false)
	if !strings.Contains(d, "munderover") || strings.Contains(i, "munderover") || !strings.Contains(i, "msubsup") {
		t.Errorf("display %s\ninline %s", d, i)
	}
}

func TestBadFormulasAreErrors(t *testing.T) {
	for _, src := range []string{"", "  ", "x^", "a/", `"open`, "a)", "sqrt", strings.Repeat("(", 100) + "x", strings.Repeat("x", maxLen+1)} {
		if _, err := ToMathML(src, false); err == nil {
			t.Errorf("%.20q: no error", src)
		}
	}
}

func TestFunctionNamesGetAThinSpaceBeforeAnOperand(t *testing.T) {
	for src, want := range map[string]bool{"sin x": true, "sin(x)": false, "sin 2x": true, "x sin": false, "sin^2 x": false} {
		got, err := ToMathML(src, false)
		if err != nil {
			t.Fatal(err)
		}
		if has := strings.Contains(got, "<mspace"); has != want {
			t.Errorf("%q: space %v, want %v: %s", src, has, want, got)
		}
	}
}
