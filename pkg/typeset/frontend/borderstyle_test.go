package frontend

import (
	"strings"
	"testing"
)

func TestBorderStyleNames(t *testing.T) {
	for _, n := range BorderStyleNames() {
		if _, ok := ParseBorderStyle(n); !ok {
			t.Errorf("%q is listed and not parsed", n)
		}
	}
	if s, ok := ParseBorderStyle(" Dash-Dot "); !ok || s != BorderStyleDashDot {
		t.Errorf("dash-dot: %v %v", s, ok)
	}
	if _, ok := ParseBorderStyle("wavy"); ok {
		t.Error("wavy is a style")
	}
}

func TestBorderPattern(t *testing.T) {
	for _, tc := range []struct {
		s     BorderStyle
		n     int
		round bool
	}{
		{BorderStyleSolid, 0, false}, {BorderStyleDashed, 2, false}, {BorderStyleDotted, 2, true},
		{BorderStyleDashDot, 4, false}, {BorderStyleDashDotDot, 6, false}, {BorderStyleDouble, 0, false},
	} {
		d, round := BorderPattern(tc.s, 2)
		if len(d) != tc.n || round != tc.round {
			t.Errorf("style %d: %v round %v", tc.s, d, round)
		}
		if tc.s.Patterned() != (tc.n > 0) {
			t.Errorf("style %d: Patterned is %v", tc.s, tc.s.Patterned())
		}
	}
}

func TestStrokeOps(t *testing.T) {
	if got := StrokeOps(BorderStyleDashed, 1, 0, 0, 10, 0); !strings.Contains(got, "[3.000 2.000] 0 d 0 J") || !strings.Contains(got, "0.000 0.000 m 10.000 0.000 l S") {
		t.Errorf("dashed: %q", got)
	}
	if got := StrokeOps(BorderStyleDotted, 2, 0, 0, 10, 0); !strings.Contains(got, "[0.000 4.000] 0 d 1 J") {
		t.Errorf("dotted: %q", got)
	}
	// a double line is two solid lines, a third of the width, either side of the middle
	got := StrokeOps(BorderStyleDouble, 3, 0, 0, 10, 0)
	if strings.Count(got, " l S") != 2 || !strings.Contains(got, "1.000 w") || !strings.Contains(got, "0.000 1.000 m 10.000 1.000 l") || !strings.Contains(got, "0.000 -1.000 m 10.000 -1.000 l") {
		t.Errorf("double: %q", got)
	}
}
