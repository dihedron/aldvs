package render

import "github.com/dihedron/aldvs/internal/mermaid/scene"

// The block diagram's shapes (shapes/composite.ts, shapes/blockArrow.ts).
// A block is positioned once the layout gave it a width.

func init() {
	shapes["composite"] = composite
	shapes["block_arrow"] = blockArrow
}

// composite is a block holding blocks: a frame of the size the layout gave
// it (rect.composite, styled as .node .cluster: the cluster colors faded).
func composite(r *renderer, n *nstate) *shape {
	var l *Label
	lw, lh := 0.0, 0.0
	if n.Label != "" {
		l = r.nodeLabel(n, false)
		lw, lh = l.W, l.H
	}
	w, h := lw+n.Padding, lh+n.Padding
	if n.Width != 0 {
		w, h = n.Width, n.Height
	}
	p := paint{Fill: r.sheet.clusterFill, Stroke: r.sheet.clusterStroke, Width: 1}
	p.Fill.A *= 0.5
	p.Stroke.A *= 0.2
	// Color themes paint each composite with its palette slot (genColor).
	if pal := r.sheet.palette; n.ColorIndex != nil && len(pal) > 0 {
		sl := pal[*n.ColorIndex%len(pal)]
		p.Stroke = sl.border
		if !sl.fill.IsNone() {
			p.Fill = sl.fill
		}
	}
	css, _ := nodeStyles(n.Node)
	s := newShape()
	s.add(scene.RectPath(-w/2, -h/2, w, h, n.Rx, n.Ry), p.withCSS(css...))
	if l != nil {
		s.addLabel(r, l, -l.W/2, -l.H/2)
	}
	s.intersect = intersectRect
	return s
}

// blockArrow is a block arrow: an arrow pointing in its directions, as wide
// as the layout made it when it spans columns.
func blockArrow(r *renderer, n *nstate) *shape {
	l := r.nodeLabel(n, false)
	h := l.H + 2*n.Padding
	mid := h / 2
	w := l.W + 2*mid + n.Padding
	if n.Width > w && n.WidthInColumns > 1 {
		w = n.Width
	}
	pts := arrowPoints(n.Directions, w, h, mid, n.Padding/2)
	s := newShape()
	s.add(poly(pts, -w/2, h/2), r.nodePaint(n, pPolygon))
	s.addLabel(r, l, -l.W/2, -l.H/2)
	s.intersect = polygonIntersect(pts)
	return s
}

// arrowPoints is getArrowPoints: the outline for the set of directions.
func arrowPoints(dirs []string, w, h, m, p float64) []P {
	set := map[string]bool{}
	for _, d := range dirs {
		switch d {
		case "x":
			set["right"], set["left"] = true, true
		case "y":
			set["up"], set["down"] = true, true
		default:
			set[d] = true
		}
	}
	key := ""
	for _, d := range []string{"right", "left", "up", "down"} {
		if set[d] {
			if key != "" {
				key += "|"
			}
			key += d
		}
	}
	switch key {
	case "right|left|up|down":
		return xy(0, 0, m, 0, w/2, 2*p, w-m, 0, w, 0, w, -h/3, w+2*p, -h/2, w, -2*h/3, w, -h, w-m, -h, w/2, -h-2*p, m, -h, 0, -h, 0, -2*h/3, -2*p, -h/2, 0, -h/3)
	case "right|left|up":
		return xy(m, 0, w-m, 0, w, -h/2, w-m, -h, m, -h, 0, -h/2)
	case "right|left|down":
		return xy(0, 0, m, -h, w-m, -h, w, 0)
	case "right|up|down":
		return xy(0, 0, w, -m, w, -h+m, 0, -h)
	case "left|up|down":
		return xy(w, 0, 0, -m, 0, -h+m, w, -h)
	case "right|left":
		return xy(m, 0, m, -p, w-m, -p, w-m, 0, w, -h/2, w-m, -h, w-m, -h+p, m, -h+p, m, -h, 0, -h/2)
	case "up|down":
		return xy(w/2, 0, 0, -p, m, -p, m, -h+p, 0, -h+p, w/2, -h, w, -h+p, w-m, -h+p, w-m, -p, w, -p)
	case "right|up":
		return xy(0, 0, w, -m, 0, -h)
	case "right|down":
		return xy(0, 0, w, 0, 0, -h)
	case "left|up":
		return xy(w, 0, 0, -m, w, -h)
	case "left|down":
		return xy(w, 0, 0, 0, w, -h)
	case "right":
		return xy(m, -p, m, -p, w-m, -p, w-m, 0, w, -h/2, w-m, -h, w-m, -h+p, m, -h+p, m, -h+p)
	case "left":
		return xy(m, 0, m, -p, w-m, -p, w-m, -h+p, m, -h+p, m, -h, 0, -h/2)
	case "up":
		return xy(m, -p, m, -h+p, 0, -h+p, w/2, -h, w, -h+p, w-m, -h+p, w-m, -p)
	case "down":
		return xy(w/2, 0, 0, -p, m, -p, m, -h+p, w-m, -h+p, w-m, -p, w, -p)
	}
	return xy(0, 0)
}

// xy are points from x, y pairs.
func xy(v ...float64) []P {
	pts := make([]P, len(v)/2)
	for i := range pts {
		pts[i] = P{X: v[2*i], Y: v[2*i+1]}
	}
	return pts
}
