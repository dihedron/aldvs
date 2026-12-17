// Package eventmodeling draws event models: frames of a timeline (UI,
// commands, read models, events, processors) set in swimlanes by kind and
// joined by arrows, as mermaid.js 12.2.0's eventmodeling diagram.
package eventmodeling

import (
	"errors"
	"html"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/common"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/style"
	"github.com/dihedron/aldvs/internal/mermaid/text"
)

func init() { diagram.Register("eventmodeling", Render) }

// mermaid's diagramProps.
const (
	swimlaneMinHeight = 70
	swimlanePadding   = 15
	swimlaneGap       = 10
	boxPadding        = 10
	boxOverlap        = 90
	boxMinWidth       = 80
	boxMaxWidth       = 450
	boxMinHeight      = 80
	boxMaxHeight      = 750
	contentStartX     = 250
	textMaxWidth      = boxMaxWidth - 2*boxPadding
	boxTextPadding    = 10
	fontSize          = 16
	// codeStyle is the <code> element of a frame's data.
	codeStyle = `<code style="text-align: left; display: block;max-width:430px">`
)

// labelFamily is wrapLabelConfig's font, which measures the labels.
const labelFamily = `"trebuchet ms", verdana, arial, sans-serif`

type swimlane struct {
	index           int
	label           string
	r, y            float64
	height, maxSize float64
}

type box struct {
	x, r, w, h float64
	lane       *swimlane
	frame      *Frame
	nameLines  []string // the wrapped name, as HTML
	data       string   // the data, as HTML; "" with hasData is an empty block
	hasData    bool
}

type relation struct{ source, target *box }

type renderer struct {
	ctx  *diagram.Context
	font text.Style // wrapLabelConfig's, which measures the labels
	asc  float64
	desc float64
}

// Render draws an event model as mermaid's eventmodeling renderer.
func Render(code string, ctx *diagram.Context) (*scene.Scene, error) {
	m, err := Parse(code)
	if err != nil {
		return nil, err
	}
	r := &renderer{ctx: ctx, font: text.Style{Family: labelFamily, Size: fontSize, Weight: 700}}
	r.asc, r.desc = ctx.Fonts.Extents(r.font)
	boxes, rels, lanes, maxR, err := r.layout(m)
	if err != nil {
		return nil, err
	}
	return r.draw(boxes, rels, lanes, maxR), nil
}

// layout is the db's getState: each frame positioned, then its relation.
func (r *renderer) layout(m *Model) ([]*box, []relation, []*swimlane, float64, error) {
	lanes := map[int]*swimlane{}
	var boxes []*box
	var rels []relation
	maxR := 0.0
	prevLane := -1
	for i := range m.Frames {
		f := &m.Frames[i]
		b, err := r.content(f, m.Data)
		if err != nil {
			return nil, nil, nil, 0, err
		}
		// evolveFramePositioned.
		index, label := laneOf(f, lanes)
		lane := lanes[index]
		if lane == nil {
			lane = &swimlane{index: index, label: label, height: swimlaneMinHeight, maxSize: swimlaneMinHeight}
		}
		x := float64(contentStartX)
		if prev := lanes[prevLane]; prevLane >= 0 && prev != nil {
			switch {
			case prev.index == lane.index && lane.r != 0:
				x = lane.r + boxPadding
			case len(boxes) > 0:
				x = boxes[len(boxes)-1].r - boxOverlap + boxPadding
			}
		}
		b.x, b.lane = x, lane
		b.r = x + b.w + boxPadding
		maxR = b.r
		for _, l := range lanes {
			maxR = math.Max(maxR, l.r)
		}
		lane.r = x + b.w
		lane.maxSize = math.Max(lane.maxSize, b.h)
		lane.height = math.Max(swimlaneMinHeight, lane.maxSize) + 2*swimlanePadding
		lanes[index] = lane
		prevLane = index
		boxes = append(boxes, b)
		sorted := sortedLanes(lanes)
		for k, l := range sorted {
			if k == 0 {
				l.y = 0
			} else {
				l.y = sorted[k-1].y + sorted[k-1].height + swimlaneGap
			}
		}

		// decidePositionRelation.
		if i == 0 && len(f.Sources) == 0 {
			continue
		}
		if len(f.Sources) > 0 {
			for j := range m.Frames {
				if slices.Contains(f.Sources, m.Frames[j].Name) {
					if src := findBox(boxes, m.Frames[j].Name); src != nil {
						rels = append(rels, relation{src, b})
					}
				}
			}
			continue
		}
		if f.Reset {
			continue
		}
		for k := i - 1; k >= 0; k-- {
			if boxes[k].lane.index != lane.index {
				rels = append(rels, relation{boxes[k], b})
				break
			}
		}
	}
	return boxes, rels, sortedLanes(lanes), maxR, nil
}

func findBox(boxes []*box, name string) *box {
	for _, b := range boxes {
		if b.frame.Name == name {
			return b
		}
	}
	return nil
}

func sortedLanes(lanes map[int]*swimlane) []*swimlane {
	out := make([]*swimlane, 0, len(lanes))
	for _, l := range lanes {
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b *swimlane) int { return a.index - b.index })
	return out
}

// laneOf is calculateSwimlaneProps. mermaid's lanes never record their
// namespace, so a namespaced frame always opens a lane of its own.
func laneOf(f *Frame, lanes map[int]*swimlane) (int, string) {
	ns := ""
	if parts := strings.Split(f.Entity, "."); len(parts) == 2 {
		ns = parts[0]
	}
	next := func(lo, hi int) int {
		n := lo
		for k := range lanes {
			if k > lo && k < hi && k > n {
				n = k
			}
		}
		return n + 1
	}
	switch f.Type {
	case "ui", "pcr", "processor":
		if ns != "" {
			return next(0, 100), "UI/A: " + ns
		}
		return 0, "UI/Automation"
	case "rmo", "readmodel", "cmd", "command":
		if ns != "" {
			return next(100, 200), "C/RM: " + ns
		}
		return 100, "Command/Read Model"
	}
	if ns != "" {
		return next(200, 300), "Stream: " + ns
	}
	return 200, "Events"
}

func extractName(entity string) string {
	if parts := strings.Split(entity, "."); len(parts) == 2 {
		return parts[1]
	}
	return entity
}

// content is calculateTextProps and decidePositionFrame: the label's HTML,
// measured as SVG text (its markup included) as mermaid.js measures it,
// and the box's size.
func (r *renderer) content(f *Frame, data map[string]string) (*box, error) {
	b := &box{frame: f}
	name, err := r.wrapLabel(common.SanitizeText(extractName(f.Entity)), textMaxWidth)
	if err != nil {
		return nil, err
	}
	b.nameLines = lineBreak.Split(name, -1)
	content := "<b>" + name + "</b>"
	if f.HasInline {
		s := f.Inline
		s = s[strings.IndexByte(s, '{')+1:]
		s = beforeLastBrace(s)
		if b.data, err = r.dataHTML(s); err != nil {
			return nil, err
		}
		b.hasData = true
	}
	if f.HasDataRef {
		if block, ok := data[f.DataRef]; ok {
			s := block[strings.Index(block, "{\n")+2:]
			s = beforeLastBrace(s)
			if b.data, err = r.dataHTML(s); err != nil {
				return nil, err
			}
			b.data += "<br/>"
			b.hasData = true
		}
	}
	if b.hasData {
		content += "<br/><br/>" + codeStyle + b.data + "</code>"
	}
	w, h, err := r.dims(content)
	if err != nil {
		return nil, err
	}
	if b.hasData {
		w /= 3
	}
	b.w = math.Max(boxMinWidth, math.Min(boxMaxWidth, w+2*boxTextPadding)) + 2*boxPadding
	b.h = math.Max(boxMinHeight, math.Min(boxMaxHeight, h+2*boxTextPadding)) + 2*boxPadding
	return b, nil
}

// beforeLastBrace is s.substring(0, s.lastIndexOf("}") - 1): the text up
// to the last closing brace, less the character before it; "" when there
// is none.
func beforeLastBrace(s string) string {
	i := strings.LastIndexByte(s, '}')
	if i <= 0 {
		return ""
	}
	_, n := utf8.DecodeLastRuneInString(s[:i])
	return s[:i-n]
}

func (r *renderer) dataHTML(s string) (string, error) {
	s, err := r.wrapLabel(common.SanitizeText(s), textMaxWidth)
	return strings.ReplaceAll(s, " ", "&nbsp;"), err
}

var (
	lineBreak = regexp.MustCompile(`(?i)<br\s*/?>`)
	spaces    = regexp.MustCompile(`[ \t\r\n\f]+`)
	tags      = regexp.MustCompile(`<[^>]*>`)
)

// errBlank is calculateTextDimensions' error for a line that SVG draws as
// nothing: mermaid.js throws it.
var errBlank = errors.New("eventmodeling: a label line holds only white space")

// dims is calculateTextDimensions: each <br>-separated line set as SVG
// text, the widest's rounded width and the sum of their rounded heights.
func (r *renderer) dims(s string) (float64, float64, error) {
	if s == "" {
		return 0, 0, nil
	}
	w, h := 0.0, 0.0
	for _, l := range lineBreak.Split(s, -1) {
		if l != "" {
			l = strings.TrimSpace(spaces.ReplaceAllString(l, " "))
			if l == "" {
				return 0, 0, errBlank
			}
			left, right := r.ctx.Fonts.Ink(l, r.font)
			w = math.Max(w, math.Round(right-left))
		}
		h += math.Round(r.asc + r.desc)
	}
	return w, h, nil
}

func (r *renderer) width(s string) (float64, error) {
	w, _, err := r.dims(s)
	return w, err
}

// wrapLabel is mermaid's wrapLabel: words fill lines up to maxWidth, a word
// too long for a line is broken with hyphens (breakString).
func (r *renderer) wrapLabel(label string, maxWidth float64) (string, error) {
	if label == "" || lineBreak.MatchString(label) {
		return label, nil
	}
	var lines []string
	next := ""
	words := strings.FieldsFunc(label, func(c rune) bool { return c == ' ' })
	for i, word := range words {
		wl, err := r.width(word + " ")
		if err != nil {
			return "", err
		}
		nl, err := r.width(next)
		if err != nil {
			return "", err
		}
		switch {
		case wl > maxWidth:
			lines = append(lines, next)
			cur := ""
			rs := []rune(word)
			for j, ch := range rs {
				c := cur + string(ch)
				cw, err := r.width(c)
				if err != nil {
					return "", err
				}
				if cw >= maxWidth {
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
			next = word
		case next == "":
			next = word
		default:
			next += " " + word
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
	return strings.Join(out, "<br/>"), nil
}

func (r *renderer) color(name, fallback string) scene.Color {
	if v := r.ctx.Theme.Get(name); v != "" {
		return style.Color(v)
	}
	return style.Color(fallback)
}

// fills are calculateEntityVisualProps' theme variables and defaults.
var fills = map[string][4]string{
	"ui":        {"emUiFill", "white", "emUiStroke", "#dbdada"},
	"pcr":       {"emProcessorFill", "#edb3f6", "emProcessorStroke", "#b88cbf"},
	"processor": {"emProcessorFill", "#edb3f6", "emProcessorStroke", "#b88cbf"},
	"rmo":       {"emReadModelFill", "#d3f1a2", "emReadModelStroke", "#a3b732"},
	"readmodel": {"emReadModelFill", "#d3f1a2", "emReadModelStroke", "#a3b732"},
	"cmd":       {"emCommandFill", "#bcd6fe", "emCommandStroke", "#679ac3"},
	"command":   {"emCommandFill", "#bcd6fe", "emCommandStroke", "#679ac3"},
	"evt":       {"emEventFill", "#ffb778", "emEventStroke", "#c19a0f"},
	"event":     {"emEventFill", "#ffb778", "emEventStroke", "#c19a0f"},
}

// draw is the renderer's draw: swimlanes, boxes, relations; the view box
// is the drawing's bounds and the padding.
func (r *renderer) draw(boxes []*box, rels []relation, lanes []*swimlane, maxR float64) *scene.Scene {
	var items, bounded []scene.Item
	add := func(it scene.Item, inBounds bool) {
		items = append(items, it)
		if inBounds {
			bounded = append(bounded, it)
		}
	}
	family := r.ctx.Theme.Get("fontFamily")
	if family == "" {
		family = labelFamily
	}
	textColor := r.color("textColor", "#333")
	laneFill := r.color("emSwimlaneBackgroundOdd", "rgb(250,250,250)")
	laneStroke := r.color("emSwimlaneBackgroundStroke", "rgb(240,240,240)")
	for _, l := range lanes {
		add(&scene.Path{Segs: scene.RectPath(0, l.y, maxR+swimlanePadding, l.height, 3, 3), Fill: laneFill, Stroke: laneStroke, StrokeWidth: 1}, true)
		add(&scene.Text{X: 30, Y: l.y + 30, Family: family, Size: fontSize, Color: textColor,
			Runs: []scene.Span{{Text: l.label, Weight: 700}}}, true)
	}
	for _, b := range boxes {
		y := b.lane.y + swimlanePadding
		v := fills[b.frame.Type]
		add(&scene.Path{Segs: scene.RectPath(b.x, y, b.w, b.h, 3, 3), Fill: r.color(v[0], v[1]), Stroke: r.color(v[2], v[3]), StrokeWidth: 1}, true)
		for _, t := range r.label(b, family, y) {
			add(t, false)
		}
	}
	relStroke := r.color("emRelationStroke", "#000")
	arrow := r.color("emArrowhead", "#000000")
	for _, rel := range rels {
		s, t := rel.source, rel.target
		sy, ty := s.lane.y+swimlanePadding, t.lane.y+swimlanePadding
		x1, x2 := s.x+s.w*2/3, t.x+t.w/3
		y1, y2 := sy+s.h, ty
		if sy > ty {
			y1, y2 = sy, ty+t.h
		}
		var pb scene.PathBuilder
		pb.MoveTo(x1, y1).LineTo(x2, y2)
		add(&scene.Path{Segs: pb.Segs, Stroke: relStroke, StrokeWidth: 1}, true)
		// The marker: 0 0, 10 3.5, 0 7, its point (10, 3.5) at the end.
		if d := math.Hypot(x2-x1, y2-y1); d > 0 {
			ux, uy := (x2-x1)/d, (y2-y1)/d
			pt := func(a, c float64) scene.Pt { return scene.Pt{X: x2 + a*ux - c*uy, Y: y2 + a*uy + c*ux} }
			add(&scene.Path{Segs: scene.Polygon(pt(0, 0), pt(-10, -3.5), pt(-10, 3.5)), Fill: arrow}, false)
		}
	}
	vb, _ := scene.BoundsOf(bounded, r.ctx.TextBox)
	pad := r.ctx.Config.Num("eventmodeling.padding", 30)
	return &scene.Scene{ViewBox: scene.Rect{X: vb.X - pad, Y: vb.Y - pad, W: vb.W + 2*pad, H: vb.H + 2*pad}, Items: items}
}

// label sets a box's HTML label as a browser lays it out in the
// foreignObject: the name centered, bold; then an empty line and the data
// in a monospace block on the left, wrapped at its spaces; all centered
// down the box. The foreignObject clips what overflows it.
func (r *renderer) label(b *box, family string, boxY float64) []scene.Item {
	cx, cy := b.x+boxPadding, boxY+boxPadding
	cw, ch := b.w-2*boxPadding, b.h-2*boxPadding
	name := text.Style{Family: family, Size: fontSize, Weight: 700}
	mono := text.Style{Family: "monospace", Size: fontSize}
	type line struct {
		s    string
		st   text.Style
		code bool
	}
	var lines []line
	for _, l := range b.nameLines {
		for _, w := range r.ctx.Fonts.Wrap(htmlText(l), name, cw) {
			lines = append(lines, line{w, name, false})
		}
	}
	if b.hasData {
		lines = append(lines, line{"", name, false})
		parts := lineBreak.Split(b.data, -1)
		if len(parts) > 1 && parts[len(parts)-1] == "" { // a <br> ending a block adds no line
			parts = parts[:len(parts)-1]
		}
		for _, p := range parts {
			for _, w := range r.ctx.Fonts.Wrap(htmlText(p), mono, math.Min(textMaxWidth, cw)) {
				lines = append(lines, line{w, mono, true})
			}
		}
	}
	heights := make([]float64, len(lines))
	total := 0.0
	for i, l := range lines {
		a, d := r.ctx.Fonts.Extents(l.st)
		heights[i] = a + d
		total += heights[i]
	}
	top := cy + math.Max(0, (ch-total)/2)
	black := scene.RGB(0, 0, 0)
	var out []scene.Item
	for i, l := range lines {
		bottom := top + heights[i]
		// shortcut: a line partly below the box is dropped, not clipped.
		if bottom > cy+ch+0.5 {
			break
		}
		a, _ := r.ctx.Fonts.Extents(l.st)
		if s := r.fit(l.s, l.st, cw); s != "" {
			t := &scene.Text{X: cx + cw/2, Y: top + a, Anchor: scene.Middle, Family: l.st.Family, Size: fontSize, Color: black,
				Runs: []scene.Span{{Text: s, Weight: l.st.Weight}}}
			if l.code {
				t.X, t.Anchor = cx, scene.Start
			}
			out = append(out, t)
		}
		top = bottom
	}
	return out
}

// fit cuts s to width: the foreignObject clips a line that overflows it.
func (r *renderer) fit(s string, st text.Style, width float64) string {
	for s != "" && r.ctx.Fonts.Width(s, st) > width {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	return s
}

// htmlText is the text an HTML fragment shows: tags off, entities decoded,
// white space collapsed.
func htmlText(s string) string {
	s = html.UnescapeString(tags.ReplaceAllString(s, ""))
	return strings.TrimSpace(spaces.ReplaceAllString(s, " "))
}
