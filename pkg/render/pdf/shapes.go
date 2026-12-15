package pdf

import (
	"fmt"
	"math"
	"strings"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/color"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

// kappa is the distance of a Bézier control point from the end of a quarter
// circle, in radii: 4/3 tan(π/8).
const kappa = 0.5522847498

// barShape is the bar of a rounded admonition: a stroke with round caps along
// the left side, inside the border.
type barShape struct {
	color *color.Color
	t, g  float64 // thickness, and distance from the inner edge of the border
	arc   float64 // degrees the bar wraps round each corner
	right bool    // the bar is along the right side (a right to left document)
}

// shape is the look of a box with rounded corners, in points.
type shape struct {
	radius  float64
	border  float64
	borderC *color.Color
	bg      *color.Color
	bar     *barShape
	style   frontend.BorderStyle // solid unless it is a patterned or a double line
}

// pathBuilder writes a path with y growing upward: the shape is drawn in a
// box whose top left corner is the origin and whose body lies below it.
type pathBuilder struct{ sb strings.Builder }

func (p *pathBuilder) op(format string, a ...any) {
	fmt.Fprintf(&p.sb, format+"\n", a...)
}

func (p *pathBuilder) move(x, y float64) { p.op("%.3f %.3f m", x, -y) }
func (p *pathBuilder) line(x, y float64) { p.op("%.3f %.3f l", x, -y) }
func (p *pathBuilder) curve(x1, y1, x2, y2, x3, y3 float64) {
	p.op("%.3f %.3f %.3f %.3f %.3f %.3f c", x1, -y1, x2, -y2, x3, -y3)
}

// roundRect closes a path round the box x, y, w, h; r holds the radius of
// the corners clockwise from the top left (0 is a square corner).
func (p *pathBuilder) roundRect(x, y, w, h float64, r [4]float64) {
	p.move(x+r[0], y)
	p.line(x+w-r[1], y)
	if r[1] > 0 {
		k := r[1] * kappa
		p.curve(x+w-r[1]+k, y, x+w, y+r[1]-k, x+w, y+r[1])
	}
	p.line(x+w, y+h-r[2])
	if r[2] > 0 {
		k := r[2] * kappa
		p.curve(x+w, y+h-r[2]+k, x+w-r[2]+k, y+h, x+w-r[2], y+h)
	}
	p.line(x+r[3], y+h)
	if r[3] > 0 {
		k := r[3] * kappa
		p.curve(x+r[3]-k, y+h, x, y+h-r[3]+k, x, y+h-r[3])
	}
	p.line(x, y+r[0])
	if r[0] > 0 {
		k := r[0] * kappa
		p.curve(x, y+r[0]-k, x+r[0]-k, y, x+r[0], y)
	}
	p.op("h")
}

func rgbOp(c *color.Color, op string) string {
	return fmt.Sprintf("%.4f %.4f %.4f %s", c.R, c.G, c.B, op)
}

// corners is the radii of the four corners, 0 where the box is open.
func corners(r float64, openTop, openBottom bool) [4]float64 {
	c := [4]float64{r, r, r, r}
	if openTop {
		c[0], c[1] = 0, 0
	}
	if openBottom {
		c[2], c[3] = 0, 0
	}
	return c
}

// draw returns the operators that paint the box, w by h points, behind its
// content. A box that goes on over a page break is open there: no corners and
// no line, and the bar runs to the edge.
func (s shape) draw(w, h float64, openTop, openBottom bool) string {
	var p pathBuilder
	const over = 8 // how far a path runs past an open edge, clipped away
	y0, y1 := 0.0, h
	if openTop {
		y0 -= over + s.border
	}
	if openBottom {
		y1 += over + s.border
	}
	r := math.Min(s.radius, math.Min(w, h)/2)
	p.op("q")
	p.op("0 0 %.3f %.3f re W n", w, -h) // clip to the box (y grows upward here)
	if s.bg != nil {
		p.op("%s", rgbOp(s.bg, "rg"))
		p.roundRect(0, y0, w, y1-y0, corners(r, openTop, openBottom))
		p.op("f")
	}
	switch {
	case s.border > 0 && s.borderC != nil && s.style >= frontend.BorderStyleDashed:
		s.stroke(&p, w, y0, y1, r, openTop, openBottom)
	case s.border > 0 && s.borderC != nil:
		p.op("%s", rgbOp(s.borderC, "rg"))
		p.roundRect(0, y0, w, y1-y0, corners(r, openTop, openBottom))
		in := math.Max(r-s.border, 0)
		inTop := y0
		if !openTop {
			inTop += s.border
		}
		inBottom := y1
		if !openBottom {
			inBottom -= s.border
		}
		if w > 2*s.border && inBottom > inTop {
			p.roundRect(s.border, inTop, w-2*s.border, inBottom-inTop, corners(in, openTop, openBottom))
		}
		p.op("f*")
	}
	if s.bar != nil {
		if s.bar.right { // the same bar, mirrored about the middle of the box
			p.op("q -1 0 0 1 %.3f 0 cm", w)
		}
		s.drawBar(&p, w, h, r, openTop, openBottom)
		if s.bar.right {
			p.op("Q")
		}
	}
	p.op("Q")
	return p.sb.String()
}

// stroke draws the line of a box whose style is a pattern or a double line:
// the path runs along the middle of the line (a double one: along the middle
// of each of its two), which is the border's width thick, with the dash array
// of the style. The sides that run over a page break are outside the clip.
func (s shape) stroke(p *pathBuilder, w, y0, y1, r float64, openTop, openBottom bool) {
	p.op("%s", rgbOp(s.borderC, "RG"))
	ring := func(width, inset float64, st frontend.BorderStyle) {
		dash, round := frontend.BorderPattern(st, width)
		p.op("%.3f w", width)
		if dash == nil {
			p.op("[] 0 d 0 J")
		} else {
			parts := make([]string, len(dash))
			for i, d := range dash {
				parts[i] = fmt.Sprintf("%.3f", d)
			}
			p.op("[%s] 0 d %d J", strings.Join(parts, " "), map[bool]int{true: 1}[round])
		}
		top, bottom := y0, y1
		if !openTop {
			top += inset
		}
		if !openBottom {
			bottom -= inset
		}
		p.roundRect(inset, top, w-2*inset, bottom-top, corners(math.Max(r-inset, 0), openTop, openBottom))
		p.op("S")
	}
	if s.style == frontend.BorderStyleDouble {
		t := s.border / 3
		ring(t, t/2, frontend.BorderStyleSolid)
		ring(t, s.border-t/2, frontend.BorderStyleSolid)
		return
	}
	ring(s.border, s.border/2, s.style)
}

// barFits reports whether the round bar fits in a corner of radius r: the
// circle its axis follows must be wider than the bar's own cap.
func (b *barShape) barFits(border, r float64) bool {
	return r-(border+b.g+b.t/2) >= b.t/2
}

// drawBar strokes the bar. Its axis is at a = border + g + t/2 from the
// outer edge, and runs from r below the top to r above the bottom, which is
// where the circle of radius r-a about the corner's centre touches it; arc
// degrees on, it follows that circle, so the end of the bar is concentric
// with the corner.
func (s shape) drawBar(p *pathBuilder, w, h, r float64, openTop, openBottom bool) {
	b := s.bar
	a := s.border + b.g + b.t/2
	round := b.barFits(s.border, r)
	arc := 0.0
	if round {
		arc = math.Min(b.arc, 45) * math.Pi / 180
	}
	rad := r - a // radius of the circle the arc follows
	p.op("%s", rgbOp(b.color, "RG"))
	p.op("%.3f w", b.t)
	if round {
		p.op("1 J")
	} else {
		p.op("0 J")
	}
	top, bottom := r, h-r
	if openTop {
		top = -b.t
	}
	if openBottom {
		bottom = h + b.t
	}
	if !openTop && arc > 0 {
		sx, sy := r-rad*math.Cos(arc), r-rad*math.Sin(arc)
		p.move(sx, sy)
		k := 4.0 / 3 * math.Tan(arc/4) * rad
		p.curve(sx-k*math.Sin(arc), sy+k*math.Cos(arc), a, top-k, a, top)
	} else {
		p.move(a, top)
	}
	if !openBottom && arc > 0 {
		p.line(a, bottom)
		ex, ey := r-rad*math.Cos(arc), h-r+rad*math.Sin(arc)
		k := 4.0 / 3 * math.Tan(arc/4) * rad
		p.curve(a, bottom+k, ex-k*math.Sin(arc), ey-k*math.Cos(arc), ex, ey)
	} else {
		p.line(a, bottom)
	}
	p.op("S")
}

// ops is the shape as a function of the size of the cell, the form the
// table cell takes.
func (s shape) ops(w, h bag.ScaledPoint, openTop, openBottom bool) string {
	return s.draw(w.ToPT(), h.ToPT(), openTop, openBottom)
}
