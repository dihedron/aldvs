package frontend

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

func TestBaselineShift(t *testing.T) {
	faces, ok := fonts.Family("Noto Sans")
	if !ok {
		t.Skip("no Noto Sans")
	}
	f, err := ot.ParseFont(faces[0].Data, 0)
	if err != nil {
		t.Fatal(err)
	}
	face, err := ot.NewFace(f)
	if err != nil {
		t.Fatal(err)
	}
	if got := baselineShift(face, "", 16); got != 0 {
		t.Errorf("alphabetic: %v", got)
	}
	central, middle := baselineShift(face, "central", 16), baselineShift(face, "middle", 16)
	if central < 4 || central > 8 || middle < 3 || middle > 6 {
		t.Errorf("central %.2f and middle %.2f are not about a third of the size", central, middle)
	}
	if top, bottom := baselineShift(face, "text-before-edge", 16), baselineShift(face, "text-after-edge", 16); top <= 0 || bottom >= 0 {
		t.Errorf("edges: top %.2f, bottom %.2f", top, bottom)
	}
}
