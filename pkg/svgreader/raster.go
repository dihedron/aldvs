package svgreader

import (
	"fmt"
	"image"
	"math"
	"sort"
	"strconv"
	"strings"
)

// MaxRasterPixels is the most pixels Rasterize draws, so that a document
// cannot ask for a bitmap that exhausts memory.
const MaxRasterPixels = 16 << 20

// Rasterize draws the document as a bitmap of w by h pixels, scaled from its
// view box, on a transparent ground. It is made for a picture that stands in
// for the drawing in a program that cannot read SVG, not for the screen: it
// draws shapes, paths, fills, strokes with joins, caps and dashes, linear and
// radial gradients, the opacity of an element and of a group, and clip paths
// (shapes). It leaves out text; warn, if not nil, hears of what is left out.
func (doc *Document) Rasterize(w, h int, warn func(string)) (*image.NRGBA, error) {
	if w <= 0 || h <= 0 || w > MaxRasterPixels/h {
		return nil, fmt.Errorf("svgreader: a bitmap of %d by %d pixels", w, h)
	}
	reg := &rasterHost{shadings: map[string]ShadingRequest{}, alphas: map[string][2]float64{}, forms: map[string]string{}}
	if warn != nil && hasText(doc.Elements) {
		warn("SVG: text is not drawn in a bitmap")
	}
	stream := doc.RenderPDF(RenderOptions{Width: float64(w), Height: float64(h), ShadingRegistrar: reg, OpacityRegistrar: reg, Warn: warn})
	c := &canvas{w: w, h: h, pix: make([]float32, 4*w*h)}
	newInterpreter(c, reg).run(stream)
	return c.image(), nil
}

func hasText(es []Element) bool {
	for _, e := range es {
		switch e := e.(type) {
		case Text:
			return true
		case Group:
			if hasText(e.Children) {
				return true
			}
		}
	}
	return false
}

// rasterHost takes the registrations the renderer makes of gradients and
// alphas, and remembers them under their names for the interpreter.
type rasterHost struct {
	shadings map[string]ShadingRequest
	alphas   map[string][2]float64
	forms    map[string]string // the content of the groups, by name
}

func (h *rasterHost) RegisterShading(r ShadingRequest) string {
	n := "sh" + strconv.Itoa(len(h.shadings))
	h.shadings[n] = r
	return n
}
func (h *rasterHost) RegisterAlpha(f, s float64) string {
	n := "gs" + strconv.Itoa(len(h.alphas))
	h.alphas[n] = [2]float64{f, s}
	return n
}
func (h *rasterHost) BeginGroup() bool { return true }
func (h *rasterHost) EndGroup(content string, _ [4]float64) string {
	n := "fm" + strconv.Itoa(len(h.forms))
	h.forms[n] = content
	return n
}
func (h *rasterHost) RegisterGradientMask(GradientMask) string { return "" }

type pt struct{ x, y float64 }

// canvas is a premultiplied RGBA bitmap in floats.
type canvas struct {
	w, h int
	pix  []float32
	clip []float32 // the coverage of the clipping path at each pixel; nil: none
}

func (c *canvas) image() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	for i := 0; i < c.w*c.h; i++ {
		a := c.pix[4*i+3]
		if a <= 0 {
			continue
		}
		for k := 0; k < 3; k++ {
			img.Pix[4*i+k] = uint8(math.Min(255, math.Max(0, float64(c.pix[4*i+k]/a)*255+0.5)))
		}
		img.Pix[4*i+3] = uint8(math.Min(255, float64(a)*255+0.5))
	}
	return img
}

// paintFn gives the colour (not premultiplied) and alpha at a pixel.
type paintFn func(x, y int) (r, g, b, a float32)

func flat(r, g, b, a float64) paintFn {
	return func(int, int) (float32, float32, float32, float32) {
		return float32(r), float32(g), float32(b), float32(a)
	}
}

// fill paints the polygons with the paint, by the non-zero or the even-odd
// rule. Each pixel takes four sub-scanlines, and the exact width of the
// covered span on each, so that an edge is smooth.
func (c *canvas) fill(polys [][]pt, evenOdd bool, paint paintFn) {
	type edge struct {
		x0, y0, x1, y1 float64
		dir            int
	}
	var edges []edge
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, p := range polys {
		for i := range p {
			a, b := p[i], p[(i+1)%len(p)]
			if a.y == b.y || math.IsNaN(a.x+a.y+b.x+b.y) || math.IsInf(a.x+a.y+b.x+b.y, 0) {
				continue
			}
			e := edge{a.x, a.y, b.x, b.y, 1}
			if a.y > b.y {
				e = edge{b.x, b.y, a.x, a.y, -1}
			}
			edges = append(edges, e)
			minY, maxY = math.Min(minY, e.y0), math.Max(maxY, e.y1)
		}
	}
	if len(edges) == 0 {
		return
	}
	const sub = 4
	cov := make([]float32, c.w)
	type cross struct {
		x   float64
		dir int
	}
	var row []edge
	var xs []cross
	for y := max(0, int(math.Floor(minY))); y <= min(c.h-1, int(math.Floor(maxY))); y++ {
		row = row[:0]
		for _, e := range edges {
			if e.y1 > float64(y) && e.y0 < float64(y+1) {
				row = append(row, e)
			}
		}
		if len(row) == 0 {
			continue
		}
		clear(cov)
		touched := false
		for s := 0; s < sub; s++ {
			sy := float64(y) + (float64(s)+0.5)/sub
			xs = xs[:0]
			for _, e := range row {
				if e.y0 <= sy && sy < e.y1 {
					xs = append(xs, cross{e.x0 + (sy-e.y0)*(e.x1-e.x0)/(e.y1-e.y0), e.dir})
				}
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i].x < xs[j].x })
			wind := 0
			for i := 0; i+1 < len(xs); i++ {
				if evenOdd {
					wind ^= 1
				} else {
					wind += xs[i].dir
				}
				if wind == 0 {
					continue
				}
				a, b := math.Max(xs[i].x, 0), math.Min(xs[i+1].x, float64(c.w))
				if b <= a {
					continue
				}
				touched = true
				for x := int(a); x < c.w && float64(x) < b; x++ {
					cov[x] += float32((math.Min(b, float64(x+1)) - math.Max(a, float64(x))) / sub)
				}
			}
		}
		if !touched {
			continue
		}
		for x, v := range cov {
			if v <= 0 {
				continue
			}
			r, g, b, a := paint(x, y)
			a *= min(v, 1)
			if c.clip != nil {
				a *= c.clip[y*c.w+x]
			}
			if a <= 0 {
				continue
			}
			i := 4 * (y*c.w + x)
			inv := 1 - a
			c.pix[i] = r*a + c.pix[i]*inv
			c.pix[i+1] = g*a + c.pix[i+1]*inv
			c.pix[i+2] = b*a + c.pix[i+2]*inv
			c.pix[i+3] = a + c.pix[i+3]*inv
		}
	}
}

// ---- paths

type subpath struct {
	pts    []pt
	closed bool
}

type segment struct {
	op byte // m, l, c, h
	a  [6]float64
}

// flatten turns segments, in device coordinates, into polylines.
func flatten(segs []segment, tf func(x, y float64) pt) []subpath {
	var out []subpath
	var cur *subpath
	var last pt
	start := func(p pt) {
		out = append(out, subpath{pts: []pt{p}})
		cur = &out[len(out)-1]
		last = p
	}
	for _, s := range segs {
		switch s.op {
		case 'm':
			start(tf(s.a[0], s.a[1]))
		case 'l':
			if cur == nil {
				start(tf(s.a[0], s.a[1]))
				continue
			}
			last = tf(s.a[0], s.a[1])
			cur.pts = append(cur.pts, last)
		case 'c':
			if cur == nil {
				continue
			}
			p1, p2, p3 := tf(s.a[0], s.a[1]), tf(s.a[2], s.a[3]), tf(s.a[4], s.a[5])
			n := int(math.Ceil((dist(last, p1) + dist(p1, p2) + dist(p2, p3)) / 2))
			n = min(max(n, 4), 96)
			for i := 1; i <= n; i++ {
				t := float64(i) / float64(n)
				u := 1 - t
				cur.pts = append(cur.pts, pt{
					u*u*u*last.x + 3*u*u*t*p1.x + 3*u*t*t*p2.x + t*t*t*p3.x,
					u*u*u*last.y + 3*u*u*t*p1.y + 3*u*t*t*p2.y + t*t*t*p3.y})
			}
			last = p3
		case 'h':
			if cur != nil {
				cur.closed = true
				last = cur.pts[0]
				cur = nil
			}
		}
	}
	return out
}

func dist(a, b pt) float64 { return math.Hypot(a.x-b.x, a.y-b.y) }

func area(p []pt) float64 {
	s := 0.0
	for i := range p {
		q := p[(i+1)%len(p)]
		s += p[i].x*q.y - q.x*p[i].y
	}
	return s / 2
}

// positive returns the polygon wound so that its area is not negative, so
// that the pieces of a stroke add up under the non-zero rule.
func positive(p []pt) []pt {
	if area(p) < 0 {
		for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
			p[i], p[j] = p[j], p[i]
		}
	}
	return p
}

func circle(c pt, r float64) []pt {
	n := min(max(int(r*4), 8), 48)
	p := make([]pt, n)
	for i := range p {
		a := 2 * math.Pi * float64(i) / float64(n)
		p[i] = pt{c.x + r*math.Cos(a), c.y + r*math.Sin(a)}
	}
	return p
}

const maxDashSegments = 100_000

// dashed cuts polylines into the pieces the dash array leaves.
func dashed(sp []subpath, dashes []float64, offset float64) []subpath {
	if math.IsNaN(offset) || math.IsInf(offset, 0) {
		return sp
	}
	total := 0.0
	for _, d := range dashes {
		if d < 0 || math.IsNaN(d) || math.IsInf(d, 0) {
			return sp
		}
		total += d
	}
	if total < 1e-3 || math.IsInf(total, 0) {
		return sp
	}
	if len(dashes)%2 == 1 {
		dashes = append(dashes, dashes...)
		total *= 2
	}
	var out []subpath
	for _, s := range sp {
		pts := s.pts
		if s.closed {
			pts = append(append([]pt(nil), pts...), pts[0])
		}
		idx, left := 0, 0.0
		off := math.Mod(offset, total)
		if off < 0 {
			off += total
		}
		for off >= dashes[idx] && off > 0 {
			off -= dashes[idx]
			idx = (idx + 1) % len(dashes)
		}
		left = dashes[idx] - off
		on := idx%2 == 0
		var cur []pt
		if on && len(pts) > 0 {
			cur = []pt{pts[0]}
		}
		for i := 0; i+1 < len(pts); i++ {
			a, b := pts[i], pts[i+1]
			l := dist(a, b)
			if math.IsNaN(l) || math.IsInf(l, 0) || l == 0 {
				continue
			}
			pos := 0.0
			for l-pos > left {
				if len(out) >= maxDashSegments {
					return sp
				}
				nextPos := pos + left
				if nextPos <= pos {
					return sp
				}
				pos = nextPos
				t := pos / l
				p := pt{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t}
				if on {
					out = append(out, subpath{pts: append(cur, p)})
					cur = nil
				} else {
					cur = []pt{p}
				}
				on = !on
				idx = (idx + 1) % len(dashes)
				left = dashes[idx]
				if left == 0 { // a zero dash is a point
					left = 1e-9
				}
			}
			left -= l - pos
			if on {
				cur = append(cur, b)
			}
		}
		if on && len(cur) > 1 {
			out = append(out, subpath{pts: cur})
		}
	}
	return out
}

// strokePolys makes the outline of a stroke of half-width hw as polygons
// that overlap, all wound the same way. join and cap are 0, 1, 2 as in PDF.
func strokePolys(sp []subpath, hw float64, join, cap int) [][]pt {
	var out [][]pt
	for _, s := range sp {
		var pts []pt
		for _, p := range s.pts { // drop points that repeat
			if len(pts) == 0 || dist(p, pts[len(pts)-1]) > 1e-9 {
				pts = append(pts, p)
			}
		}
		if s.closed && len(pts) > 1 && dist(pts[0], pts[len(pts)-1]) < 1e-9 {
			pts = pts[:len(pts)-1]
		}
		if len(pts) == 1 {
			switch p := pts[0]; cap {
			case 1:
				out = append(out, positive(circle(p, hw)))
			case 2:
				out = append(out, []pt{{p.x - hw, p.y - hw}, {p.x + hw, p.y - hw}, {p.x + hw, p.y + hw}, {p.x - hw, p.y + hw}})
			}
			continue
		}
		n := len(pts)
		segs := n - 1
		if s.closed {
			segs = n
		}
		unit := func(i int) (dx, dy float64) {
			a, b := pts[i%n], pts[(i+1)%n]
			l := dist(a, b)
			return (b.x - a.x) / l, (b.y - a.y) / l
		}
		for i := 0; i < segs; i++ {
			a, b := pts[i%n], pts[(i+1)%n]
			dx, dy := unit(i)
			nx, ny := -dy*hw, dx*hw
			ea, eb := a, b
			if !s.closed && cap == 2 {
				if i == 0 {
					ea = pt{a.x - dx*hw, a.y - dy*hw}
				}
				if i == segs-1 {
					eb = pt{b.x + dx*hw, b.y + dy*hw}
				}
			}
			out = append(out, positive([]pt{{ea.x + nx, ea.y + ny}, {eb.x + nx, eb.y + ny}, {eb.x - nx, eb.y - ny}, {ea.x - nx, ea.y - ny}}))
		}
		joins := n - 2
		first := 1
		if s.closed {
			joins, first = n, 0
		}
		for k := 0; k < joins; k++ {
			i := first + k
			v := pts[i%n]
			d1x, d1y := unit((i - 1 + n) % n)
			d2x, d2y := unit(i % n)
			if join == 1 {
				out = append(out, positive(circle(v, hw)))
				continue
			}
			cross := d1x*d2y - d1y*d2x
			if math.Abs(cross) < 1e-9 && d1x*d2x+d1y*d2y > 0 {
				continue // straight on
			}
			s := -1.0 // the outer side of the turn
			if cross < 0 {
				s = 1
			}
			a := pt{v.x + s*-d1y*hw, v.y + s*d1x*hw}
			b := pt{v.x + s*-d2y*hw, v.y + s*d2x*hw}
			poly := []pt{v, a, b}
			if join == 0 {
				cosHalf := math.Sqrt((1 + d1x*d2x + d1y*d2y) / 2) // miter length is hw/cosHalf
				if cosHalf > 0.25 {                               // miter limit 4
					mx, my := (a.x+b.x)/2-v.x, (a.y+b.y)/2-v.y
					l := math.Hypot(mx, my)
					if l > 1e-9 {
						k := hw / cosHalf / l
						poly = []pt{v, a, {v.x + mx*k, v.y + my*k}, b}
					}
				}
			}
			out = append(out, positive(poly))
		}
		if !s.closed && cap == 1 {
			out = append(out, positive(circle(pts[0], hw)), positive(circle(pts[n-1], hw)))
		}
	}
	return out
}

// ---- gradients

func gradientPaint(req ShadingRequest, alpha float64) paintFn {
	g := req.Gradient
	m := req.CTM.Multiply(g.GradientTransform)
	inv, ok := m.Inverse()
	if !ok || len(g.Stops) == 0 {
		return flat(0, 0, 0, 0)
	}
	stops := append([]GradientStop(nil), g.Stops...)
	sort.SliceStable(stops, func(i, j int) bool { return stops[i].Offset < stops[j].Offset })
	at := func(t float64) (r, gg, b, a float64) {
		t = math.Min(1, math.Max(0, t))
		if t <= stops[0].Offset {
			s := stops[0]
			return s.Color.R, s.Color.G, s.Color.B, s.StopOpacity
		}
		for i := 1; i < len(stops); i++ {
			if t <= stops[i].Offset {
				p, q := stops[i-1], stops[i]
				u := 0.0
				if q.Offset > p.Offset {
					u = (t - p.Offset) / (q.Offset - p.Offset)
				}
				return p.Color.R + (q.Color.R-p.Color.R)*u, p.Color.G + (q.Color.G-p.Color.G)*u,
					p.Color.B + (q.Color.B-p.Color.B)*u, p.StopOpacity + (q.StopOpacity-p.StopOpacity)*u
			}
		}
		s := stops[len(stops)-1]
		return s.Color.R, s.Color.G, s.Color.B, s.StopOpacity
	}
	return func(px, py int) (float32, float32, float32, float32) {
		x, y := inv.TransformPoint(float64(px)+0.5, -(float64(py) + 0.5))
		var t float64
		if g.Radial {
			t = radialT(g, x, y)
		} else {
			dx, dy := g.X2-g.X1, g.Y2-g.Y1
			if l := dx*dx + dy*dy; l > 0 {
				t = ((x-g.X1)*dx + (y-g.Y1)*dy) / l
			}
		}
		r, gg, b, a := at(t)
		return float32(r), float32(gg), float32(b), float32(a * alpha)
	}
}

// radialT is the offset of the point on the two-circle gradient from the focal
// circle (offset 0) to the end circle (offset 1).
func radialT(g *Gradient, x, y float64) float64 {
	cdx, cdy, dr := g.CX-g.FX, g.CY-g.FY, g.R-g.FR
	px, py := x-g.FX, y-g.FY
	a := cdx*cdx + cdy*cdy - dr*dr
	b := px*cdx + py*cdy + g.FR*dr
	c := px*px + py*py - g.FR*g.FR
	if math.Abs(a) < 1e-12 {
		if b == 0 {
			return 0
		}
		return c / (2 * b)
	}
	disc := b*b - a*c
	if disc < 0 {
		return 1
	}
	s := math.Sqrt(disc)
	t1, t2 := (b+s)/a, (b-s)/a
	if t1 < t2 {
		t1, t2 = t2, t1
	}
	if g.FR+t1*dr >= 0 {
		return t1
	}
	return t2
}

// ---- the content stream

type gstate struct {
	ctm            Matrix
	fill, stroke   [3]float64
	lw             float64
	cap, join      int
	dash           []float64
	doff           float64
	fillA, strokeA float64
	pattern        *ShadingRequest
	clip           []float32 // never changed once made: a state keeps the slice it had
}

type interpreter struct {
	c     *canvas
	host  *rasterHost
	gs    gstate
	stack []gstate
	path  []segment
	cur   [2]float64
	clipW int // 0: none pending; 1: non-zero; 2: even-odd (the W or W* before the next n)
	depth int // the nesting of groups
}

func newInterpreter(c *canvas, h *rasterHost) *interpreter {
	return &interpreter{c: c, host: h, gs: gstate{ctm: Identity(), lw: 1, fillA: 1, strokeA: 1}}
}

// run reads the operators of the content stream the renderer writes: the
// graphics state (q, Q, cm, w, J, j, d, gs), colours (rg, RG, cs, scn), paths
// (m, l, c, h, re) and painting (f, f*, B, B*, S, n).
func (in *interpreter) run(stream string) {
	for _, line := range strings.Split(stream, "\n") {
		toks := strings.Fields(strings.NewReplacer("[", " [ ", "]", " ] ").Replace(line))
		var ops []string
		for i := 0; i < len(toks); i++ {
			t := toks[i]
			if t == "[" { // a dash array
				j := i + 1
				var arr []float64
				for ; j < len(toks) && toks[j] != "]"; j++ {
					v, _ := strconv.ParseFloat(toks[j], 64)
					arr = append(arr, v)
				}
				in.gs.dash = arr
				ops = ops[:0]
				i = j
				continue
			}
			if _, err := strconv.ParseFloat(t, 64); err == nil || strings.HasPrefix(t, "/") {
				ops = append(ops, t)
				continue
			}
			in.op(t, ops)
			ops = ops[:0]
		}
	}
}

func nums(ops []string) []float64 {
	var v []float64
	for _, o := range ops {
		if f, err := strconv.ParseFloat(o, 64); err == nil {
			v = append(v, f)
		}
	}
	return v
}

func (in *interpreter) op(name string, ops []string) {
	v := nums(ops)
	switch name {
	case "q":
		in.stack = append(in.stack, in.gs)
	case "Q":
		if n := len(in.stack); n > 0 {
			in.gs, in.stack = in.stack[n-1], in.stack[:n-1]
		}
	case "cm":
		if len(v) == 6 {
			in.gs.ctm = in.gs.ctm.Multiply(Matrix{v[0], v[1], v[2], v[3], v[4], v[5]})
		}
	case "w":
		if len(v) == 1 {
			in.gs.lw = v[0]
		}
	case "J":
		if len(v) == 1 {
			in.gs.cap = int(v[0])
		}
	case "j":
		if len(v) == 1 {
			in.gs.join = int(v[0])
		}
	case "d":
		if len(v) == 1 {
			in.gs.doff = v[0]
		}
	case "rg":
		if len(v) == 3 {
			in.gs.fill, in.gs.pattern = [3]float64{v[0], v[1], v[2]}, nil
		}
	case "RG":
		if len(v) == 3 {
			in.gs.stroke = [3]float64{v[0], v[1], v[2]}
		}
	case "gs":
		if len(ops) == 1 {
			if a, ok := in.host.alphas[strings.TrimPrefix(ops[0], "/")]; ok {
				in.gs.fillA, in.gs.strokeA = a[0], a[1]
			}
		}
	case "scn":
		if len(ops) == 1 {
			if r, ok := in.host.shadings[strings.TrimPrefix(ops[0], "/")]; ok {
				in.gs.pattern = &r
			}
		}
	case "m", "l":
		if len(v) == 2 {
			in.path = append(in.path, segment{op: name[0], a: [6]float64{v[0], v[1]}})
			in.cur = [2]float64{v[0], v[1]}
		}
	case "c":
		if len(v) == 6 {
			in.path = append(in.path, segment{op: 'c', a: [6]float64{v[0], v[1], v[2], v[3], v[4], v[5]}})
			in.cur = [2]float64{v[4], v[5]}
		}
	case "h":
		in.path = append(in.path, segment{op: 'h'})
	case "re":
		if len(v) == 4 {
			x, y, w, h := v[0], v[1], v[2], v[3]
			in.path = append(in.path,
				segment{op: 'm', a: [6]float64{x, y}}, segment{op: 'l', a: [6]float64{x + w, y}},
				segment{op: 'l', a: [6]float64{x + w, y + h}}, segment{op: 'l', a: [6]float64{x, y + h}}, segment{op: 'h'})
		}
	case "f", "F":
		in.paint(true, false, false)
	case "f*":
		in.paint(true, false, true)
	case "B":
		in.paint(true, true, false)
	case "B*":
		in.paint(true, true, true)
	case "S":
		in.paint(false, true, false)
	case "W":
		in.clipW = 1
	case "W*":
		in.clipW = 2
	case "n":
		in.endPath()
	case "Do":
		if len(ops) == 1 {
			in.group(strings.TrimPrefix(ops[0], "/"))
		}
	}
}

// endPath ends a path with no painting: the clipping path it makes, if W
// came before, is intersected with the clip of the state.
func (in *interpreter) endPath() {
	defer func() { in.path, in.clipW = nil, 0 }()
	if in.clipW == 0 {
		return
	}
	ctm := in.gs.ctm
	sp := flatten(in.path, func(x, y float64) pt {
		X, Y := ctm.TransformPoint(x, y)
		return pt{X, -Y}
	})
	var polys [][]pt
	for _, s := range sp {
		if len(s.pts) > 2 {
			polys = append(polys, s.pts)
		}
	}
	scratch := &canvas{w: in.c.w, h: in.c.h, pix: make([]float32, 4*in.c.w*in.c.h)}
	scratch.fill(polys, in.clipW == 2, flat(0, 0, 0, 1))
	mask := make([]float32, in.c.w*in.c.h)
	for i := range mask {
		mask[i] = scratch.pix[4*i+3]
		if in.gs.clip != nil {
			mask[i] *= in.gs.clip[i]
		}
	}
	in.gs.clip = mask
}

// group paints a group (a form) on a canvas of its own and puts it on the
// page with the opacity the state has, so that the children are one object (the
// clip was applied while the children were painted).
func (in *interpreter) group(name string) {
	content, ok := in.host.forms[name]
	if !ok || in.depth > 16 {
		return
	}
	layer := &canvas{w: in.c.w, h: in.c.h, pix: make([]float32, 4*in.c.w*in.c.h)}
	sub := newInterpreter(layer, in.host)
	sub.gs, sub.depth = in.gs, in.depth+1
	sub.gs.fillA, sub.gs.strokeA = 1, 1
	sub.run(content)
	a := float32(in.gs.fillA)
	for y := 0; y < in.c.h; y++ {
		for x := 0; x < in.c.w; x++ {
			i := 4 * (y*in.c.w + x)
			sa := layer.pix[i+3] * a
			if layer.pix[i+3] <= 0 {
				continue
			}
			k := sa / layer.pix[i+3] // the layer is premultiplied: scale all four
			inv := 1 - sa
			for c := 0; c < 3; c++ {
				in.c.pix[i+c] = layer.pix[i+c]*k + in.c.pix[i+c]*inv
			}
			in.c.pix[i+3] = sa + in.c.pix[i+3]*inv
		}
	}
}

func (in *interpreter) paint(fill, stroke, evenOdd bool) {
	defer func() { in.path = nil }()
	in.c.clip = in.gs.clip
	ctm := in.gs.ctm
	tf := func(x, y float64) pt {
		X, Y := ctm.TransformPoint(x, y)
		return pt{X, -Y} // the stream is y up from the top of the picture
	}
	sp := flatten(in.path, tf)
	if fill {
		var polys [][]pt
		for _, s := range sp {
			if len(s.pts) > 2 {
				polys = append(polys, s.pts)
			}
		}
		paint := flat(in.gs.fill[0], in.gs.fill[1], in.gs.fill[2], in.gs.fillA)
		if in.gs.pattern != nil {
			paint = gradientPaint(*in.gs.pattern, in.gs.fillA)
		}
		in.c.fill(polys, evenOdd, paint)
	}
	if stroke && in.gs.lw > 0 {
		scale := math.Sqrt(math.Abs(ctm[0]*ctm[3] - ctm[1]*ctm[2]))
		if len(in.gs.dash) > 0 {
			d := make([]float64, len(in.gs.dash))
			for i, x := range in.gs.dash {
				d[i] = x * scale
			}
			sp = dashed(sp, d, in.gs.doff*scale)
		}
		polys := strokePolys(sp, in.gs.lw*scale/2, in.gs.join, in.gs.cap)
		in.c.fill(polys, false, flat(in.gs.stroke[0], in.gs.stroke[1], in.gs.stroke[2], in.gs.strokeA))
	}
}
