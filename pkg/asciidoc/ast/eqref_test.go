package ast

import "testing"

// A formula that is only \eqref{id} is a cross-reference to the equation.
func TestStemEqref(t *testing.T) {
	x, ok := (&Stem{Value: ` \eqref{e1} `}).Eqref()
	if !ok || x.Target != "e1" || x.Ref != "e1" || PlainText(x.Content) != "[e1]" {
		t.Errorf("got %#v %v", x, ok)
	}
	if _, ok := (&Stem{Value: `a = \eqref{e1}`}).Eqref(); ok {
		t.Error("a formula with more than the \\eqref was taken for one")
	}
}
