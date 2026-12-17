// Package venn draws mermaid's venn diagrams (venn-beta): sets and their
// intersections as overlapping circles placed by a port of venn.js, with
// labels, and text nodes laid out in a grid inside their area.
package venn

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/color"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/style"
	"github.com/dihedron/aldvs/internal/mermaid/text"
)

func init() { diagram.Register("venn", Render) }

// referenceWidth is the width the renderer's sizes are given for.
const referenceWidth = 1600

// seed seeds venn.js's constrained MDS start, which uses Math.random.
const seed = 1

type renderer struct {
	ctx    *diagram.Context
	family string
	scale  float64
	styles map[string]map[string]string
	items  []scene.Item
}

// Render draws a venn diagram as vennRenderer's draw does. The hand-drawn
// look is drawn as the classic one.
func Render(code string, ctx *diagram.Context) (*scene.Scene, error) {
	d, err := Parse(code)
	if err != nil {
		return nil, err
	}
	th := ctx.Theme
	width := ctx.Config.Num("venn.width", 800)
	height := ctx.Config.Num("venn.height", 450)
	r := &renderer{ctx: ctx, family: th.Get("fontFamily"), scale: width / referenceWidth, styles: styleByKey(d.Styles)}
	titleHeight := 0.0
	if d.Title != "" {
		titleHeight = 48 * r.scale
		r.items = append(r.items, &scene.Text{X: width / 2, Y: 32 * r.scale, Anchor: scene.Middle, Baseline: scene.MiddleBaseline,
			Family: r.family, Size: 32, Color: style.Color(first(th.Get("vennTitleTextColor"), th.Get("titleColor"))),
			Runs: []scene.Span{{Text: d.Title}}}) // the class's 32px beats the font-size attribute
	}
	sets := ensurePairwiseSubsets(d.Subsets)
	data := withoutEmptySets(sets)
	if err := r.chart(data, width, height-titleHeight, titleHeight); err != nil {
		return nil, err
	}
	// draw lays out all the sets for the text nodes, with or without them:
	// its errors are draw's. Without text nodes it is the chart's layout
	// again, when no set was left out.
	if len(d.Texts) > 0 || len(data) != len(sets) || len(sets) == 0 {
		circles, centres, err := layout(areas(sets), width, height-titleHeight, ctx.Config.Num("venn.padding", 8), seed)
		if err != nil {
			return nil, fmt.Errorf("venn: %w", err)
		}
		r.textNodes(d.Texts, sets, circles, centres, titleHeight)
	}
	return &scene.Scene{ViewBox: scene.Rect{W: width, H: height}, Items: r.items}, nil
}

// ensurePairwiseSubsets adds the pairs missing under an intersection of
// three or more sets, so that venn.js can place them.
func ensurePairwiseSubsets(subsets []Subset) []Subset {
	existing := map[string]bool{}
	sizes := map[string]float64{}
	for _, s := range subsets {
		existing[strings.Join(s.Sets, "|")] = true
		if len(s.Sets) == 1 {
			sizes[s.Sets[0]] = s.Size
		}
	}
	out := subsets
	for _, s := range subsets {
		if len(s.Sets) < 3 {
			continue
		}
		for i := 0; i < len(s.Sets)-1; i++ {
			for j := i + 1; j < len(s.Sets); j++ {
				pair := []string{s.Sets[i], s.Sets[j]}
				k := strings.Join(pair, "|")
				if existing[k] {
					continue
				}
				existing[k] = true
				size := 2.5
				a, okA := sizes[pair[0]]
				b, okB := sizes[pair[1]]
				if okA && okB {
					size = math.Min(a, b) / 4
				}
				out = append(out[:len(out):len(out)], Subset{Sets: pair, Size: size})
			}
		}
	}
	return out
}

// styleByKey merges the style lines by their targets.
func styleByKey(styles []Style) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, st := range styles {
		k := strings.Join(st.Targets, "|")
		if out[k] == nil {
			out[k] = map[string]string{}
		}
		for _, p := range st.Props {
			out[k][p[0]] = p[1]
		}
	}
	return out
}

func areas(sets []Subset) []area {
	out := make([]area, len(sets))
	for i, s := range sets {
		out[i] = area{sets: s.Sets, size: s.Size, weight: 1, label: s.Label}
	}
	return out
}

// withoutEmptySets leaves out the sets of size 0 and their intersections,
// as venn.js's VennDiagram does.
func withoutEmptySets(sets []Subset) []Subset {
	removed := map[string]bool{}
	for _, s := range sets {
		if s.Size == 0 && len(s.Sets) == 1 {
			removed[s.Sets[0]] = true
		}
	}
	var data []Subset
	for _, s := range sets {
		keep := true
		for _, id := range s.Sets {
			keep = keep && !removed[id]
		}
		if keep {
			data = append(data, s)
		}
	}
	return data
}

// chart is venn.js's VennDiagram, with draw's styles: each area's path and
// label, in the data's order.
func (r *renderer) chart(data []Subset, width, height, dy float64) error {
	if len(data) == 0 {
		return nil
	}
	circles, centres, err := layout(areas(data), width, height, 15, seed)
	if err != nil {
		return fmt.Errorf("venn: %w", err)
	}
	labels := map[string]string{}
	for _, s := range data {
		if s.Label != "" {
			labels[strings.Join(s.Sets, ",")] = s.Label
		}
	}
	th := r.ctx.Theme
	var palette []string
	for i := 1; i <= 8; i++ {
		if c := th.Get(fmt.Sprintf("venn%d", i)); c != "" {
			palette = append(palette, c)
		}
	}
	dark, err := color.IsDark(first(th.Get("background"), "#f4f4f4"))
	if err != nil {
		return fmt.Errorf("venn: background: %w", err)
	}
	size := 48 * r.scale
	circleIndex := 0
	for _, s := range data {
		k := strings.Join(s.Sets, "|")
		custom := r.styles[k]
		cs := make([]*circle, len(s.Sets))
		for i, id := range s.Sets {
			cs[i] = circles.get(id)
		}
		segs := areaPath(cs, dy)
		var textColor scene.Color
		if len(s.Sets) == 1 {
			base := custom["fill"]
			if base == "" && len(palette) > 0 {
				base = palette[circleIndex%len(palette)]
			}
			base = first(base, th.Get("primaryColor"))
			circleIndex++
			fill := style.Color(base)
			fill.A *= fillOpacity(custom)
			stroke := style.Color(first(custom["stroke"], base))
			stroke.A *= 0.95
			if segs != nil {
				r.items = append(r.items, &scene.Path{Segs: segs, Fill: fill, Stroke: stroke, StrokeWidth: style.Px(first(custom["stroke-width"], strconv.FormatFloat(5*r.scale, 'g', -1, 64)), 5*r.scale)})
			}
			tc := custom["color"]
			if tc == "" {
				op := color.Darken
				if dark {
					op = color.Lighten
				}
				if tc, err = op(base, 30); err != nil {
					return fmt.Errorf("venn: set %s: %w", s.Sets[0], err)
				}
			}
			textColor = style.Color(tc)
		} else {
			if f := custom["fill"]; f != "" && segs != nil {
				r.items = append(r.items, &scene.Path{Segs: segs, Fill: style.Color(f)})
			}
			textColor = style.Color(first(custom["color"], th.Get("vennSetTextColor"), th.Get("primaryTextColor"), th.Get("textColor")))
		}
		label, ok := labels[strings.Join(s.Sets, ",")]
		if !ok && len(s.Sets) == 1 {
			label = s.Sets[0]
		}
		// wrapText measures the label before it is in the page, so it never breaks it.
		label = strings.Join(strings.Fields(label), " ")
		x, y := width/2, height/2
		if c, ok := centres[strings.Join(s.Sets, ",")]; ok {
			x, y = orZero(math.Floor(c.x)), orZero(math.Floor(c.y))
		}
		if label != "" {
			r.items = append(r.items, &scene.Text{X: x, Y: y + dy + float64(0.35*size), Anchor: scene.Middle, Family: r.family, Size: size, Color: textColor,
				Runs: []scene.Span{{Text: label}}})
		}
	}
	return nil
}

// fillOpacity is a set's fill-opacity: the style's, or 0.1; venn.js's .25
// stays when the style's is not a number.
func fillOpacity(custom map[string]string) float64 {
	v, ok := custom["fill-opacity"]
	if !ok {
		return 0.1
	}
	v = strings.TrimSpace(v)
	scale := 1.0
	if strings.HasSuffix(v, "%") {
		v, scale = strings.TrimSuffix(v, "%"), 0.01
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || !finite(f) {
		return 0.25
	}
	return math.Max(0, math.Min(1, f*scale))
}

// areaPath is intersectionAreaPath: a circle, or the arcs around an
// intersection; none for an empty one.
func areaPath(cs []*circle, dy float64) []scene.Seg {
	for _, c := range cs {
		if c == nil || !finite(c.x, c.y, c.radius) {
			return nil
		}
	}
	if len(cs) == 0 {
		return nil
	}
	_, arcs := intersectionArea(cs)
	var pb scene.PathBuilder
	switch len(arcs) {
	case 0:
		return nil
	case 1:
		c := arcs[0].circle
		pb.MoveTo(c.x-c.radius, c.y+dy).
			ArcTo(c.radius, c.radius, 0, true, false, c.x+c.radius, c.y+dy).
			ArcTo(c.radius, c.radius, 0, true, false, c.x-c.radius, c.y+dy)
	default:
		pb.MoveTo(arcs[0].p2.x, arcs[0].p2.y+dy)
		for _, a := range arcs {
			pb.ArcTo(a.circle.radius, a.circle.radius, 0, a.large, a.sweep, a.p1.x, a.p1.y+dy)
		}
	}
	return pb.Segs
}

// textNodes is renderTextNodes: an area's text nodes in a grid about its
// text centre, each an HTML span centred in its cell, wrapped at the
// cell's width and not clipped.
func (r *renderer) textNodes(nodes []TextNode, sets []Subset, circles *object, centres map[string]point, dy float64) {
	labelled := map[string]bool{}
	for _, s := range sets {
		labelled[strings.Join(s.Sets, "|")] = s.Label != ""
	}
	var order []string
	byArea := map[string][]TextNode{}
	for _, n := range nodes {
		k := strings.Join(n.Sets, "|")
		if byArea[k] == nil {
			order = append(order, k)
		}
		byArea[k] = append(byArea[k], n)
	}
	st := text.Style{Family: r.family, Size: 40 * r.scale}
	asc, desc := r.ctx.Fonts.Extents(st)
	setColor := style.Color(r.ctx.Theme.Get("vennSetTextColor"))
	if setColor.IsNone() {
		setColor = scene.RGB(0, 0, 0)
	}
	s := r.scale
	for _, k := range order {
		hasLabel, ok := labelled[k]
		centre, has := centres[strings.ReplaceAll(k, "|", ",")]
		if !ok || !has {
			continue
		}
		minRadius, inner := math.Inf(1), math.Inf(1)
		for _, id := range strings.Split(k, "|") {
			c := circles.get(id)
			minRadius = math.Min(minRadius, c.radius)
			inner = math.Min(inner, c.radius-math.Hypot(centre.x-c.x, centre.y-c.y))
		}
		innerRadius := 0.0
		if finite(inner) {
			innerRadius = math.Max(0, inner)
		}
		if innerRadius == 0 && finite(minRadius) {
			innerRadius = minRadius * 0.6
		}
		innerWidth := math.Max(80*s, innerRadius*2*0.95)
		innerHeight := math.Max(60*s, innerRadius*2*0.95)
		group := byArea[k]
		offset := 0.0
		if hasLabel {
			offset = math.Min(32*s, innerRadius*0.25)
		}
		if len(group) <= 2 {
			offset += float64(30 * s)
		}
		startX := centre.x - innerWidth/2
		startY := centre.y - innerHeight/2 + offset + dy
		cols := max(1, int(math.Ceil(math.Sqrt(float64(len(group))))))
		rows := max(1, (len(group)+cols-1)/cols)
		cellW, cellH := innerWidth/float64(cols), innerHeight/float64(rows)
		for i, n := range group {
			x := startX + float64(cellW*(float64(i%cols)+0.5))
			y := startY + float64(cellH*(float64(i/cols)+0.5))
			if !finite(x, y) {
				continue
			}
			c := setColor
			if v := r.styles[n.ID]["color"]; v != "" {
				c = style.Color(v)
			}
			lines := r.ctx.Fonts.Wrap(strings.Join(strings.Fields(first(n.Label, n.ID)), " "), st, cellW*0.9)
			top := y - float64(float64(len(lines))*(asc+desc)/2)
			for j, l := range lines {
				r.items = append(r.items, &scene.Text{X: x, Y: top + float64(float64(j)*(asc+desc)) + asc, Anchor: scene.Middle,
					Family: r.family, Size: st.Size, Color: c, Runs: []scene.Span{{Text: l}}})
			}
		}
	}
}

// first is the first non-empty value.
func first(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// orZero is v, or 0 when SVG cannot read it ("NaN", "Infinity").
func orZero(v float64) float64 {
	if !finite(v) {
		return 0
	}
	return v
}

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}
