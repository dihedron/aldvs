package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/typeset/color"
)

var red = &color.Color{Space: color.ColorRGB, R: 1}

func TestShapeSquareHasNoCurves(t *testing.T) {
	out := shape{bg: red}.draw(100, 50, false, false)
	if strings.Contains(out, " c\n") {
		t.Errorf("radius 0 drew curves:\n%s", out)
	}
}

func TestShapeRoundedHasFourCurves(t *testing.T) {
	out := shape{radius: 10, bg: red}.draw(100, 50, false, false)
	if n := strings.Count(out, " c\n"); n != 4 {
		t.Errorf("curves = %d, want 4", n)
	}
}

func TestShapeRadiusCutToHalfSide(t *testing.T) {
	out := shape{radius: 100, bg: red}.draw(100, 20, false, false)
	if !strings.Contains(out, "10.000 -0.000 m") {
		t.Errorf("radius not cut to 10:\n%s", out)
	}
}

func TestShapeOpenEdgesHaveSquareCorners(t *testing.T) {
	out := shape{radius: 10, bg: red}.draw(100, 50, true, true)
	if strings.Contains(out, " c\n") {
		t.Errorf("open box drew corners:\n%s", out)
	}
}

func TestShapeBorderIsEvenOddRing(t *testing.T) {
	out := shape{radius: 10, border: 1, borderC: red}.draw(100, 50, false, false)
	if !strings.Contains(out, "f*") || strings.Count(out, "\nh\n") != 2 {
		t.Errorf("border ring missing:\n%s", out)
	}
	// Inner ring must be inset by border on both top (-1.000) and bottom (-49.000).
	if !strings.Contains(out, "10.000 -1.000 m") || !strings.Contains(out, "10.000 -49.000 l") {
		t.Errorf("inner border ring missing top/bottom inset:\n%s", out)
	}
}

func TestBarArcAddsCurves(t *testing.T) {
	bar := func(arc float64) string {
		return shape{radius: 14, border: 0.75, bar: &barShape{color: red, t: 4, g: 3, arc: arc}}.draw(200, 80, false, false)
	}
	if strings.Contains(bar(0), " c\n") {
		t.Error("arc 0 drew a curve")
	}
	if n := strings.Count(bar(45), " c\n"); n != 2 {
		t.Errorf("arc 45 curves = %d, want 2", n)
	}
	if !strings.Contains(bar(0), "1 J") {
		t.Error("round caps missing")
	}
}

func TestBarTooBigGetsFlatCaps(t *testing.T) {
	out := shape{radius: 6, bar: &barShape{color: red, t: 4, g: 3, arc: 45}}.draw(200, 80, false, false)
	if !strings.Contains(out, "0 J") || strings.Contains(out, " c\n") {
		t.Errorf("bar that does not fit should be flat:\n%s", out)
	}
}

func TestBarRunsToOpenEdges(t *testing.T) {
	out := shape{radius: 14, bar: &barShape{color: red, t: 4, g: 3, arc: 45}}.draw(200, 80, true, true)
	if strings.Contains(out, " c\n") {
		t.Errorf("open bar should be straight:\n%s", out)
	}
}
