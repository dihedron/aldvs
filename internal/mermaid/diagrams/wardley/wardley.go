// Package wardley is mermaid's Wardley map (diagrams/wardley): components
// placed by visibility and evolution on fixed axes, their dependencies,
// evolution trends, pipelines, notes, annotations and (de)accelerators.
package wardley

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/style"
	"github.com/dihedron/aldvs/internal/mermaid/text"
)

func init() { diagram.Register("wardley", Render) }

// Node is a component, anchor or pipeline component, its coordinates in
// percent (x evolution, y visibility).
type Node struct {
	ID, Label, Class          string // Class: anchor, component, pipeline-component
	X, Y                      float64
	LabelX, LabelY            *int
	Inertia                   bool
	Strategy                  string
	PipelineParent, Pipelined bool
}

// Link is a dependency; Flow is forward, backward, bidirectional or "".
type Link struct {
	Source, Target, Label, Flow string
	Dashed                      bool
}

// Map is a parsed Wardley map.
type Map struct {
	Title          string
	Width, Height  int // 0: the configuration's
	Stages         []string
	Boundaries     []float64
	Nodes          []*Node
	byID           map[string]*Node
	Links          []Link
	Trends         []Trend
	Pipelines      []Pipeline
	Notes          []Text
	Annotations    []Annotation
	Box            *[2]float64
	Accelerators   []Text
	Deaccelerators []Text
}

// Trend is an evolve: a node's move to X.
type Trend struct {
	Node string
	X, Y float64
}

// Pipeline is a component and the components of its pipeline.
type Pipeline struct {
	Node       string
	Components []string
}

// Text is a note or an (de)accelerator at a point.
type Text struct {
	Text string
	X, Y float64
}

// Annotation is a numbered point and its text in the annotations box.
type Annotation struct {
	Number int
	X, Y   float64
	Text   string
}

// maxElements bounds the statements: a link looks its nodes up by label
// among all nodes.
const maxElements = 1000

// toPercent is wardleyParser's: a fraction (at most 1) or a percentage.
func toPercent(v float64, context string) (float64, error) {
	n := v
	if v <= 1 {
		n = v * 100
	}
	if n < 0 || n > 100 {
		return 0, fmt.Errorf("%s must be between 0-1 (decimal) or 0-100 (percentage). Received: %s", context, strconv.FormatFloat(v, 'f', -1, 64))
	}
	return n, nil
}

func coords(visibility, evolution float64, context string) (x, y float64, err error) {
	if x, err = toPercent(evolution, context+" evolution"); err != nil {
		return
	}
	y, err = toPercent(visibility, context+" visibility")
	return
}

// Parse reads a Wardley map and builds it as populateDb and WardleyBuilder.
func Parse(code string) (*Map, error) {
	a, err := parse(code)
	if err != nil {
		return nil, err
	}
	n := 0
	for _, pl := range a.pipelines {
		n += len(pl.components)
	}
	if n += len(a.anchors) + len(a.components) + len(a.links) + len(a.evolves) + len(a.notes) + len(a.annotations) +
		len(a.accelerators) + len(a.decelerated); n > maxElements {
		return nil, fmt.Errorf("wardley: more than %d elements", maxElements)
	}
	m := &Map{Title: a.title, byID: map[string]*Node{}}
	if a.size != nil {
		m.Width, m.Height = a.size[0], a.size[1]
	}
	for _, s := range a.stages {
		name := s.name
		if s.second != "" {
			name += " / " + s.second
		}
		m.Stages = append(m.Stages, name)
		if s.boundary != nil {
			m.Boundaries = append(m.Boundaries, *s.boundary)
		}
	}
	for _, c := range a.anchors {
		x, y, err := coords(c.visibility, c.evolution, fmt.Sprintf("Anchor %q", c.name))
		if err != nil {
			return nil, err
		}
		m.add(&Node{ID: c.name, Label: c.name, X: x, Y: y, Class: "anchor"})
	}
	for _, c := range a.components {
		x, y, err := coords(c.visibility, c.evolution, fmt.Sprintf("Component %q", c.name))
		if err != nil {
			return nil, err
		}
		n := &Node{ID: c.name, Label: c.name, X: x, Y: y, Class: "component", Inertia: c.inertia, Strategy: c.strategy}
		if c.label != nil {
			n.LabelX, n.LabelY = &c.label.x, &c.label.y
		}
		m.add(n)
	}
	for _, n := range a.notes {
		x, y, err := coords(n.visibility, n.evolution, fmt.Sprintf("Note %q", n.text))
		if err != nil {
			return nil, err
		}
		m.Notes = append(m.Notes, Text{n.text, x, y})
	}
	for _, pl := range a.pipelines {
		parent := m.byID[pl.parent]
		if parent == nil {
			return nil, fmt.Errorf("Pipeline %q must reference an existing component with coordinates.", pl.parent)
		}
		m.startPipeline(pl.parent)
		for _, c := range pl.components {
			id := pl.parent + "_" + c.name
			x, err := toPercent(c.evolution, fmt.Sprintf("Pipeline component %q evolution", c.name))
			if err != nil {
				return nil, err
			}
			n := &Node{ID: id, Label: c.name, X: x, Y: parent.Y, Class: "pipeline-component"}
			if c.label != nil {
				n.LabelX, n.LabelY = &c.label.x, &c.label.y
			}
			m.add(n)
			m.addToPipeline(pl.parent, id)
		}
	}
	for _, l := range a.links {
		dashed := l.arrow == "-.->"
		flow := portFlow(l.fromPort)
		if flow == "" {
			flow = portFlow(l.toPort)
		}
		arrowFlow, label := arrowFlow(l.arrow)
		if flow == "" {
			flow = arrowFlow
		}
		if label == nil && l.label != "" {
			label = &l.label
		}
		lk := Link{Source: m.resolve(l.from), Target: m.resolve(l.to), Dashed: dashed, Flow: flow}
		if label != nil {
			lk.Label = *label
		}
		m.Links = append(m.Links, lk)
	}
	for _, e := range a.evolves {
		n := m.byID[e.component]
		if n == nil {
			continue
		}
		x, err := toPercent(e.target, fmt.Sprintf("Evolve target for %q", e.component))
		if err != nil {
			return nil, err
		}
		m.trend(Trend{e.component, x, n.Y})
	}
	if len(a.boxes) > 0 {
		x, y, err := coords(a.boxes[0][0], a.boxes[0][1], "Annotations box")
		if err != nil {
			return nil, err
		}
		m.Box = &[2]float64{x, y}
	}
	for _, n := range a.annotations {
		x, y, err := coords(n.x, n.y, fmt.Sprintf("Annotation %d", n.number))
		if err != nil {
			return nil, err
		}
		m.Annotations = append(m.Annotations, Annotation{n.number, x, y, n.text})
	}
	for _, list := range []struct {
		in   []marker
		out  *[]Text
		name string
	}{{a.accelerators, &m.Accelerators, "Accelerator"}, {a.decelerated, &m.Deaccelerators, "Deaccelerator"}} {
		for _, k := range list.in {
			x, y, err := coords(k.x, k.y, fmt.Sprintf("%s %q", list.name, k.name))
			if err != nil {
				return nil, err
			}
			*list.out = append(*list.out, Text{k.name, x, y})
		}
	}
	return m, nil
}

// add is WardleyBuilder.addNode: a node again keeps its place and its
// pipeline marks, and its label offsets unless it gives new ones.
func (m *Map) add(n *Node) {
	old := m.byID[n.ID]
	if old == nil {
		m.byID[n.ID] = n
		m.Nodes = append(m.Nodes, n)
		return
	}
	if n.LabelX == nil {
		n.LabelX, n.LabelY = old.LabelX, old.LabelY
	}
	n.PipelineParent, n.Pipelined = old.PipelineParent, old.Pipelined
	*old = *n
}

func (m *Map) startPipeline(id string) {
	for i := range m.Pipelines {
		if m.Pipelines[i].Node == id {
			m.Pipelines = append(m.Pipelines[:i], m.Pipelines[i+1:]...)
			break
		}
	}
	m.Pipelines = append(m.Pipelines, Pipeline{Node: id})
	if n := m.byID[id]; n != nil {
		n.PipelineParent = true
	}
}

func (m *Map) addToPipeline(parent, id string) {
	for i := range m.Pipelines {
		if m.Pipelines[i].Node == parent {
			m.Pipelines[i].Components = append(m.Pipelines[i].Components, id)
		}
	}
	if n := m.byID[id]; n != nil {
		n.Pipelined = true
	}
}

// trend is addTrend: one per node, the last kept in the first's place.
func (m *Map) trend(t Trend) {
	for i := range m.Trends {
		if m.Trends[i].Node == t.Node {
			m.Trends[i] = t
			return
		}
	}
	m.Trends = append(m.Trends, t)
}

// resolve is resolveNodeId: an id, else the first node of that label.
func (m *Map) resolve(name string) string {
	if m.byID[name] != nil {
		return name
	}
	for _, n := range m.Nodes {
		if n.Label == name {
			return n.ID
		}
	}
	return name
}

func portFlow(port string) string {
	switch port {
	case "+<>":
		return "bidirectional"
	case "+<":
		return "backward"
	case "+>":
		return "forward"
	}
	return ""
}

// arrowFlow is extractFlowFromArrow: the flow and label of +'label'>.
func arrowFlow(arrow string) (string, *string) {
	if !strings.HasPrefix(arrow, "+") {
		return "", nil
	}
	var label *string
	if m := reFlowLabel.FindStringSubmatch(arrow); m != nil {
		label = &m[1]
	}
	switch {
	case strings.Contains(arrow, "<>"):
		return "bidirectional", label
	case strings.Contains(arrow, "<"):
		return "backward", label
	case strings.Contains(arrow, ">"):
		return "forward", label
	}
	return "", label
}

var reFlowLabel = regexp.MustCompile(`^\+'([^']*)'`)

func textStyle(family string, size float64) text.Style { return text.Style{Family: family, Size: size} }

var defaultStages = []string{"Genesis", "Custom Built", "Product", "Commodity"}

type renderer struct {
	ctx    *diagram.Context
	items  []scene.Item
	family string
}

func (r *renderer) color(name, fallback string) scene.Color {
	if v := r.ctx.Theme.Get("wardley." + name); v != "" {
		return style.Color(v)
	}
	return style.Color(fallback)
}

func (r *renderer) line(x1, y1, x2, y2 float64, stroke scene.Color, width float64, dash ...float64) *scene.Path {
	var b scene.PathBuilder
	b.MoveTo(x1, y1).LineTo(x2, y2)
	p := &scene.Path{Segs: b.Segs, Stroke: stroke, StrokeWidth: width, Dash: dash}
	r.items = append(r.items, p)
	return p
}

func (r *renderer) circle(x, y, radius float64, fill, stroke scene.Color, width float64) {
	r.items = append(r.items, &scene.Path{Segs: scene.Ellipse(x, y, radius, radius), Fill: fill, Stroke: stroke, StrokeWidth: width})
}

func (r *renderer) text(s string, x, y, size float64, color scene.Color, weight int, a scene.Anchor, b scene.Baseline) *scene.Text {
	t := &scene.Text{X: x, Y: y, Anchor: a, Baseline: b, Family: r.family, Size: size, Color: color,
		Runs: []scene.Span{{Text: s, Weight: weight}}}
	r.items = append(r.items, t)
	return t
}

// marker draws an arrowhead (M 0 0 L 10 5 L 0 10 z or its mirror) of a
// line ending at (x, y) going along (ux, uy), scaled by s, its reference
// point ref in the marker's units.
func (r *renderer) marker(x, y, ux, uy, s, ref float64, pts [3][2]float64, fill scene.Color) {
	var q [3]scene.Pt
	for i, p := range pts {
		a, b := p[0]-ref, p[1]-5
		q[i] = scene.Pt{X: x + s*(a*ux-b*uy), Y: y + s*(a*uy+b*ux)}
	}
	r.items = append(r.items, &scene.Path{Segs: scene.Polygon(q[0], q[1], q[2]), Fill: fill})
}

// Render draws a Wardley map as wardleyRenderer.draw. mermaid.js's draw
// empties the SVG first, its style sheet too: only the attributes' colors
// apply.
func Render(code string, ctx *diagram.Context) (*scene.Scene, error) {
	m, err := Parse(code)
	if err != nil {
		return nil, err
	}
	if m.Title == "" {
		m.Title = ctx.Title
	}
	cfg := ctx.Config
	num := func(k string, def float64) float64 { return cfg.Num("wardley-beta."+k, def) }
	width, height := num("width", 900), num("height", 600)
	if m.Width != 0 || m.Height != 0 {
		width, height = float64(m.Width), float64(m.Height)
	}
	pad, radius := num("padding", 48), num("nodeRadius", 6)
	labelOffset, axisSize, labelSize := num("nodeLabelOffset", 8), num("axisFontSize", 12), num("labelFontSize", 10)
	square := radius * 1.6
	r := &renderer{ctx: ctx, family: ctx.Theme.Get("fontFamily")}
	bg, axis, axisText := r.color("backgroundColor", "#fff"), r.color("axisColor", "#000"), r.color("axisTextColor", "#222")
	grid := r.color("gridColor", "rgba(100, 100, 100, 0.2)")
	compFill, compStroke, compLabel := r.color("componentFill", "#fff"), r.color("componentStroke", "#000"), r.color("componentLabelColor", "#222")
	linkStroke, evolution := r.color("linkStroke", "#000"), r.color("evolutionStroke", "#dc3545")
	white := style.Color("white")

	r.items = append(r.items, &scene.Path{Segs: scene.RectPath(0, 0, width, height, 0, 0), Fill: bg})
	cw, ch := width-2*pad, height-2*pad
	if m.Title != "" {
		r.text(m.Title, width/2, pad/2, axisSize*1.05, axisText, 700, scene.Middle, scene.MiddleBaseline)
	}
	px := func(v float64) float64 { return pad + v/100*cw }
	py := func(v float64) float64 { return height - pad - v/100*ch }
	r.line(pad, height-pad, width-pad, height-pad, axis, 1)
	r.line(pad, pad, pad, height-pad, axis, 1)
	r.text("Evolution", pad+cw/2, height-pad/4, axisSize, axisText, 700, scene.Middle, scene.Alphabetic)
	r.text("Visibility", pad/3, pad+ch/2, axisSize, axisText, 700, scene.Middle, scene.Alphabetic).Rotate = -90
	stages := m.Stages
	if len(stages) == 0 {
		stages = defaultStages
	}
	black := style.Color("#000")
	black.A *= 0.8
	prev := 0.0
	for i, s := range stages {
		start, end := float64(i)/float64(len(stages)), float64(i+1)/float64(len(stages))
		if len(m.Boundaries) == len(stages) {
			start, end = prev, m.Boundaries[i]
			prev = end
		}
		sx, ex := pad+start*cw, pad+end*cw
		if i > 0 {
			r.line(sx, pad, sx, height-pad, black, 1, 5, 5)
		}
		r.text(s, (sx+ex)/2, height-pad/1.5, axisSize-2, axisText, 0, scene.Middle, scene.Alphabetic)
	}
	if cfg.Bool("wardley-beta.showGrid", false) {
		for i := 1; i < 4; i++ {
			x := pad + cw*float64(i)/4
			r.line(x, pad, x, height-pad, grid, 1, 2, 6)
			y := height - pad - ch*float64(i)/4
			r.line(pad, y, width-pad, y, grid, 1, 2, 6)
		}
	}
	type pos struct{ x, y float64 }
	at := map[string]*pos{}
	for _, n := range m.Nodes {
		at[n.ID] = &pos{px(n.X), py(n.Y)}
	}
	// Pipelines: their boxes, then the dashed links between their members.
	var boxes, steps []scene.Item
	for _, pl := range m.Pipelines {
		if len(pl.Components) == 0 {
			continue
		}
		members := make([]*Node, 0, len(pl.Components))
		for _, id := range pl.Components {
			members = append(members, m.byID[id])
		}
		sort.SliceStable(members, func(i, j int) bool { return members[i].X < members[j].X })
		for i := 0; i+1 < len(members); i++ {
			a, b := at[members[i].ID], at[members[i+1].ID]
			steps = append(steps, r.line(a.x, a.y, b.x, b.y, linkStroke, 1, 4, 4))
		}
		minX, maxX, y := math.Inf(1), math.Inf(-1), 0.0
		for _, id := range pl.Components {
			p := at[id]
			minX, maxX, y = math.Min(minX, p.x), math.Max(maxX, p.x), p.y
		}
		const boxPad = 15.0
		h := radius * 4
		top := y - h/2
		if p := at[pl.Node]; p != nil {
			p.x, p.y = (minX+maxX)/2, top-square/6
		}
		boxes = append(boxes, &scene.Path{Segs: scene.RectPath(minX-boxPad, top, maxX-minX+2*boxPad, h, 4, 4), Stroke: axis, StrokeWidth: 1.5})
	}
	r.items = r.items[:len(r.items)-len(steps)]
	r.items = append(append(r.items, boxes...), steps...)
	// Links, cut at the nodes' outlines, then their labels.
	inPipeline := map[string]map[string]bool{}
	for _, pl := range m.Pipelines {
		inPipeline[pl.Node] = map[string]bool{}
		for _, id := range pl.Components {
			inPipeline[pl.Node][id] = true
		}
	}
	reach := func(id string) float64 {
		if m.byID[id].PipelineParent {
			return square / math.Sqrt2
		}
		return radius
	}
	var labels []Link
	for _, l := range m.Links {
		s, t := at[l.Source], at[l.Target]
		if s == nil || t == nil || inPipeline[l.Target][l.Source] {
			continue
		}
		dx, dy := t.x-s.x, t.y-s.y
		d := math.Hypot(dx, dy)
		if d == 0 {
			continue
		}
		ux, uy := dx/d, dy/d
		x1, y1 := s.x+ux*reach(l.Source), s.y+uy*reach(l.Source)
		x2, y2 := t.x-ux*reach(l.Target), t.y-uy*reach(l.Target)
		if l.Dashed {
			r.line(x1, y1, x2, y2, linkStroke, 1, 6, 6)
		} else {
			r.line(x1, y1, x2, y2, linkStroke, 1)
		}
		if l.Flow == "forward" || l.Flow == "bidirectional" {
			r.marker(x2, y2, ux, uy, 0.5, 9, [3][2]float64{{0, 0}, {10, 5}, {0, 10}}, linkStroke)
		}
		if l.Flow == "backward" || l.Flow == "bidirectional" {
			r.marker(x1, y1, ux, uy, 0.5, 1, [3][2]float64{{10, 0}, {0, 5}, {10, 10}}, linkStroke)
		}
		if l.Label != "" {
			labels = append(labels, l)
		}
	}
	for _, l := range labels {
		s, t := at[l.Source], at[l.Target]
		dx, dy := t.x-s.x, t.y-s.y
		d := math.Hypot(dx, dy)
		x, y := (s.x+t.x)/2+dy/d*8, (s.y+t.y)/2-dx/d*8
		angle := math.Atan2(dy, dx) * 180 / math.Pi
		if angle > 90 || angle < -90 {
			angle += 180
		}
		r.text(l.Label, x, y, labelSize, axisText, 0, scene.Middle, scene.MiddleBaseline).Rotate = angle
	}
	for _, t := range m.Trends {
		o := at[t.Node]
		if o == nil {
			continue
		}
		tx, ty := px(t.X), py(t.Y)
		dx, dy := tx-o.x, ty-o.y
		d := math.Hypot(dx, dy)
		shorten := radius + 2
		x2, y2 := tx, ty
		if d > shorten {
			x2, y2 = tx-dx/d*shorten, ty-dy/d*shorten
		}
		r.line(o.x, o.y, x2, y2, evolution, 1, 4, 4)
		ux, uy := 1.0, 0.0
		if l := math.Hypot(x2-o.x, y2-o.y); l > 0 {
			ux, uy = (x2-o.x)/l, (y2-o.y)/l
		}
		r.marker(x2, y2, ux, uy, 0.6, 9, [3][2]float64{{0, 0}, {10, 5}, {0, 10}}, evolution)
	}
	tri := radius * 1.2
	tc, ts := tri*math.Cos(math.Pi/6), tri*math.Sin(math.Pi/6)
	for _, n := range m.Nodes {
		p := at[n.ID]
		switch n.Strategy {
		case "outsource":
			r.circle(p.x, p.y, radius*2, style.Color("#666"), compStroke, 1)
		case "buy":
			r.circle(p.x, p.y, radius*2, style.Color("#ccc"), compStroke, 1)
		case "build":
			r.circle(p.x, p.y, radius*2, style.Color("#eee"), style.Color("#000"), 1)
		case "market":
			r.circle(p.x, p.y, radius*2, white, compStroke, 1)
		}
		if !n.PipelineParent && n.Strategy != "market" && n.Class != "anchor" {
			r.circle(p.x, p.y, radius, compFill, compStroke, 1)
		}
		if n.Strategy == "market" {
			r.line(p.x, p.y-tri, p.x-tc, p.y+ts, compStroke, 1)
			r.line(p.x-tc, p.y+ts, p.x+tc, p.y+ts, compStroke, 1)
			r.line(p.x+tc, p.y+ts, p.x, p.y-tri, compStroke, 1)
			for _, d := range [][2]float64{{0, -tri}, {-tc, ts}, {tc, ts}} {
				r.circle(p.x+d[0], p.y+d[1], radius*0.7, white, compStroke, 2)
			}
		}
		if n.PipelineParent {
			r.items = append(r.items, &scene.Path{Segs: scene.RectPath(p.x-square/2, p.y-square/2, square, square, 0, 0),
				Fill: compFill, Stroke: compStroke, StrokeWidth: 1})
		}
		if n.Inertia {
			off, h := radius+15, radius*2
			if n.PipelineParent {
				off, h = square/2+15, square
			}
			if n.Strategy != "" {
				off += radius + 10
			}
			r.line(p.x+off, p.y-h/2, p.x+off, p.y+h/2, compStroke, 6)
		}
		if n.Class == "anchor" {
			x, y := p.x, p.y-3
			if n.LabelX != nil {
				x, y = p.x+float64(*n.LabelX), p.y+float64(*n.LabelY)
			}
			r.text(n.Label, x, y, labelSize, style.Color("#000"), 700, scene.Middle, scene.MiddleBaseline)
			continue
		}
		dx, dy := labelOffset, -labelOffset
		if n.Strategy != "" && n.LabelX == nil {
			dx += 10
			dy -= 10
		}
		if n.LabelX != nil {
			dx, dy = float64(*n.LabelX), float64(*n.LabelY)
		}
		r.text(n.Label, p.x+dx, p.y+dy, labelSize, compLabel, 0, scene.Start, scene.Alphabetic)
	}
	if len(m.Annotations) > 0 {
		for _, a := range m.Annotations {
			x, y := px(a.X), py(a.Y)
			r.circle(x, y, 10, white, axis, 1.5)
			r.text(strconv.Itoa(a.Number), x, y, 10, axisText, 700, scene.Middle, scene.Central)
		}
		if m.Box != nil {
			r.annotationsBox(m, px(m.Box[0]), py(m.Box[1]), pad, width, height, white, axis, axisText)
		}
	}
	for _, n := range m.Notes {
		r.text(n.Text, px(n.X), py(n.Y), 11, axisText, 700, scene.Start, scene.Alphabetic)
	}
	for i, list := range [][]Text{m.Accelerators, m.Deaccelerators} {
		for _, a := range list {
			x, y := px(a.X), py(a.Y)
			const w, h, head = 60.0, 30.0, 20.0
			pts := []scene.Pt{{X: x, Y: y - h/2}, {X: x + w - head, Y: y - h/2}, {X: x + w - head, Y: y - h/2 - 8},
				{X: x + w, Y: y}, {X: x + w - head, Y: y + h/2 + 8}, {X: x + w - head, Y: y + h/2}, {X: x, Y: y + h/2}}
			if i == 1 { // the deaccelerator points left
				for j := range pts {
					pts[j].X = 2*x + w - pts[j].X
				}
			}
			r.items = append(r.items, &scene.Path{Segs: scene.Polygon(pts...), Fill: white, Stroke: compStroke, StrokeWidth: 1})
			r.text(a.Text, x+w/2, y+h/2+15, 10, axisText, 700, scene.Middle, scene.Alphabetic)
		}
	}
	return &scene.Scene{ViewBox: scene.Rect{W: width, H: height}, Items: r.items}, nil
}

// annotationsBox lists the annotations with a text, by number, in a box
// kept inside the chart.
func (r *renderer) annotationsBox(m *Map, x, y, pad, width, height float64, fill, stroke, color scene.Color) {
	const padding, lineHeight, size = 10.0, 16.0, 11.0
	var list []Annotation
	for _, a := range m.Annotations {
		if a.Text != "" {
			list = append(list, a)
		}
	}
	if len(list) == 0 {
		return
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Number < list[j].Number })
	maxW := 0.0
	texts := make([]*scene.Text, len(list))
	for i, a := range list {
		texts[i] = &scene.Text{Anchor: scene.Start, Baseline: scene.MiddleBaseline, Family: r.family, Size: size, Color: color,
			Runs: []scene.Span{{Text: fmt.Sprintf("%d. %s", a.Number, a.Text)}}}
		maxW = math.Max(maxW, r.ctx.TextBox(texts[i]).W)
	}
	asc, desc := r.ctx.Fonts.Extents(textStyle(r.family, size))
	w := maxW + padding*2 + 105
	h := float64(len(list))*lineHeight + padding*2 + (asc+desc)/2
	x = math.Max(pad, math.Min(x, width-pad-w))
	y = math.Max(pad, math.Min(y, height-pad-h))
	r.items = append(r.items, &scene.Path{Segs: scene.RectPath(x, y, w, h, 4, 4), Fill: fill, Stroke: stroke, StrokeWidth: 1.5})
	for i, t := range texts {
		t.X, t.Y = x+padding, y+padding+float64(i+1)*lineHeight
		r.items = append(r.items, t)
	}
}
