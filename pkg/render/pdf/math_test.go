package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

func formulaDoc(attrs map[string]string, blocks ...ast.Block) *ast.Document {
	return &ast.Document{Attributes: attrs, Blocks: blocks}
}

func stemBlock(notation, src string) *ast.BlockNode {
	return &ast.BlockNode{Name: "stem", Form: "delimited", Lines: src, BlockMeta: ast.BlockMeta{Attributes: map[string]string{"notation": notation}}}
}

func TestInlineFormulaUsesTheMathFont(t *testing.T) {
	p := &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "so "}, &ast.Stem{Notation: "latexmath", Value: `\frac{a}{b}+x^2`}, &ast.Text{Value: " holds"}}}
	pdf, diags := renderDocDiag(t, formulaDoc(nil, p))
	for _, d := range diags {
		if d.Code == "pdf.math" {
			t.Errorf("unexpected %s: %s", d.Code, d.Message)
		}
	}
	if !bytes.Contains(pdf, []byte("LatinModernMath")) {
		t.Error("the math font is not in the file")
	}
	out := pdftotext(t, pdf)
	if !strings.Contains(out, "so ") || !strings.Contains(out, "holds") {
		t.Errorf("the words round the formula are lost: %q", out)
	}
}

func TestBlockFormulaIsCentredAndTagged(t *testing.T) {
	doc := formulaDoc(nil, stemBlock("latexmath", `x = \frac{-b \pm \sqrt{b^2-4ac}}{2a}`))
	pdf, diags := renderDocDiag(t, doc)
	for _, d := range diags {
		if d.Code == "pdf.math" {
			t.Errorf("unexpected %s: %s", d.Code, d.Message)
		}
	}
	if !bytes.Contains(pdf, []byte("LatinModernMath")) {
		t.Error("the math font is not in the file")
	}
	if strings.Contains(pdftotext(t, pdf), `\frac`) {
		t.Error("the TeX source is in the text")
	}
	// A tagged file names the formula and keeps its source as the alternative text.
	tagged := string(renderDoc(t, doc, map[string]string{"pdfua": "1", "compress": "false"}, nil))
	for _, want := range []string{"/S /Formula", `\\frac{-b`} {
		if !strings.Contains(tagged, want) {
			t.Errorf("the tagged file lacks %q", want)
		}
	}
}

func TestStemNotationFollowsTheDocument(t *testing.T) {
	b := &builder{attrs: map[string]string{}}
	if got := b.notation(""); got != "asciimath" {
		t.Errorf("default %q", got)
	}
	b.attrs["stem"] = "latexmath"
	if got := b.notation(""); got != "latexmath" {
		t.Errorf("stem=latexmath gives %q", got)
	}
	if got := b.notation("asciimath"); got != "asciimath" {
		t.Errorf("an explicit notation gives %q", got)
	}
}

func TestFormulaThatCannotBeSetIsShownAsWritten(t *testing.T) {
	doc := formulaDoc(nil,
		&ast.Paragraph{Content: ast.Inlines{&ast.Stem{Notation: "latexmath", Value: `\frac{1}{`}, &ast.Text{Value: " and "}, &ast.Stem{Notation: "asciimath", Value: "x^"}}},
		stemBlock("latexmath", `\begin{pmatrix}a`),
		stemBlock("asciimath", "a/"))
	pdf, diags := renderDocDiag(t, doc)
	n := 0
	for _, d := range diags {
		if d.Code == "pdf.math" {
			n++
		}
	}
	if n != 4 {
		t.Errorf("%d pdf.math diagnostics, want 4: %v", n, diags)
	}
	out := pdftotext(t, pdf)
	for _, want := range []string{`\frac{1}{`, "x^", `\begin{pmatrix}a`, "a/"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is not shown as written in %q", want, out)
		}
	}
}

func TestEmptyBlockFormulaDrawsNothing(t *testing.T) {
	if _, diags := renderDocDiag(t, formulaDoc(nil, stemBlock("latexmath", "  \n"))); len(diags) != 0 {
		t.Errorf("diagnostics: %v", diags)
	}
}

func TestAsciiMathFormulasAreSet(t *testing.T) {
	doc := formulaDoc(nil,
		&ast.Paragraph{Content: ast.Inlines{&ast.Stem{Notation: "asciimath", Value: "sum_(i=1)^n i^2"}}},
		stemBlock("asciimath", "[[a,b],[c,d]] = (a+b)/c + sqrt(x)"),
		stemBlock("asciimath", "hat x + bb y + abs(z) + cancel(w)"))
	_, diags := renderDocDiag(t, doc)
	for _, d := range diags {
		if d.Code == "pdf.math" {
			t.Errorf("not set: %s", d.Message)
		}
	}
}

func TestEquationsAreNumberedWithEqnumsOrAnId(t *testing.T) {
	blocks := func(attrs map[string]string, id string) string {
		first := stemBlock("latexmath", `a=b`)
		first.ID = id
		d := formulaDoc(attrs, first, stemBlock("latexmath", `c=d`))
		return pdftotext(t, renderDoc(t, d, nil, nil))
	}
	if out := blocks(nil, ""); strings.Contains(out, "(1)") {
		t.Errorf("numbered without a reason:\n%s", out)
	}
	if out := blocks(map[string]string{"eqnums": ""}, ""); !strings.Contains(out, "(1)") || !strings.Contains(out, "(2)") {
		t.Errorf("eqnums: no (1) and (2):\n%s", out)
	}
	if out := blocks(map[string]string{"eqnums": "none"}, ""); strings.Contains(out, "(1)") {
		t.Errorf("eqnums=none still numbers:\n%s", out)
	}
	if out := blocks(nil, "euler"); !strings.Contains(out, "(1)") || strings.Contains(out, "(2)") {
		t.Errorf("an id numbers only that block:\n%s", out)
	}
}

func TestLongInlineFormulaBreaksAfterARelation(t *testing.T) {
	long := &ast.Stem{Notation: "latexmath", Value: `a_1 + a_2 + a_3 + a_4 + a_5 + a_6 + a_7 + a_8 + a_9 + a_{10} + a_{11} + a_{12} + a_{13} + a_{14} + a_{15} + a_{16} + a_{17} = b`}
	doc := formulaDoc(nil, &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "Text before the formula "}, long, &ast.Text{Value: " and after."}}})
	out := pdftotext(t, renderDoc(t, doc, nil, nil))
	if n := strings.Count(strings.TrimSpace(out), "\n"); n < 1 {
		t.Errorf("the formula stays on one line (%d line breaks):\n%s", n, out)
	}
}

func TestNumberedEquationsAddTheirNumber(t *testing.T) {
	wide := strings.Repeat(`x_{1}+`, 60) + `y`
	for name, src := range map[string]string{"short": `a=b`, "wider than the line": wide} {
		doc := func(attrs map[string]string) []byte {
			return renderDoc(t, formulaDoc(attrs, stemBlock("latexmath", src)), map[string]string{"compress": "false"}, nil)
		}
		plain, numbered := doc(nil), doc(map[string]string{"eqnums": "all"})
		if len(numbered) <= len(plain) {
			t.Errorf("%s: the number adds nothing (%d bytes against %d)", name, len(numbered), len(plain))
		}
	}
}

func TestBreakableGivesTheNodesOfAFormulaWithPenalties(t *testing.T) {
	box := func() *node.HList { h := node.NewHList(); h.Width = 100; return h }
	plain := box()
	plain.List = box()
	if got := breakable(plain); len(got) != 1 || got[0] != plain {
		t.Errorf("a formula without penalties is one box: %v", got)
	}
	a, pen, b := box(), node.NewPenalty(), box()
	a.SetNext(pen)
	pen.SetNext(b)
	hl := box()
	hl.List = a
	if got := breakable(hl); len(got) != 3 {
		t.Errorf("a formula with a penalty is its %d nodes", len(got))
	}
}

func TestDocumentAttributesDefineTeXMacros(t *testing.T) {
	p := &ast.Paragraph{Content: ast.Inlines{&ast.Stem{Notation: "latexmath", Value: `\abs{x} \in \R`}}}
	attrs := map[string]string{"tex-macro-reals": `\newcommand{\R}{\mathbb{R}}`, "tex-macro-abs": `\newcommand{\abs}[1]{\left|#1\right|}`}
	_, diags := renderDocDiag(t, formulaDoc(attrs, p))
	for _, d := range diags {
		t.Errorf("unexpected %s: %s", d.Code, d.Message)
	}
	attrs["tex-macro-bad"] = `\R = 1`
	_, diags = renderDocDiag(t, formulaDoc(attrs, p))
	if len(diags) != 1 || diags[0].Code != "pdf.math" {
		t.Errorf("a definition that is no \\newcommand is reported once: %v", diags)
	}
}

func TestReferencesToNumberedEquationsShowTheirNumber(t *testing.T) {
	later := stemBlock("latexmath", `a=b`)
	later.ID = "later"
	ref := func(content string) *ast.Paragraph {
		return &ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "see "}, &ast.Xref{Target: "later", Ref: "later", Content: ast.Inlines{&ast.Text{Value: content}}},
			&ast.Stem{Notation: "latexmath", Value: `x \eqref{later} \eqref{none}`}}}
	}
	out := pdftotext(t, renderDoc(t, formulaDoc(nil, ref("[later]"), later), nil, nil))
	if !strings.Contains(out, "see (1)") || !strings.Contains(out, "(1)(?)") {
		t.Errorf("the xref and \\eqref should read (1), and an unknown id (?):\n%s", out)
	}
	if out := pdftotext(t, renderDoc(t, formulaDoc(nil, ref("own words"), later), nil, nil)); !strings.Contains(out, "see own words") {
		t.Errorf("the text the author gave is kept:\n%s", out)
	}
}

// \tag{X} labels a formula (X) and takes no number; \eqref and <<id>> show
// the label.
func TestTagLabelsAnEquation(t *testing.T) {
	tagged := stemBlock("latexmath", `a=b \tag{3a}`)
	tagged.ID = "t"
	next := stemBlock("latexmath", `c=d`)
	next.ID = "n"
	ref := &ast.Paragraph{Content: ast.Inlines{&ast.Stem{Notation: "latexmath", Value: `x \eqref{t}`}}}
	out := pdftotext(t, renderDoc(t, formulaDoc(nil, tagged, next, ref), nil, nil))
	if strings.Count(out, "(3a)") != 2 || !strings.Contains(out, "(1)") || strings.Contains(out, "(2)") {
		t.Errorf("want (3a) twice and (1):\n%s", out)
	}
}
