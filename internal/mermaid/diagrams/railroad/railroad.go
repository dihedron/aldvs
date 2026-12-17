// Package railroad is mermaid's railroad diagrams (diagrams/railroad):
// grammar rules drawn as tracks through terminals and nonterminals, read
// from mermaid's own notation or from EBNF, ABNF or PEG.
package railroad

import (
	"math"
	"regexp"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/common"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/style"
	"github.com/dihedron/aldvs/internal/mermaid/text"
)

func init() {
	for id, parse := range parsers {
		diagram.Register(id, func(code string, ctx *diagram.Context) (*scene.Scene, error) {
			g, err := parse(code)
			if err != nil {
				return nil, err
			}
			return draw(g, ctx), nil
		})
	}
}

// options are buildRailroadStyleOptions': the theme's colors and font,
// the railroad configuration's sizes.
type options struct {
	padding, vSep, hSep, arc, fontSize, strokeWidth, markerRadius float64
	family                                                        string
	terminalFill, terminalStroke, terminalText                    scene.Color
	nonTerminalFill, nonTerminalStroke, nonTerminalText           scene.Color
	line, marker, specialFill, specialStroke, ruleName            scene.Color
}

var (
	colorValue = regexp.MustCompile(`(?i)^#(?:[\da-f]{3,4}|[\da-f]{6}|[\da-f]{8})$|^(?:rgb|rgba|hsl|hsla|hwb|lab|lch|oklab|oklch)\([\d\s%+,./-]+\)$|^[a-z]+$`)
	fontFamily = regexp.MustCompile(`^[\w "',.-]+$`)
)

func newOptions(ctx *diagram.Context) options {
	th, cfg := ctx.Theme, ctx.Config
	// pick is the first theme variable set, if a valid color, else def.
	pick := func(key, def string, names ...string) scene.Color {
		v := cfg.Str("railroad."+key, "")
		if !colorValue.MatchString(v) {
			v = ""
			for _, n := range names {
				if v = th.Get(n); v != "" {
					break
				}
			}
			if !colorValue.MatchString(v) {
				v = def
			}
		}
		return style.Color(v)
	}
	num := func(key string, def float64) float64 {
		if v := cfg.Num("railroad."+key, def); v >= 0 && !math.IsInf(v, 0) && !math.IsNaN(v) {
			return v
		}
		return def
	}
	family := th.Get("fontFamily")
	if !fontFamily.MatchString(family) {
		family = "monospace"
	}
	if f := cfg.Str("railroad.fontFamily", ""); fontFamily.MatchString(f) {
		family = f
	}
	size := style.Px(th.Get("fontSize"), 14)
	if size <= 0 {
		size = 14
	}
	return options{
		padding: num("padding", 10), vSep: num("verticalSeparation", 8), hSep: num("horizontalSeparation", 10),
		arc: num("arcRadius", 10), fontSize: num("fontSize", size), strokeWidth: num("strokeWidth", 2),
		markerRadius: num("markerRadius", 5), family: family,
		terminalFill:      pick("terminalFill", "#FFFFC0", "secondBkg", "secondaryColor"),
		terminalStroke:    pick("terminalStroke", "#000000", "secondaryBorderColor", "lineColor"),
		terminalText:      pick("terminalTextColor", "#000000", "secondaryTextColor", "textColor"),
		nonTerminalFill:   pick("nonTerminalFill", "#FFFFFF", "mainBkg", "background"),
		nonTerminalStroke: pick("nonTerminalStroke", "#000000", "primaryBorderColor", "lineColor"),
		nonTerminalText:   pick("nonTerminalTextColor", "#000000", "primaryTextColor", "textColor"),
		line:              pick("lineColor", "#000000", "lineColor"),
		marker:            pick("markerFill", "#000000", "lineColor"),
		specialFill:       pick("specialFill", "#F0E0FF", "tertiaryColor", "secondaryColor"),
		specialStroke:     pick("specialStroke", "#8800CC", "tertiaryBorderColor", "secondaryBorderColor"),
		ruleName:          pick("ruleNameColor", "#000066", "titleColor", "textColor"),
	}
}

type renderer struct {
	ctx *diagram.Context
	o   options
}

// box is an expression drawn at the origin: its width, and its height
// above and below the track.
type box struct {
	g        *scene.Group
	w, up, h float64
}

// measure is Chrome's getBBox of the text: its advance and its glyphs'
// ink across, the font's line height; nothing for a text that is blank once
// SVG has stripped and collapsed its spaces.
func (r *renderer) measure(s string) (w, h float64) {
	s = strings.TrimSpace(blanks.ReplaceAllString(strings.ReplaceAll(s, "\n", ""), " "))
	if s == "" {
		return 0, 0
	}
	st := text.Style{Family: r.o.family, Size: r.o.fontSize}
	a, d := r.ctx.Fonts.Extents(st)
	left, right := r.ctx.Fonts.Ink(s, st)
	return right - left, a + d
}

var blanks = regexp.MustCompile(`[ \t]+`)

func (r *renderer) track(b *scene.PathBuilder) *scene.Path {
	return &scene.Path{Segs: b.Segs, Stroke: r.o.line, StrokeWidth: r.o.strokeWidth}
}

func (r *renderer) hline(x1, x2, y float64) *scene.Path {
	var b scene.PathBuilder
	b.MoveTo(x1, y).LineTo(x2, y)
	return r.track(&b)
}

// label is a terminal, nonterminal or special: text in a box.
func (r *renderer) label(s string, rx float64, fill, stroke, color scene.Color, dash []float64) box {
	tw, th := r.measure(s)
	w, h := tw+2*r.o.padding, th+2*r.o.padding
	return box{g: &scene.Group{Items: []scene.Item{
		&scene.Path{Segs: scene.RectPath(0, 0, w, h, rx, rx), Fill: fill, Stroke: stroke, StrokeWidth: r.o.strokeWidth, Dash: dash},
		&scene.Text{X: w / 2, Y: h / 2, Anchor: scene.Middle, Baseline: scene.MiddleBaseline, Family: r.o.family,
			Size: r.o.fontSize, Color: color, Runs: []scene.Span{{Text: s}}},
	}}, w: w, up: h / 2, h: h}
}

func place(b box, x, y float64) *scene.Group {
	b.g.Transform = scene.Translate(x, y)
	return b.g
}

func (r *renderer) expr(n *Node) box {
	o := r.o
	switch n.Kind {
	case Terminal:
		return r.label(n.Text, 10, o.terminalFill, o.terminalStroke, o.terminalText, nil)
	case NonTerminal:
		return r.label(n.Text, 0, o.nonTerminalFill, o.nonTerminalStroke, o.nonTerminalText, nil)
	case Special:
		return r.label("? "+n.Text+" ?", 0, o.specialFill, o.specialStroke, o.nonTerminalText, []float64{5, 3})
	case Sequence:
		return r.sequence(n.Items)
	case Choice:
		return r.choice(n.Items)
	case Optional:
		return r.optional(n.Item)
	}
	return r.repetition(n.Item, n.Min)
}

func (r *renderer) sequence(items []*Node) box {
	bs := make([]box, len(items))
	w, up, down := 0.0, 0.0, 0.0
	for i, n := range items {
		bs[i] = r.expr(n)
		w += bs[i].w
		up, down = math.Max(up, bs[i].up), math.Max(down, bs[i].h-bs[i].up)
	}
	w += float64(len(bs)-1) * r.o.hSep
	g := &scene.Group{}
	x := 0.0
	for i, b := range bs {
		g.Items = append(g.Items, place(b, x, up-b.up))
		if i < len(bs)-1 {
			g.Items = append(g.Items, r.hline(x+b.w, x+b.w+r.o.hSep, up))
		}
		x += b.w + r.o.hSep
	}
	return box{g: g, w: w, up: up, h: up + down}
}

func (r *renderer) choice(items []*Node) box {
	bs := make([]box, len(items))
	maxW, total := 0.0, 0.0
	for i, n := range items {
		bs[i] = r.expr(n)
		maxW = math.Max(maxW, bs[i].w)
		total += bs[i].h
	}
	total += float64(len(bs)-1) * r.o.vSep
	a := r.o.arc
	w := maxW + 4*a
	g := &scene.Group{}
	center := total / 2
	y := 0.0
	for _, b := range bs {
		cy := y + b.up
		x := 2*a + (maxW-b.w)/2
		g.Items = append(g.Items, place(b, x, y))
		below := cy > center
		s := 1.0
		if !below {
			s = -1
		}
		var left, right scene.PathBuilder
		if cy == center {
			left.MoveTo(0, center).LineTo(x, cy)
			right.MoveTo(x+b.w, cy).LineTo(w, center)
		} else {
			left.MoveTo(0, center).ArcTo(a, a, 0, false, below, a, center+s*a).
				LineTo(a, cy-s*a).ArcTo(a, a, 0, false, !below, 2*a, cy).LineTo(x, cy)
			right.MoveTo(x+b.w, cy).LineTo(w-2*a, cy).ArcTo(a, a, 0, false, !below, w-a, cy-s*a).
				LineTo(w-a, center+s*a).ArcTo(a, a, 0, false, below, w, center)
		}
		g.Items = append(g.Items, r.track(&left), r.track(&right))
		y += b.h + r.o.vSep
	}
	return box{g: g, w: w, up: center, h: total}
}

// bypass is the track over an optional or a repetition from (0, cy) to
// (w, cy) along y = 0.
func (r *renderer) bypass(w, cy float64) *scene.Path {
	a := r.o.arc
	var b scene.PathBuilder
	b.MoveTo(0, cy).ArcTo(a, a, 0, false, false, a, cy-a).LineTo(a, a).ArcTo(a, a, 0, false, true, 2*a, 0).
		LineTo(w-2*a, 0).ArcTo(a, a, 0, false, true, w-a, a).LineTo(w-a, cy-a).ArcTo(a, a, 0, false, false, w, cy)
	return r.track(&b)
}

func (r *renderer) optional(n *Node) box {
	in := r.expr(n)
	a := r.o.arc
	w, h := in.w+4*a, in.h+2*a
	cy := 2*a + in.up
	g := &scene.Group{Items: []scene.Item{place(in, 2*a, 2*a), r.hline(0, 2*a, cy), r.hline(2*a+in.w, w, cy), r.bypass(w, cy)}}
	return box{g: g, w: w, up: cy, h: h}
}

func (r *renderer) repetition(n *Node, lo int) box {
	in := r.expr(n)
	a := r.o.arc
	w := in.w + 4*a
	h, top := in.h+2*a, 0.0
	if lo == 0 {
		h, top = h+2*a, 2*a
	}
	cy := top + in.up
	ex := 2*a + in.w
	loop := top + in.h + a
	var b scene.PathBuilder
	b.MoveTo(ex, cy).ArcTo(a, a, 0, false, true, ex+a, cy+a).LineTo(ex+a, loop).ArcTo(a, a, 0, false, true, ex, loop+a).
		LineTo(2*a, loop+a).ArcTo(a, a, 0, false, true, a, loop).LineTo(a, cy+a).ArcTo(a, a, 0, false, true, 2*a, cy)
	g := &scene.Group{Items: []scene.Item{place(in, 2*a, top), r.hline(0, 2*a, cy), r.hline(ex, w, cy), r.track(&b)}}
	if lo == 0 {
		g.Items = append(g.Items, r.bypass(w, cy))
	}
	return box{g: g, w: w, up: cy, h: h}
}

// draw is renderDiagram: the rules one under the other, each its name,
// a start marker, its definition and an end marker.
func draw(gr *Grammar, ctx *diagram.Context) *scene.Scene {
	if len(gr.Rules) == 0 {
		return &scene.Scene{ViewBox: scene.Rect{W: 200, H: 100}}
	}
	r := &renderer{ctx: ctx, o: newOptions(ctx)}
	o := r.o
	var items []scene.Item
	y, maxW := o.padding, 0.0
	for _, rule := range gr.Rules {
		name := common.SanitizeText(rule.Name) + " ="
		nameW, _ := r.measure(name)
		nameW += 20
		defX := nameW + 20
		def := r.expr(sanitize(rule.Def))
		base := math.Max(20, def.up)
		defY := base - def.up
		endX := defX + def.w + 10
		g := &scene.Group{Transform: scene.Translate(0, y), Items: []scene.Item{
			&scene.Group{Transform: scene.Translate(defX, defY), Items: []scene.Item{def.g}},
			&scene.Text{X: 0, Y: base, Family: o.family, Size: o.fontSize, Color: o.ruleName, Runs: []scene.Span{{Text: name, Weight: 700}}},
			&scene.Path{Segs: scene.Ellipse(nameW, base, o.markerRadius, o.markerRadius), Fill: o.marker},
			&scene.Path{Segs: scene.Ellipse(endX, base, o.markerRadius, o.markerRadius), Fill: o.marker},
			r.hline(nameW+o.markerRadius, defX, base),
			r.hline(defX+def.w, endX-o.markerRadius, base),
		}}
		items = append(items, g)
		y += math.Max(40, defY+def.h+2*o.padding) + o.vSep
		maxW = math.Max(maxW, endX+o.markerRadius)
	}
	return &scene.Scene{ViewBox: scene.Rect{W: maxW + 2*o.padding, H: y + o.padding}, Items: items}
}

// sanitize is the database's: every text through sanitizeText.
func sanitize(n *Node) *Node {
	c := *n
	c.Text = common.SanitizeText(n.Text)
	if n.Item != nil {
		c.Item = sanitize(n.Item)
	}
	c.Items = make([]*Node, len(n.Items))
	for i, it := range n.Items {
		c.Items[i] = sanitize(it)
	}
	return &c
}
