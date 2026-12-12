package mathml

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/typeset/frontend/math"
)

func TestParseMtextIsUprightAndKeepsSpaces(t *testing.T) {
	fnt := loadMathFont(t)
	items, _, err := Parse([]byte(`<math><mtext>if  x</mtext></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	// i f <space> x: three atoms and a space, the blank run counted once.
	if len(items) != 4 {
		t.Fatalf("got %d items, want 4", len(items))
	}
	if _, ok := items[2].(*math.Space); !ok {
		t.Errorf("item 2 is %T, want a space", items[2])
	}
	if a := singleAtom(t, items[3:]); a.Nucleus.Glyph != glyphFor(t, fnt, 'x') {
		t.Error("mtext x is not the upright x")
	}
	if _, _, err := Parse([]byte(`<math><mtext>a<mi>b</mi></mtext></math>`), fnt); err == nil {
		t.Error("a child inside mtext was accepted")
	}
}

func TestParseMphantomAndMenclose(t *testing.T) {
	fnt := loadMathFont(t)
	items, _, err := Parse([]byte(`<math><mphantom><mi>x</mi></mphantom></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := items[0].(*math.Phantom); !ok || len(p.Items) != 1 {
		t.Fatalf("got %#v", items[0])
	}
	items, _, err = Parse([]byte(`<math><menclose notation="top bottom madruwb"><mi>x</mi></menclose></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := items[0].(*math.Enclose)
	if !ok || e.Notation != math.NotationTop|math.NotationBottom {
		t.Fatalf("got %#v", items[0])
	}
	// A notation aldvs cannot draw leaves the content alone.
	items, _, err = Parse([]byte(`<math><menclose notation="longdiv"><mi>x</mi></menclose></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := items[0].(*math.MathAtom); !ok {
		t.Errorf("longdiv wrapped the content: %T", items[0])
	}
}

func TestParseMtable(t *testing.T) {
	fnt := loadMathFont(t)
	src := `<math><mtable columnalign="left right" displaystyle="true" columnspacing="2em">
	<mtr><mtd><mi>a</mi></mtd><mtd><mn>1</mn></mtd></mtr>
	<mlabeledtr><mtd><mtext>(1)</mtext></mtd><mtd><mi>b</mi></mtd></mlabeledtr>
	<mtr/>
	</mtable></math>`
	items, _, err := Parse([]byte(src), fnt)
	if err != nil {
		t.Fatal(err)
	}
	tab, ok := items[0].(*math.Table)
	if !ok {
		t.Fatalf("got %T", items[0])
	}
	if len(tab.Rows) != 3 || len(tab.Rows[0]) != 2 || len(tab.Rows[1]) != 1 || len(tab.Rows[2]) != 0 {
		t.Errorf("rows %d, cells %v", len(tab.Rows), tab.Rows)
	}
	if !tab.Display || tab.Gap != 2 || len(tab.Align) != 2 || tab.Align[0] != math.AlignLeft || tab.Align[1] != math.AlignRight {
		t.Errorf("table %+v", tab)
	}
}

func TestRenderTableCases(t *testing.T) {
	fnt := loadMathFont(t)
	src := `<math display="block"><mrow><mo stretchy="true">{</mo><mtable columnalign="left">
	<mtr><mtd><mn>1</mn></mtd><mtd><mtext>if x</mtext></mtd></mtr>
	<mtr><mtd><mn>0</mn></mtd><mtd><mtext>otherwise</mtext></mtd></mtr></mtable></mrow></math>`
	hl, err := Render([]byte(strings.TrimSpace(src)), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if hl.Width == 0 || hl.Height == 0 {
		t.Errorf("empty box %v x %v", hl.Width, hl.Height)
	}
}

func TestParseNamedEntity(t *testing.T) {
	fnt := loadMathFont(t)
	if _, _, err := Parse([]byte(`<math><mtext>a&nbsp;b</mtext></math>`), fnt); err != nil {
		t.Error(err)
	}
}

func TestDiagonalStrikesAndVariants(t *testing.T) {
	fnt := loadMathFont(t)
	items, _, err := Parse([]byte(`<math><menclose notation="updiagonalstrike downdiagonalstrike"><mi>x</mi></menclose></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if e, ok := items[0].(*math.Enclose); !ok || e.Notation != math.NotationUpDiagonalStrike|math.NotationDownDiagonalStrike {
		t.Fatalf("got %#v", items[0])
	}
	for v, want := range map[string][2]rune{
		"bold": {'A', 0x1D400}, "double-struck": {'R', 0x211D}, "script": {'e', 0x212F},
		"fraktur": {'a', 0x1D51E}, "monospace": {'0', 0x1D7F6}, "sans-serif": {'z', 0x1D5D3},
	} {
		if got := applyVariant(want[0], v); got != want[1] {
			t.Errorf("%s %c: %U, want %U", v, want[0], got, want[1])
		}
	}
	if got := applyVariant('é', "bold"); got != 'é' {
		t.Errorf("a letter outside ASCII changed: %c", got)
	}
}

// TestScriptsAfterABigFenceAreTuckedIn — the large variants of a parenthesis
// have a right bearing of about a quarter em; a script after them must not
// stand that far from the ink.
func TestScriptsAfterABigFenceAreTuckedIn(t *testing.T) {
	fnt := loadMathFont(t)
	fence := `<mrow><mo stretchy="true" fence="true">(</mo><mfrac><mn>1</mn><mi>n</mi></mfrac><mo stretchy="true" fence="true">)</mo></mrow>`
	w := func(src string) int64 {
		hl, err := Render([]byte(`<math display="block">`+src+`</math>`), fnt)
		if err != nil {
			t.Fatal(err)
		}
		return int64(hl.Width)
	}
	plain, with, script := w(fence), w(`<msup>`+fence+`<mi>n</mi></msup>`), w(`<mi>n</mi>`)
	if with >= plain+script {
		t.Errorf("fence %d, with script %d, script alone %d: nothing tucked in", plain, with, script)
	}
}

func TestMmultiscriptsHasPrescripts(t *testing.T) {
	fnt := loadMathFont(t)
	items, _, err := Parse([]byte(`<math><mmultiscripts><mrow></mrow><mrow></mrow><mrow></mrow><mprescripts></mprescripts><mn>90</mn><mn>227</mn></mmultiscripts><mi>T</mi></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	pre, ok := items[0].(*math.MathAtom)
	if !ok || pre.Sub.IsEmpty() || pre.Sup.IsEmpty() || len(items) != 2 {
		t.Fatalf("got %#v", items)
	}
	// scripts after the base
	items, _, err = Parse([]byte(`<math><mmultiscripts><mi>x</mi><mn>1</mn><mn>2</mn></mmultiscripts></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if a := items[0].(*math.MathAtom); a.Sub.IsEmpty() || a.Sup.IsEmpty() {
		t.Fatalf("got %#v", items[0])
	}
	if _, _, err = Parse([]byte(`<math><mmultiscripts></mmultiscripts></math>`), fnt); err == nil {
		t.Error("no base accepted")
	}
}

func TestConverterErrorsAreErrors(t *testing.T) {
	fnt := loadMathFont(t)
	if _, _, err := Parse([]byte(`<math><merror title="bad"><mtext>x</mtext></merror></math>`), fnt); err == nil || !strings.Contains(err.Error(), "bad") {
		t.Errorf("merror: %v", err)
	}
	items, _, err := Parse([]byte(`<math><mtext>&#160;and&#160;</mtext></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := items[0].(*math.Space); !ok {
		t.Errorf("the leading blank of an mtext is lost: %#v", items[0])
	}
}

// A function name, a multi-letter <mi> without mathvariant (\sin, sin in
// AsciiMath), is one operator, so it gets TeX's thin space before its
// argument; an element symbol of \ce (mathvariant="normal") stays letters.
func TestParseFunctionNameIsAnOperator(t *testing.T) {
	fnt := loadMathFont(t)
	items, _, err := Parse([]byte(`<math><mi>sin</mi><mi>x</mi></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := items[0].(*math.MathAtom); !ok || a.Class != math.ClassOp || len(a.Nucleus.Sublist) != 3 {
		t.Fatalf("sin: got %#v", items[0])
	}
	items, _, err = Parse([]byte(`<math><mi mathvariant="normal">Th</mi></math>`), fnt)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Errorf("Th: got %d items, want 2 letters", len(items))
	}
}
