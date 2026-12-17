// Package ishikawa is mermaid's ishikawa (fishbone) diagram
// (diagrams/ishikawa): the effect at the head of a spine, causes on bones
// above and below it, sub-causes on smaller bones off theirs.
package ishikawa

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/style"
	"github.com/dihedron/aldvs/internal/mermaid/text"
)

func init() {
	diagram.Register("ishikawa", Render)
}

// The layout constants of ishikawaRenderer.ts.
const (
	spineBase    = 250.0
	boneStub     = 30.0
	boneBase     = 60.0
	bonePerChild = 5.0
)

var cosA, sinA = math.Cos(82 * math.Pi / 180), math.Sin(82 * math.Pi / 180)

type renderer struct {
	ctx                    *diagram.Context
	family                 string
	fontSize, textSize, lh float64
	line, bkg, text        scene.Color
	items                  []scene.Item
	heads                  map[scene.Item]bool // markers, outside getBBox
}

// Render draws an ishikawa diagram as mermaid's classic look (the
// hand-drawn look is drawn with plain lines too).
func Render(code string, ctx *diagram.Context) (*scene.Scene, error) {
	root, err := Parse(code)
	if err != nil {
		return nil, err
	}
	if root == nil { // mermaid.js draws nothing
		return &scene.Scene{}, nil
	}
	th := ctx.Theme
	fontSize := ctx.Config.Num("fontSize", 16)
	r := &renderer{
		ctx: ctx, family: th.Get("fontFamily"), fontSize: fontSize,
		textSize: style.Px(th.Get("fontSize"), 16), lh: fontSize * 1.05,
		line: style.Color(th.Get("lineColor")), bkg: style.Color(th.Get("mainBkg")), text: style.Color(th.Get("textColor")),
		heads: map[scene.Item]bool{},
	}
	causes := root.Children
	spineX, spineY := 0.0, spineBase
	var upperLen, lowerLen float64
	if len(causes) > 0 {
		spineX = -20
		var upper, lower []*Node
		for i, c := range causes {
			if i%2 == 0 {
				upper = append(upper, c)
			} else {
				lower = append(lower, c)
			}
		}
		ut, um := sideStats(upper)
		lt, lm := sideStats(lower)
		upperLen, lowerLen = spineBase, spineBase
		if total := ut + lt; total > 0 {
			pool, minLen := spineBase*2, spineBase*0.3
			upperLen = math.Max(minLen, pool*float64(ut)/float64(total))
			lowerLen = math.Max(minLen, pool*float64(lt)/float64(total))
		}
		minSpacing := fontSize * 2
		upperLen = math.Max(upperLen, float64(um)*minSpacing)
		lowerLen = math.Max(lowerLen, float64(lm)*minSpacing)
		spineY = math.Max(upperLen, spineBase)
	}
	spine := &scene.Path{Stroke: r.line, StrokeWidth: 2}
	r.items = append(r.items, spine)
	r.head(root.Text, spineY)
	for p := 0; p < (len(causes)+1)/2; p++ {
		var texts []scene.Item
		r.branch(causes[2*p], spineX, spineY, -1, upperLen, &texts)
		if 2*p+1 < len(causes) {
			r.branch(causes[2*p+1], spineX, spineY, 1, lowerLen, &texts)
		}
		spineX = math.Inf(1)
		for _, t := range texts {
			spineX = math.Min(spineX, r.textBox(t.(*scene.Text)).X)
		}
	}
	var b scene.PathBuilder
	b.MoveTo(spineX, spineY).LineTo(0, spineY)
	spine.Segs = b.Segs
	var boxed []scene.Item
	for _, it := range r.items {
		if !r.heads[it] {
			boxed = append(boxed, it)
		}
	}
	vb, _ := scene.BoundsOf(boxed, r.textBox)
	pad := ctx.Config.Num("ishikawa.diagramPadding", 20)
	return &scene.Scene{ViewBox: scene.Rect{X: vb.X - pad, Y: vb.Y - pad, W: vb.W + 2*pad, H: vb.H + 2*pad}, Items: r.items}, nil
}

// sideStats is the causes' descendants in all and the most under one.
func sideStats(nodes []*Node) (total, most int) {
	var count func(n *Node) int
	count = func(n *Node) int {
		s := 0
		for _, c := range n.Children {
			s += 1 + count(c)
		}
		return s
	}
	for _, n := range nodes {
		d := count(n)
		total += d
		most = max(most, d)
	}
	return total, most
}

// head is drawHead: the effect's label in a fish head at (0, y).
func (r *renderer) head(label string, y float64) {
	maxChars := max(6, int(math.Floor(110/(r.fontSize*0.6))))
	texts := r.lines(wrapText(label, maxChars), 0, 0, scene.Middle, scene.MiddleBaseline, 14, 600)
	tb := r.box(texts)
	w, h := math.Max(60, tb.W+6), math.Max(40, tb.H*2+40)
	var b scene.PathBuilder
	b.MoveTo(0, y-h/2).LineTo(0, y+h/2).QuadTo(w*2.4, y, 0, y-h/2).Close()
	r.items = append(r.items, &scene.Path{Segs: b.Segs, Fill: r.bkg, Stroke: r.line, StrokeWidth: 2})
	dx, dy := (w-tb.W)/2-tb.X+3, y-tb.Y-tb.H/2
	for _, t := range texts {
		t.X += dx
		t.Y += dy
		r.items = append(r.items, t)
	}
}

// branch is drawBranch: a cause's bone from the spine at (x, y), up (dir
// -1) or down (1), its label box at the end, and its sub-causes' bones.
// The texts drawn are added to texts.
func (r *renderer) branch(n *Node, x, y, dir, length float64, texts *[]scene.Item) {
	lineLen := length * 0.2
	if len(n.Children) > 0 {
		lineLen = length
	}
	dx, dy := -cosA*lineLen, sinA*lineLen*dir
	endX, endY := x+dx, y+dy
	r.bone(x, y, endX, endY, 2)
	lt := r.lines(n.Text, endX, endY+11*dir, scene.Middle, scene.MiddleBaseline, r.textSize, 0)
	tb := r.box(lt)
	r.items = append(r.items, &scene.Path{Segs: scene.RectPath(tb.X-20, tb.Y-2, tb.W+40, tb.H+4, 0, 0), Fill: r.bkg, Stroke: r.line, StrokeWidth: 2})
	r.add(lt, texts)
	if len(n.Children) == 0 {
		return
	}
	entries, yOrder := flatten(n.Children, dir)
	ys := make([]float64, len(entries))
	for slot, i := range yOrder {
		ys[i] = y + dy*float64(slot+1)/float64(len(entries)+1)
	}
	type bone struct {
		x0, y0, x1, y1  float64
		children, drawn int
	}
	bones := map[int]*bone{-1: {x, y, endX, endY, len(n.Children), 0}}
	odd := scene.Hanging
	if dir < 0 {
		odd = scene.Alphabetic
	}
	for i, e := range entries {
		yy := ys[i]
		par := bones[e.parent]
		var bx0, by0, bx1 float64
		if e.depth%2 == 0 {
			t := 0.5
			if d := par.y1 - par.y0; d != 0 {
				t = (yy - par.y0) / d
			}
			bx0, by0 = lerp(par.x0, par.x1, t), yy
			bx1 = bx0 - boneStub
			if e.children > 0 {
				bx1 = bx0 - (boneBase + float64(e.children)*bonePerChild)
			}
			r.bone(bx0, yy, bx1, yy, 1)
			r.add(r.lines(e.text, bx1, yy, scene.End, scene.MiddleBaseline, r.textSize, 0), texts)
		} else {
			k := par.drawn
			par.drawn++
			bx0 = lerp(par.x0, par.x1, float64(par.children-k)/float64(par.children+1))
			by0 = par.y0
			bx1 = bx0 + -cosA*((yy-by0)/(sinA*dir))
			r.bone(bx0, by0, bx1, yy, 1)
			r.add(r.lines(e.text, bx1, yy, scene.End, odd, r.textSize, 0), texts)
		}
		if e.children > 0 {
			bones[i] = &bone{bx0, by0, bx1, yy, e.children, 0}
		}
	}
}

type flat struct {
	depth, parent, children int
	text                    string
}

// flatten is flattenTree: the sub-causes in drawing order, and the order
// of their rows along the bone (an even depth's row before its children's,
// an odd depth's after).
func flatten(children []*Node, dir float64) (entries []flat, yOrder []int) {
	var walk func(nodes []*Node, pid, depth int)
	walk = func(nodes []*Node, pid, depth int) {
		for j := range nodes {
			c := nodes[j]
			if dir == -1 {
				c = nodes[len(nodes)-1-j]
			}
			idx := len(entries)
			entries = append(entries, flat{depth, pid, len(c.Children), wrapText(c.Text, 15)})
			if depth%2 == 0 {
				yOrder = append(yOrder, idx)
				walk(c.Children, idx, depth+1)
			} else {
				walk(c.Children, idx, depth+1)
				yOrder = append(yOrder, idx)
			}
		}
	}
	walk(children, -1, 2)
	return entries, yOrder
}

// bone is a line from (x0, y0) with mermaid's arrow marker at that end
// (6 stroke widths for its 10 units, pointing at the start).
func (r *renderer) bone(x0, y0, x1, y1, width float64) {
	var b scene.PathBuilder
	b.MoveTo(x0, y0).LineTo(x1, y1)
	ux, uy := 1.0, 0.0
	if l := math.Hypot(x1-x0, y1-y0); l > 0 {
		ux, uy = (x1-x0)/l, (y1-y0)/l
	}
	s := 0.6 * width
	pt := func(u, v float64) scene.Pt {
		return scene.Pt{X: x0 + s*(u*ux-(v-5)*uy), Y: y0 + s*(u*uy+(v-5)*ux)}
	}
	head := &scene.Path{Segs: scene.Polygon(pt(10, 0), pt(0, 5), pt(10, 10)), Fill: r.line}
	r.heads[head] = true
	r.items = append(r.items, &scene.Path{Segs: b.Segs, Stroke: r.line, StrokeWidth: width}, head)
}

var (
	lineBreak = regexp.MustCompile(`<br\s*/?>|\n`)
	spaces    = regexp.MustCompile(`\s+`)
)

// lines is drawMultilineText: one text per line, the lines centred on y.
func (r *renderer) lines(s string, x, y float64, a scene.Anchor, b scene.Baseline, size float64, weight int) []*scene.Text {
	ls := lineBreak.Split(s, -1)
	y -= float64(len(ls)-1) * r.lh / 2
	out := make([]*scene.Text, len(ls))
	for i, l := range ls {
		out[i] = &scene.Text{X: x, Y: y + float64(i)*r.lh, Anchor: a, Baseline: b, Family: r.family, Size: size,
			Color: r.text, Runs: []scene.Span{{Text: l, Weight: weight}}}
	}
	return out
}

func (r *renderer) box(ts []*scene.Text) scene.Rect {
	items := make([]scene.Item, len(ts))
	for i, t := range ts {
		items[i] = t
	}
	b, _ := scene.BoundsOf(items, r.textBox)
	return b
}

// textBox is Chrome's getBBox of a line: ctx.TextBox widened to the glyphs'
// ink, and for dominant-baseline middle the baseline half an x-height below
// the point.
func (r *renderer) textBox(t *scene.Text) scene.Rect {
	b := r.ctx.TextBox(t)
	// Across: the advance and the glyphs' ink (text.Fonts.Ink).
	if len(t.Runs) == 1 && t.Runs[0].Text != "" {
		left, right := r.ctx.Fonts.Ink(t.Runs[0].Text, text.Style{Family: t.Family, Size: t.Size, Weight: t.Runs[0].Weight})
		b.X += left
		b.W = right - left
	}
	if t.Baseline == scene.MiddleBaseline {
		st := text.Style{Family: t.Family, Size: t.Size}
		asc, _ := r.ctx.Fonts.Extents(st)
		b.Y = t.Y + r.ctx.Fonts.XHeight(st)/2 - asc
	}
	return b
}

func (r *renderer) add(ts []*scene.Text, texts *[]scene.Item) {
	for _, t := range ts {
		r.items = append(r.items, t)
		*texts = append(*texts, t)
	}
}

// wrapText breaks text at spaces into lines of at most maxChars UTF-16
// units (JavaScript's length); a longer word stays whole.
func wrapText(text string, maxChars int) string {
	if jsLen(text) <= maxChars {
		return text
	}
	var lines []string
	for _, w := range spaces.Split(text, -1) {
		if n := len(lines) - 1; n >= 0 && jsLen(lines[n])+1+jsLen(w) <= maxChars {
			lines[n] += " " + w
		} else {
			lines = append(lines, w)
		}
	}
	return strings.Join(lines, "\n")
}

func jsLen(s string) int { return len(utf16.Encode([]rune(s))) }

func lerp(a, b, t float64) float64 { return a + (b-a)*t }
