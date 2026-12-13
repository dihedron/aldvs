package common

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

func TestResolveTheme(t *testing.T) {
	res, err := ResolveTheme("", nil)
	if err != nil {
		t.Fatalf("ResolveTheme default: %v", err)
	}
	if res == nil || len(res.Fonts) == 0 {
		t.Fatalf("expected resolved default theme with fonts")
	}

	pack := render.ThemePack{
		Path: "custom.pack",
		Files: map[string][]byte{
			"theme.yaml": []byte("name: custom\nversion: 1.0.0\nextends: default\n"),
		},
	}
	res, err = ResolveTheme("custom", []render.ThemePack{pack})
	if err != nil {
		t.Fatalf("ResolveTheme custom: %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil resolved custom theme")
	}

	if _, err := ResolveTheme("bad ref!!!", nil); err == nil {
		t.Fatal("expected error for invalid theme ref")
	}
	if _, err := ResolveTheme("custom", []render.ThemePack{{Path: "empty", Files: map[string][]byte{}}}); err == nil {
		t.Fatal("expected error for pack without theme.yaml")
	}
}

func TestMathHelpers(t *testing.T) {
	if got := MathNotation("latexmath", nil); got != "latexmath" {
		t.Fatalf("MathNotation explicit = %q", got)
	}
	for _, stem := range []string{"latexmath", "tex", "latex"} {
		if got := MathNotation("", map[string]string{"stem": stem}); got != "latexmath" {
			t.Fatalf("MathNotation(stem=%q) = %q", stem, got)
		}
	}
	if got := MathNotation("", map[string]string{"stem": "asciimath"}); got != "asciimath" {
		t.Fatalf("MathNotation(stem=asciimath) = %q", got)
	}

	var invalid []string
	macros := TexMacros(map[string]string{
		"tex-macro-b": `\newcommand{\R}{\mathbb{R}}`,
		"tex-macro-a": `not a macro`,
		"other":       `ignored`,
	}, func(attr string) {
		invalid = append(invalid, attr)
	})
	if macros["R"] != `\mathbb{R}` || len(macros) != 1 {
		t.Fatalf("TexMacros = %v", macros)
	}
	if len(invalid) != 1 || invalid[0] != "tex-macro-a" {
		t.Fatalf("invalid callbacks = %v", invalid)
	}

	eq := ExpandEqrefs(`see \eqref{e1} and \eqref{missing}`, map[string]string{"e1": "(1)"})
	if eq != `see \text{(1)} and \text{(?)}` {
		t.Fatalf("ExpandEqrefs = %q", eq)
	}

	blk := &ast.BlockNode{BlockMeta: ast.BlockMeta{ID: "eq1"}}
	if !HasEquationNumber(nil, blk) {
		t.Fatal("expected block with ID to be numbered")
	}
	bare := &ast.BlockNode{}
	if HasEquationNumber(map[string]string{"eqnums": "none"}, bare) {
		t.Fatal("eqnums=none should not number bare block")
	}
	if !HasEquationNumber(map[string]string{"eqnums": "all"}, bare) {
		t.Fatal("eqnums=all should number bare block")
	}
}

func TestDocHelpers(t *testing.T) {
	sec := &ast.Section{BlockMeta: ast.BlockMeta{ID: "s1", Title: ast.Inlines{&ast.Text{Value: "Intro"}}}}
	para := &ast.Paragraph{BlockMeta: ast.BlockMeta{ID: "p1"}}
	bn := &ast.BlockNode{BlockMeta: ast.BlockMeta{ID: "b1"}}
	lst := &ast.List{BlockMeta: ast.BlockMeta{ID: "l1"}}
	brk := &ast.Break{BlockMeta: ast.BlockMeta{ID: "k1"}}
	mac := &ast.Macro{BlockMeta: ast.BlockMeta{ID: "m1"}}
	tbl := &ast.Table{BlockMeta: ast.BlockMeta{ID: "t1"}}
	for _, tc := range []struct {
		blk ast.Block
		id  string
	}{
		{sec, "s1"}, {para, "p1"}, {bn, "b1"}, {lst, "l1"}, {brk, "k1"}, {mac, "m1"}, {tbl, "t1"},
	} {
		if m := BlockMeta(tc.blk); m == nil || m.ID != tc.id {
			t.Fatalf("BlockMeta(%T) = %v, want ID %q", tc.blk, m, tc.id)
		}
	}
	if BlockMeta(nil) != nil {
		t.Fatal("BlockMeta(nil) should be nil")
	}

	if got := Label("caption.figure", map[string]string{"figure-caption": "Fig."}, map[string]string{"caption.figure": "Abb."}); got != "Fig." {
		t.Fatalf("Label doc attr override = %q", got)
	}
	if got := Label("caption.figure", nil, map[string]string{"caption.figure": "Abb."}); got != "Abb." {
		t.Fatalf("Label req override = %q", got)
	}
	if got := Label("caption.figure", nil, nil); got != "Figure" {
		t.Fatalf("Label English fallback = %q", got)
	}

	if !IsLabelUnset("caption.figure", map[string]bool{"figure-caption": true}) {
		t.Fatal("expected caption.figure to be unset")
	}
	if IsLabelUnset("caption.figure", nil) {
		t.Fatal("expected caption.figure not unset")
	}

	n := 0
	title := ast.Inlines{&ast.Text{Value: "Diagram"}}
	if got := FormatCaption("Figure", true, &n, title); got != "Diagram" || n != 0 {
		t.Fatalf("FormatCaption unset = %q, n=%d", got, n)
	}
	if got := FormatCaption("Figure", false, &n, title); got != "Figure 1. Diagram" || n != 1 {
		t.Fatalf("FormatCaption numbered = %q, n=%d", got, n)
	}

	if got := HeadingText(sec, map[*ast.Section]string{sec: "1. "}); got != "1. Intro" {
		t.Fatalf("HeadingText numbered = %q", got)
	}
	if got := HeadingText(sec, nil); got != "Intro" {
		t.Fatalf("HeadingText unnumbered = %q", got)
	}
}
