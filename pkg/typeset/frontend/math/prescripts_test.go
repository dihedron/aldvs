package math

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// Prescripts (\ce{^{227}_{90}Th}) end together against the base: the
// narrower script is pushed right by the difference of the widths.
func TestPrescriptsAreRightAligned(t *testing.T) {
	fnt := loadMathFont(t)
	ctx := newEngineCtx(fnt, fnt.MathConstantsFU())
	digit := func(r rune) MathItem { return Ord(glyphFor(t, fnt, r)) }
	a := &MathAtom{Class: ClassOrd, Scripts: ScriptsSide, Pre: true,
		Sub: MathField{Sublist: []MathItem{digit('9')}},
		Sup: MathField{Sublist: []MathItem{digit('2'), digit('2'), digit('7')}}}
	hl := layoutAtom(a, TextStyle, ctx)
	// x of each script box, from the start of the list
	var x bag.ScaledPoint
	var at []bag.ScaledPoint
	for n := hl.List; n != nil; n = n.Next() {
		switch v := n.(type) {
		case *node.Kern:
			x += v.Kern
		case *node.HList:
			at = append(at, x)
			x += v.Width
		}
	}
	// nucleus, sup, sub
	if len(at) != 3 {
		t.Fatalf("got %d boxes", len(at))
	}
	var boxes []*node.HList
	for n := hl.List; n != nil; n = n.Next() {
		if b, ok := n.(*node.HList); ok {
			boxes = append(boxes, b)
		}
	}
	supEnd, subEnd := at[1]+boxes[1].Width, at[2]+boxes[2].Width
	if d := supEnd - subEnd; d > 1 || d < -1 {
		t.Errorf("the scripts end at %v and %v", supEnd, subEnd)
	}
	if at[2] <= at[1] {
		t.Errorf("the narrower subscript starts at %v, not right of the superscript's %v", at[2], at[1])
	}
}
