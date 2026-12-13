package common

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestNumberSectionsUnnumberedAppendixWalkedOnce(t *testing.T) {
	sub := &ast.Section{Level: 2, Numbered: true}
	app := &ast.Section{
		BlockMeta: ast.BlockMeta{Style: "appendix"},
		Level:     1,
		Numbered:  false,
		Blocks:    ast.Blocks{sub},
	}
	doc := &ast.Document{
		Attributes: map[string]string{"sectnums": ""},
		Blocks:     ast.Blocks{app},
	}
	nums := NumberSections(doc, "Appendix")
	if _, ok := nums[app]; ok {
		t.Errorf("unnumbered appendix should not have a number, got %q", nums[app])
	}
	if got := nums[sub]; got != "0.1. " {
		t.Errorf("subsection inside unnumbered appendix numbered %q, want %q (double walk would give 0.2. )", got, "0.1. ")
	}
}

func TestNumberSectionsAppendixAndDepth(t *testing.T) {
	s1 := &ast.Section{Level: 1, Numbered: true}
	s11 := &ast.Section{Level: 2, Numbered: true}
	s1.Blocks = ast.Blocks{s11}
	app := &ast.Section{BlockMeta: ast.BlockMeta{Style: "appendix"}, Level: 1, Numbered: true}
	doc := &ast.Document{
		Attributes: map[string]string{"sectnums": "", "sectnumlevels": "2"},
		Blocks:     ast.Blocks{s1, app},
	}
	nums := NumberSections(doc, "Appendix")
	if nums[s1] != "1. " || nums[s11] != "1.1. " || nums[app] != "Appendix A: " {
		t.Fatalf("unexpected section numbers: %+v", nums)
	}
	if got := AppendixPrefix("", 2); got != "B. " {
		t.Errorf("AppendixPrefix('', 2) = %q, want %q", got, "B. ")
	}
}

func TestWalkIsRTLAndDiscrete(t *testing.T) {
	p := &ast.Paragraph{}
	sec := &ast.Section{BlockMeta: ast.BlockMeta{Style: "discrete"}, Blocks: ast.Blocks{p}}
	if !Discrete(sec) {
		t.Error("expected Discrete(sec) = true")
	}
	var seen int
	Walk(ast.Blocks{sec}, func(ast.Block) { seen++ })
	if seen != 2 {
		t.Errorf("Walk visited %d blocks, want 2", seen)
	}
	if !IsRTL(map[string]string{"lang": "ar"}) || !IsRTL(map[string]string{"dir": "rtl"}) || IsRTL(map[string]string{"lang": "en"}) {
		t.Error("IsRTL mismatch")
	}
}
