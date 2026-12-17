// Package c4 is mermaid's C4 diagram (diagrams/c4): people, systems,
// containers and components in rows inside nested boundaries, with
// relations drawn straight (the first) or curved between them. The
// elements are the unified renderer's shapes with a C4 label; the rows,
// the boundaries and the relations are c4Renderer's.
package c4

import (
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/style"
	"github.com/dihedron/aldvs/internal/mermaid/text"
)

func init() { diagram.Register("c4", Render) }

// screenWidth is screen.availWidth, past which mermaid.js starts a new row
// of shapes: the browser's screen. 800, headless Chrome's, which also keeps
// a diagram narrow enough for a page.
const screenWidth = 800

// conf is c4Renderer's conf: the c4 configuration.
type conf struct {
	marginX, marginY, shapeMargin, shapePadding float64
	width, nextLinePaddingX                     float64
	wrap                                        bool
	boundary, message                           tfont
	cfg                                         func(string) (string, bool)
}

type tfont struct {
	family string
	size   float64
	weight int
}

func (f tfont) style() text.Style {
	return text.Style{Family: f.family, Size: f.size, Weight: f.weight}
}

func weight(v string) int {
	if v == "bold" || v == "700" {
		return 700
	}
	return 400
}

func newConf(ctx *diagram.Context) conf {
	c := ctx.Config
	num := func(k string, def float64) float64 { return c.Num("c4."+k, def) }
	font := func(prefix string, size float64) tfont {
		f := tfont{c.Str("c4."+prefix+"FontFamily", `"Open Sans", sans-serif`), num(prefix+"FontSize", size),
			weight(c.Str("c4."+prefix+"FontWeight", "normal"))}
		// setConf: c4.fontFamily, fontSize and fontWeight are the messages'
		// (and the elements'), not the boundaries'.
		if prefix == "message" {
			if v := c.Str("c4.fontFamily", ""); v != "" {
				f.family = v
			}
			if v := num("fontSize", 0); v != 0 {
				f.size = v
			}
			if v := c.Str("c4.fontWeight", ""); v != "" {
				f.weight = weight(v)
			}
		}
		return f
	}
	return conf{
		marginX: num("diagramMarginX", 50), marginY: num("diagramMarginY", 10),
		shapeMargin: num("c4ShapeMargin", 50), shapePadding: num("c4ShapePadding", 20),
		width: num("width", 216), nextLinePaddingX: num("nextLinePaddingX", 0),
		wrap:     c.Bool("c4.wrap", true),
		boundary: font("boundary", 14), message: font("message", 12),
		cfg: func(k string) (string, bool) {
			v := c.Get("c4." + k)
			if v == nil {
				return "", false
			}
			return fmt.Sprint(v), true
		},
	}
}

// Render parses and draws a C4 diagram.
func Render(code string, ctx *diagram.Context) (*scene.Scene, error) {
	d, err := Parse(code, ctx.Config.Bool("wrap", false))
	if err != nil {
		return nil, err
	}
	r := &renderer{ctx: ctx, d: d, c: newConf(ctx), placed: map[string]*render.Placed{}}
	return r.draw()
}

type renderer struct {
	ctx    *diagram.Context
	d      *Diagram
	c      conf
	placed map[string]*render.Placed
	// boxes are the boundaries drawn, by alias, with their texts' offsets.
	boxes      map[string]*bbox
	drawn      []*bbox
	maxX, maxY float64
}

// bbox is a boundary as laid out.
type bbox struct {
	e          *Element
	x, y, w, h float64
	label      texts
	typ, descr texts
}

// texts is a laid out text (calcC4ShapeTextWH): its lines, size and where
// it sits below the boundary's top.
type texts struct {
	lines []string
	w, h  float64
	y     float64
	font  tfont
}

var lineBreak = regexp.MustCompile(`(?i)<br\s*/?>`)

// dims is calculateTextDimensions: the widest line's width and the lines'
// heights, each rounded, as getBBox measures them.
func (r *renderer) dims(s string, f tfont) (float64, float64) {
	st := f.style()
	a, d := r.ctx.Fonts.Extents(st)
	w, h := 0.0, 0.0
	for _, l := range lineBreak.Split(s, -1) {
		left, right := r.ctx.Fonts.Ink(collapse(l), st) // getBBox: advance and ink
		w = math.Max(w, right-left)
		h += math.Round(a + d)
	}
	return math.Round(w), h
}

// measure is calcC4ShapeTextWH: lines broken at <br>, or wrapped at
// limit (wrapLabel) when the element and the configuration wrap.
func (r *renderer) measure(s string, f tfont, wrap bool, limit float64) texts {
	t := texts{font: f}
	if wrap {
		s = r.wrapLabel(s, limit, f)
		t.lines = lineBreak.Split(s, -1)
		t.w = limit
		_, t.h = r.dims(s, f)
		return t
	}
	t.lines = lineBreak.Split(s, -1)
	for _, l := range t.lines {
		w, h := r.dims(l, f)
		t.w = math.Max(t.w, w)
		t.h += h
	}
	return t
}

// wrapLabel is mermaid's wrapLabel: words fill lines up to maxWidth, a word
// too long for a line is broken with hyphens.
func (r *renderer) wrapLabel(label string, maxWidth float64, f tfont) string {
	if label == "" || lineBreak.MatchString(label) {
		return label
	}
	width := func(s string) float64 { w, _ := r.dims(s, f); return w }
	var lines []string
	next := ""
	words := strings.FieldsFunc(label, func(r rune) bool { return r == ' ' })
	for i, w := range words {
		wl, nl := width(w+" "), width(next)
		switch {
		case wl > maxWidth:
			cur := ""
			lines = append(lines, next)
			rs := []rune(w)
			for j, ch := range rs {
				c := cur + string(ch)
				if width(c) >= maxWidth {
					if j == len(rs)-1 {
						lines = append(lines, c)
					} else {
						lines = append(lines, c+"-")
					}
					cur = ""
				} else {
					cur = c
				}
			}
			next = cur
		case nl+wl >= maxWidth:
			lines = append(lines, next)
			next = w
		case next == "":
			next = w
		default:
			next += " " + w
		}
		if i == len(words)-1 {
			lines = append(lines, next)
		}
	}
	out := lines[:0]
	for _, l := range lines {
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "<br/>")
}

var spaces = regexp.MustCompile(`[ \t\r\n]+`)

// collapse is SVG text's white space handling.
func collapse(s string) string { return strings.TrimSpace(spaces.ReplaceAllString(s, " ")) }

func (r *renderer) children(parent string) (elements, boundaries []*Element) {
	for _, e := range r.d.Elements {
		if e.ParentBoundary == parent {
			elements = append(elements, e)
		}
	}
	for _, b := range r.d.Boundaries {
		if b.ParentBoundary == parent {
			boundaries = append(boundaries, b)
		}
	}
	return elements, boundaries
}

// reachable lists the elements drawInsideBoundary reaches, in its order
// (not those of a boundary placed inside itself: no path reaches them).
func (r *renderer) reachable(parent string, depth int, out *[]*Element) error {
	if depth > maxDepth {
		return fmt.Errorf("c4: boundaries nested deeper than %d", maxDepth)
	}
	_, bs := r.children(parent)
	for _, b := range bs {
		els, _ := r.children(b.Alias)
		*out = append(*out, els...)
		if err := r.reachable(b.Alias, depth+1, out); err != nil {
			return err
		}
	}
	return nil
}

func (r *renderer) draw() (*scene.Scene, error) {
	var els []*Element
	if err := r.reachable("", 0, &els); err != nil {
		return nil, err
	}
	data := &render.Data{DiagramType: "c4"}
	for _, e := range els {
		data.Nodes = append(data.Nodes, r.node(e))
	}
	var layoutErr error
	place := func(nodes []*render.Placed) error {
		for _, p := range nodes {
			r.placed[p.ID] = p
		}
		layoutErr = r.layout()
		return layoutErr
	}
	sc, err := render.Render(data, r.ctx, render.Options{Place: place})
	if err != nil {
		return nil, err
	}
	items := append([]scene.Item(nil), sc.Items...)
	for _, b := range r.drawn {
		items = append(items, r.drawBoundary(b)...)
	}
	rels, err := r.drawRels()
	if err != nil {
		return nil, err
	}
	items = append(items, rels...)
	c := r.c
	boxW := r.maxX - c.marginX
	boxH := r.maxY - c.marginY
	w, h := boxW+2*c.marginX, boxH+2*c.marginY
	extra := 0.0
	if r.d.Title != "" {
		extra = 60
		items = append(items, &scene.Text{X: boxW/2 - 4*c.marginX, Y: c.marginY + c.marginY,
			Family: r.ctx.Theme.Get("fontFamily"), Size: style.Px(r.ctx.Theme.Get("fontSize"), 16),
			Color: style.Color(r.ctx.Theme.Get("textColor")), Runs: []scene.Span{{Text: collapse(r.d.Title)}}})
	}
	return &scene.Scene{ViewBox: scene.Rect{X: 0, Y: -(c.marginY + extra), W: w, H: h + extra}, Items: items}, nil
}

// shapeKeywords are SHAPE_KEYWORDS: the shapes a $shape, $sprite or tag
// may name.
var shapeKeywords = map[string]string{
	"person": "person", "box": "rounded", "rounded": "rounded", "cylinder": "cylinder",
	"database": "cylinder", "db": "cylinder", "queue": "h-cyl", "pipe": "h-cyl", "component": "fr-rect",
}

func keywordShape(v string) string { return shapeKeywords[strings.ToLower(v)] }

// nodeShape is resolveNodeShape.
func nodeShape(e *Element) string {
	for _, k := range []string{"shape", "sprite"} {
		if v, ok := e.Value(k); ok {
			if s := keywordShape(v); s != "" {
				return s
			}
		}
	}
	if tags, ok := e.Value("tags"); ok {
		for _, t := range strings.Split(tags, ",") {
			if s := keywordShape(strings.TrimSpace(t)); s != "" {
				return s
			}
		}
	}
	switch {
	case e.Kind == "person" || e.Kind == "external_person":
		return "person"
	case strings.HasSuffix(e.Kind, "_db"):
		return "cylinder"
	case strings.HasSuffix(e.Kind, "_queue"):
		return "h-cyl"
	}
	return "rounded"
}

var stereotypeNames = map[string]string{"person": "Person", "system": "Software System", "container": "Container",
	"component": "Component"}

// stereotype is stereotypeText: [Type] or [Type: technology].
func stereotype(e *Element) string {
	base := strings.TrimPrefix(e.Kind, "external_")
	base = strings.TrimSuffix(strings.TrimSuffix(base, "_db"), "_queue")
	name, ok := stereotypeNames[base]
	if !ok {
		name = strings.ReplaceAll(base, "_", " ")
	}
	if t := e.Text("techn"); t != "" {
		return "[" + name + ": " + t + "]"
	}
	return "[" + name + "]"
}

func isElementType(k string) bool {
	base := strings.TrimPrefix(k, "external_")
	switch base {
	case "person", "system", "system_db", "system_queue", "container", "container_db", "container_queue",
		"component", "component_db", "component_queue":
		return true
	}
	return false
}

// node is buildC4Node, with the element type's label font (styles.js'
// elementFontStyles).
func (r *renderer) node(e *Element) *render.Node {
	n := &render.Node{ID: e.Alias, Label: e.Text("label"), Stereotype: stereotype(e), Shape: nodeShape(e),
		CSSClasses: "c4-shape c4-" + e.Kind, Padding: r.c.shapePadding, Width: r.c.width, LabelType: "string"}
	if strings.HasPrefix(e.Kind, "external_") {
		n.CSSClasses += " c4-external"
	}
	if d := e.Text("descr"); d != "" {
		n.Description = render.StrList{d}
	}
	color := func(key, conf string) string {
		if v, ok := e.Value(key); ok {
			return v
		}
		if isElementType(e.Kind) {
			v, _ := r.c.cfg(e.Kind + conf)
			return v
		}
		return ""
	}
	if v := color("bgColor", "_bg_color"); v != "" {
		n.CSSStyles = append(n.CSSStyles, "fill:"+v)
	}
	if v := color("borderColor", "_border_color"); v != "" {
		n.CSSStyles = append(n.CSSStyles, "stroke:"+v)
	}
	fc, ok := e.Value("fontColor")
	if !ok {
		fc = "#FFFFFF"
	}
	n.CSSStyles = append(n.CSSStyles, "color:"+fc)
	if n.Shape == "rounded" || n.Shape == "fr-rect" {
		n.CSSStyles = append(n.CSSStyles, "rx:12px", "ry:12px")
	}
	if isElementType(e.Kind) {
		var ls []string
		if v, ok := r.c.cfg(e.Kind + "FontFamily"); ok && v != "" {
			ls = append(ls, "font-family:"+v)
		}
		if v, ok := r.c.cfg(e.Kind + "FontSize"); ok && v != "" {
			ls = append(ls, "font-size:"+v+"px")
		}
		if v, ok := r.c.cfg(e.Kind + "FontWeight"); ok && v != "" {
			ls = append(ls, "font-weight:"+v)
		}
		n.LabelStyle = strings.Join(ls, ";")
	}
	return n
}

// bounds is c4Renderer's Bounds: the box a row layout has filled (data)
// and where the next shape goes (next). NaN is undefined.
type bounds struct {
	startx, stopx, starty, stopy, widthLimit float64
	next                                     struct{ startx, stopx, starty, stopy float64 }
	cnt                                      int
}

func newBounds() *bounds {
	nan := math.NaN()
	b := &bounds{startx: nan, stopx: nan, starty: nan, stopy: nan, widthLimit: nan}
	b.next.startx, b.next.stopx, b.next.starty, b.next.stopy = nan, nan, nan, nan
	return b
}

func (b *bounds) setData(x0, x1, y0, y1 float64) {
	b.startx, b.stopx, b.starty, b.stopy = x0, x1, y0, y1
	b.next.startx, b.next.stopx, b.next.starty, b.next.stopy = x0, x1, y0, y1
}

func update(v *float64, val float64, fn func(a, b float64) float64) {
	if math.IsNaN(*v) {
		*v = val
	} else {
		*v = fn(val, *v)
	}
}

// jsMin and jsMax are Math.min and Math.max: NaN wins.
func jsMin(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	return math.Min(a, b)
}

func jsMax(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.NaN()
	}
	return math.Max(a, b)
}

// insert places a shape after the last one, or at the start of a new row
// when the row is full or would pass the width limit.
func (r *renderer) insert(b *bounds, p *render.Placed) (x, y float64) {
	m := r.c.shapeMargin
	b.cnt++
	startx := b.next.stopx + m*2
	if b.next.startx == b.next.stopx {
		startx = b.next.stopx + m
	}
	stopx := startx + p.W
	starty := b.next.starty + m*2
	stopy := starty + p.H
	if startx >= b.widthLimit || stopx >= b.widthLimit || b.cnt > r.d.ShapeInRow {
		startx = b.next.startx + m + r.c.nextLinePaddingX
		starty = b.next.stopy + m*2
		stopx = startx + p.W
		b.next.stopx = stopx
		b.next.starty = b.next.stopy
		stopy = starty + p.H
		b.next.stopy = stopy
		b.cnt = 1
	}
	update(&b.startx, startx, jsMin)
	update(&b.starty, starty, jsMin)
	update(&b.stopx, stopx, jsMax)
	update(&b.stopy, stopy, jsMax)
	update(&b.next.startx, startx, jsMin)
	update(&b.next.starty, starty, jsMin)
	update(&b.next.stopx, stopx, jsMax)
	update(&b.next.stopy, stopy, jsMax)
	return startx, starty
}

func (r *renderer) layout() error {
	r.boxes = map[string]*bbox{}
	screen := newBounds()
	screen.setData(r.c.marginX, r.c.marginX, r.c.marginY, r.c.marginY)
	screen.widthLimit = screenWidth
	r.maxX, r.maxY = r.c.marginX, r.c.marginY
	_, top := r.children("")
	return r.inside(screen, top, 0)
}

// inside is drawInsideBoundary: the boundaries of a parent, side by side
// up to c4BoundaryInRow and then on new rows, each with its shapes in rows
// and its own boundaries below them.
func (r *renderer) inside(parent *bounds, boundaries []*Element, depth int) error {
	if depth > maxDepth {
		return fmt.Errorf("c4: boundaries nested deeper than %d", maxDepth)
	}
	c := r.c
	cur := newBounds()
	cur.widthLimit = parent.widthLimit / float64(min(r.d.BoundaryInRow, len(boundaries)))
	for i, b := range boundaries {
		bx := &bbox{e: b}
		y := 0.0
		if _, ok := b.Value("sprite"); ok {
			y = 48
		}
		wrap := b.Wrap && c.wrap
		lf := c.boundary
		lf.size += 2
		lf.weight = 700
		bx.label = r.measure(b.Text("label"), lf, wrap, cur.widthLimit)
		bx.label.y = y + 8
		y = bx.label.y + bx.label.h
		if t := b.Text("type"); t != "" {
			bx.typ = r.measure("["+t+"]", c.boundary, wrap, cur.widthLimit)
			bx.typ.y = y + 5
			y = bx.typ.y + bx.typ.h
		}
		if t := b.Text("descr"); t != "" {
			df := c.boundary
			df.size -= 2
			bx.descr = r.measure(t, df, wrap, cur.widthLimit)
			bx.descr.y = y + 20
			y = bx.descr.y + bx.descr.h
		}
		if i == 0 || i%r.d.BoundaryInRow == 0 {
			x := parent.startx + c.marginX
			yy := parent.stopy + c.marginY + y
			cur.setData(x, x, yy, yy)
		} else {
			x := cur.startx
			if cur.stopx != cur.startx {
				x = cur.stopx + c.marginX
			}
			yy := cur.starty
			cur.setData(x, x, yy, yy)
		}
		els, nested := r.children(b.Alias)
		if len(els) > 0 {
			for _, e := range els {
				p := r.placed[e.Alias]
				x, y := r.insert(cur, p)
				p.X, p.Y = x+p.W/2, y+p.H/2
			}
			cur.stopx += c.shapeMargin
			cur.stopy += c.shapeMargin
		}
		if len(nested) > 0 {
			if err := r.inside(cur, nested, depth+1); err != nil {
				return err
			}
		}
		if b.Alias != "global" {
			bx.x, bx.y = cur.startx, cur.starty
			bx.w, bx.h = cur.stopx-cur.startx, cur.stopy-cur.starty
			r.boxes[b.Alias] = bx
			r.drawn = append(r.drawn, bx)
		}
		parent.stopy = jsMax(cur.stopy+c.shapeMargin, parent.stopy)
		parent.stopx = jsMax(cur.stopx+c.shapeMargin, parent.stopx)
		r.maxX = jsMax(r.maxX, parent.stopx)
		r.maxY = jsMax(r.maxY, parent.stopy)
	}
	return nil
}

// tspans is byTspan: lines centred on x + width/2, about y, a font size
// apart. Their dominant-baseline middle and alignment-baseline mathematical
// put the alphabetic baseline half the ascent below y in Chrome.
func (r *renderer) tspans(lines []string, x, y, width float64, f tfont, color scene.Color, italic bool) []scene.Item {
	var out []scene.Item
	asc, _ := r.ctx.Fonts.Extents(text.Style{Family: f.family, Size: f.size, Weight: f.weight, Italic: italic})
	for i, l := range lines {
		dy := float64(i)*f.size - f.size*float64(len(lines)-1)/2
		out = append(out, &scene.Text{X: x + width/2, Y: y + dy + asc/2, Anchor: scene.Middle,
			Family: f.family, Size: f.size, Color: color,
			Runs: []scene.Span{{Text: collapse(l), Weight: f.weight, Italic: italic}}})
	}
	return out
}

var grey = scene.RGB(0x44, 0x44, 0x44)

func (r *renderer) drawBoundary(b *bbox) []scene.Item {
	fill, stroke := scene.None, grey
	if v, ok := b.e.Value("bgColor"); ok && v != "" {
		fill = style.Color(v)
	}
	if v, ok := b.e.Value("borderColor"); ok && v != "" {
		stroke = style.Color(v)
	}
	p := &scene.Path{Segs: scene.RectPath(b.x, b.y, b.w, b.h, 2.5, 2.5), Fill: fill, Stroke: stroke, StrokeWidth: 1}
	if b.e.NodeType == "" {
		p.Dash = []float64{7, 7}
	}
	items := []scene.Item{p}
	for _, t := range []texts{b.label, b.typ, b.descr} {
		if len(t.lines) > 0 {
			items = append(items, r.tspans(t.lines, b.x, b.y+t.y, b.w, t.font, grey, false)...)
		}
	}
	return items
}

// end is where a relation meets an element's outline or a boundary's box,
// heading for toward.
func (r *renderer) end(alias string, toward scene.Pt) scene.Pt {
	if p := r.placed[alias]; p != nil {
		x, y := p.Outline(toward.X, toward.Y)
		return scene.Pt{X: x, Y: y}
	}
	b := r.boxes[alias]
	return intersectRect(scene.Pt{X: b.x + b.w/2, Y: b.y + b.h/2}, b.w, b.h, toward)
}

func (r *renderer) center(alias string) (scene.Pt, bool) {
	if p := r.placed[alias]; p != nil {
		return scene.Pt{X: p.X, Y: p.Y}, true
	}
	if b := r.boxes[alias]; b != nil {
		return scene.Pt{X: b.x + b.w/2, Y: b.y + b.h/2}, true
	}
	return scene.Pt{}, false
}

// intersectRect is intersect.rect: where the ray from the centre towards p
// leaves the box.
func intersectRect(c scene.Pt, w, h float64, p scene.Pt) scene.Pt {
	dx, dy := p.X-c.X, p.Y-c.Y
	hw, hh := w/2, h/2
	var sx, sy float64
	if math.Abs(dy)*hw > math.Abs(dx)*hh {
		if dy < 0 {
			hh = -hh
		}
		if dy != 0 {
			sx = hh * dx / dy
		}
		sy = hh
	} else {
		if dx < 0 {
			hw = -hw
		}
		sx = hw
		if dx != 0 {
			sy = hw * dy / dx
		}
	}
	return scene.Pt{X: c.X + sx, Y: c.Y + sy}
}

// marker draws a marker's triangle (in its units, ref its point on the
// line) at at, turned to angle.
func marker(pts []scene.Pt, ref, at scene.Pt, angle float64) *scene.Path {
	cos, sin := math.Cos(angle), math.Sin(angle)
	var out []scene.Pt
	for _, p := range pts {
		x, y := p.X-ref.X, p.Y-ref.Y
		out = append(out, scene.Pt{X: at.X + x*cos - y*sin, Y: at.Y + x*sin + y*cos})
	}
	return &scene.Path{Segs: scene.Polygon(out...), Fill: scene.RGB(0, 0, 0)}
}

var (
	arrowHead = []scene.Pt{{X: 0, Y: 0}, {X: 10, Y: 5}, {X: 0, Y: 10}}
	arrowEnd  = []scene.Pt{{X: 10, Y: 0}, {X: 0, Y: 5}, {X: 10, Y: 10}}
)

// drawRels is drawRels: the first relation a line, the others quadratic
// curves bending to the side, each with its label (and technology) about
// the middle of its ends.
func (r *renderer) drawRels() ([]scene.Item, error) {
	var items []scene.Item
	c := r.c
	for i, rel := range r.d.Rels {
		label := rel.Text("label")
		if r.d.Type == "C4Dynamic" {
			label = fmt.Sprintf("%d: %s", i+1, label)
		}
		wrap := rel.Wrap && c.wrap
		lw, _ := r.dims(label, c.message)
		lt := r.measure(label, c.message, wrap, lw)
		techn := rel.Text("techn")
		var tt texts
		if techn != "" {
			tw, _ := r.dims(techn, c.message)
			tt = r.measure(techn, c.message, wrap, tw)
		}
		fromC, ok1 := r.center(rel.From)
		toC, ok2 := r.center(rel.To)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("c4: relation %q -> %q: no such element or boundary", rel.From, rel.To)
		}
		start, end := r.end(rel.From, toC), r.end(rel.To, fromC)
		textColor, lineColor := grey, grey
		if v, ok := rel.Value("textColor"); ok && v != "" {
			textColor = style.Color(v)
		}
		if v, ok := rel.Value("lineColor"); ok && v != "" {
			lineColor = style.Color(v)
		}
		offX, offY := 0.0, 0.0
		if v, ok := rel.Value("offsetX"); ok {
			if n, ok := parseInt(v); ok {
				offX = float64(n)
			}
		}
		if v, ok := rel.Value("offsetY"); ok {
			if n, ok := parseInt(v); ok {
				offY = float64(n)
			}
		}
		var b scene.PathBuilder
		b.MoveTo(start.X, start.Y)
		startDir, endDir := end, start
		if i == 0 {
			b.LineTo(end.X, end.Y)
		} else {
			ctl := scene.Pt{X: start.X + (end.X-start.X)/2 - (end.X-start.X)/4, Y: start.Y + (end.Y-start.Y)/2}
			b.QuadTo(ctl.X, ctl.Y, end.X, end.Y)
			startDir, endDir = ctl, ctl
		}
		items = append(items, &scene.Path{Segs: b.Segs, Fill: scene.None, Stroke: lineColor, StrokeWidth: 1})
		if rel.Kind != "rel_b" {
			items = append(items, marker(arrowHead, scene.Pt{X: 9, Y: 5}, end, math.Atan2(end.Y-endDir.Y, end.X-endDir.X)))
		}
		if rel.Kind == "birel" || rel.Kind == "rel_b" {
			items = append(items, marker(arrowEnd, scene.Pt{X: 1, Y: 5}, start, math.Atan2(startDir.Y-start.Y, startDir.X-start.X)))
		}
		mx := math.Min(start.X, end.X) + math.Abs(end.X-start.X)/2 + offX
		my := math.Min(start.Y, end.Y) + math.Abs(end.Y-start.Y)/2 + offY
		items = append(items, r.tspans(lt.lines, mx, my, lt.w, c.message, textColor, false)...)
		if techn != "" {
			items = append(items, r.tspans([]string{"[" + techn + "]"}, mx, my+c.message.size+5, math.Max(lt.w, tt.w),
				c.message, textColor, true)...)
		}
	}
	return items, nil
}
