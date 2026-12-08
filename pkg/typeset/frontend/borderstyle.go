package frontend

import (
	"fmt"
	"math"
	"strings"

	"github.com/dihedron/galley/pkg/typeset/color"
	"github.com/dihedron/galley/pkg/typeset/frontend/pdfdraw"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// The styles of a line besides none and solid.
const (
	// BorderStyleDashed is a line of dashes.
	BorderStyleDashed BorderStyle = 2 + iota
	// BorderStyleDotted is a line of round dots.
	BorderStyleDotted
	// BorderStyleDashDot is a dash, a dot, a dash, a dot.
	BorderStyleDashDot
	// BorderStyleDashDotDot is a dash and two dots, over and over.
	BorderStyleDashDotDot
	// BorderStyleDouble is two thin lines with a gap of the same width.
	BorderStyleDouble
)

var borderStyleNames = map[string]BorderStyle{
	"none": BorderStyleNone, "solid": BorderStyleSolid, "dashed": BorderStyleDashed, "dotted": BorderStyleDotted,
	"dash-dot": BorderStyleDashDot, "dash-dot-dot": BorderStyleDashDotDot, "double": BorderStyleDouble,
}

// ParseBorderStyle reads the name of a line style: solid, dashed, dotted,
// dash-dot, dash-dot-dot, double or none.
func ParseBorderStyle(s string) (BorderStyle, bool) {
	v, ok := borderStyleNames[strings.ToLower(strings.TrimSpace(s))]
	return v, ok
}

// BorderStyleNames lists the names ParseBorderStyle knows.
func BorderStyleNames() []string {
	return []string{"solid", "dashed", "dotted", "dash-dot", "dash-dot-dot", "double", "none"}
}

// Patterned says whether the style is drawn as a stroked line with a dash
// pattern, rather than filled as a rectangle.
func (s BorderStyle) Patterned() bool {
	return s == BorderStyleDashed || s == BorderStyleDotted || s == BorderStyleDashDot || s == BorderStyleDashDotDot
}

// BorderPattern is the dash array, in points, that draws a line of the style
// w points thick, and whether the ends of the dashes are round. Dots are
// dashes of no length with round ends, so they are round and as wide as the
// line. It returns nil for a style that is not patterned.
func BorderPattern(s BorderStyle, w float64) (dash []float64, round bool) {
	switch s {
	case BorderStyleDashed:
		return []float64{3 * w, 2 * w}, false
	case BorderStyleDotted:
		return []float64{0, 2 * w}, true
	case BorderStyleDashDot:
		return []float64{4 * w, 2 * w, w, 2 * w}, false
	case BorderStyleDashDotDot:
		return []float64{4 * w, 2 * w, w, 2 * w, w, 2 * w}, false
	}
	return nil, false
}

// StrokeOps returns the operators that stroke the line from (x1, y1) to
// (x2, y2), w points thick, in the style, without a colour or a q: the caller
// has set them. A double line is two lines of a third of the width.
func StrokeOps(s BorderStyle, w, x1, y1, x2, y2 float64) string {
	var sb strings.Builder
	line := func(w, x1, y1, x2, y2 float64, st BorderStyle) {
		dash, round := BorderPattern(st, w)
		fmt.Fprintf(&sb, "%.3f w ", w)
		if dash == nil {
			sb.WriteString("[] 0 d 0 J ")
		} else {
			sb.WriteString("[")
			for i, d := range dash {
				if i > 0 {
					sb.WriteString(" ")
				}
				fmt.Fprintf(&sb, "%.3f", d)
			}
			sb.WriteString("] 0 d ")
			if round {
				sb.WriteString("1 J ")
			} else {
				sb.WriteString("0 J ")
			}
		}
		fmt.Fprintf(&sb, "%.3f %.3f m %.3f %.3f l S ", x1, y1, x2, y2)
	}
	if s != BorderStyleDouble {
		line(w, x1, y1, x2, y2, s)
		return sb.String()
	}
	// the two lines lie on either side of the middle one, a third of w from it
	dx, dy := y2-y1, x1-x2 // a vector across the line
	if n := dx*dx + dy*dy; n > 0 {
		k := w / 3 / math.Sqrt(n)
		dx, dy = dx*k, dy*k
	}
	t := w / 3
	line(t, x1+dx, y1+dy, x2+dx, y2+dy, BorderStyleSolid)
	line(t, x1-dx, y1-dy, x2-dx, y2-dy, BorderStyleSolid)
	return sb.String()
}

// styleRule makes a border rule of a cell a stroked line in the style: the
// rule keeps its size and is hidden, and draws the line down its middle.
// across tells that the rule lies in a vertical list (the top and the bottom
// of a cell, which grows down from its origin); a left or right rule lies in a
// line, and grows up.
func styleRule(r *node.Rule, col color.Color, s BorderStyle, across bool) {
	var x1, y1, x2, y2, t float64
	if across {
		t = r.Height.ToPT()
		x1, x2, y1, y2 = 0, r.Width.ToPT(), -t/2, -t/2
	} else {
		t = r.Width.ToPT()
		x1, x2, y1, y2 = t/2, t/2, -r.Depth.ToPT(), r.Height.ToPT()
	}
	if s == BorderStyleDotted { // a round dot sticks out half the width
		if across {
			x1, x2 = x1+t/2, x2-t/2
		} else {
			y1, y2 = y1+t/2, y2-t/2
		}
	}
	r.Hide = true
	r.Pre = pdfdraw.New().Save().ColorStroking(col).String() + " " + StrokeOps(s, t, x1, y1, x2, y2)
	r.Post = pdfdraw.New().Restore().String()
}
