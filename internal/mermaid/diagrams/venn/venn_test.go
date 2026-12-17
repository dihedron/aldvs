package venn

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func newCtx(t testing.TB, name string) *diagram.Context {
	th, err := theme.Get(name, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "neo"}
}

func texts(s *scene.Scene) []*scene.Text {
	var out []*scene.Text
	for _, it := range s.Items {
		if t, ok := it.(*scene.Text); ok {
			out = append(out, t)
		}
	}
	return out
}

func paths(s *scene.Scene) []*scene.Path {
	var out []*scene.Path
	for _, it := range s.Items {
		if p, ok := it.(*scene.Path); ok {
			out = append(out, p)
		}
	}
	return out
}

func words(s *scene.Scene) string {
	var out []string
	for _, t := range texts(s) {
		out = append(out, t.Runs[0].Text)
	}
	return strings.Join(out, ",")
}

// The texts mermaid.js 12.2.0 draws, or its error (probed in Chrome): the
// title, the areas' labels and the text nodes, empty labels left out.
func TestRender(t *testing.T) {
	for _, c := range []struct{ src, texts, err string }{
		{"venn-beta", "", "no sets to lay out"},
		{"venn-beta\ntitle\nset A", "set A", "no sets to lay out"}, // the title takes the next line
		{"venn-beta\nset A", "A", ""},
		{"venn-beta\n  set A\n  set B\n  union A,B", "A,B", ""},
		{"venn-beta\nset A:-1\nset B:3\nunion A,B:1", "A,B", ""},
		{"venn-beta\nset A:0\nset B\nunion A,B", "B", ""},
		{"venn-beta\nset \"A b\"\nset C\nunion \"A b\",C[\"x\"]", "A b,C,x", ""},
		{"venn-beta\nset A[  spaced  ]", "spaced", ""},
		{"venn-beta\nset A[\"\"]", "A", ""},
		{"venn-beta\nset A\nunion A", "", "union requires multiple identifiers"},
		{"venn-beta\nset A\nunion A,B", "", "unknown set identifier: B"},
		{"venn-beta\nset A\n  text a1\n  text a2[\"Two\"]\nset B\n  text b1", "A,B,a1,Two,b1", ""},
		{"venn-beta\nset A\ntext A t1\ntext A t2[lbl]", "A,t1,lbl", ""},
		{"venn-beta\n  text a1\nset A", "", "line 2"},
		{"venn-beta\nset A\n  text \"q x\"\n  text 42", "A,q x,42", ""},
		{"venn-beta\nset A\n\n  text a1", "A,a1", ""},
		{"venn-beta\nset A\n%% c\n  text a1", "A,a1", ""},
		{"venn-beta\nset A\n\ttext t1", "A,t1", ""},
		{"venn-beta\nset A\n  text t1\n  text t2\n  text t3\n  set B", "A,B,t1,t2,t3", ""},
		{"venn-beta\ntitle   Hello <b>x</b> #y\nset A", "", "line 2"},
		{"venn-beta\nset A\nstyle A fill:#f00, color : blue\nstyle A stroke-width:3px", "A", ""},
		{"venn-beta\nset A\nstyle A fill:\"#0f0\"", "A", ""},
		{"venn-beta\nset A\nstyle A fill:rgb(1,2,3) , fill-opacity:0.5", "A", ""},
		{"venn-beta\nset A\nstyle A fill", "", "line 3"},
		{"venn-beta\nset A; set B", "", "line 2"},
		{"venn-beta\nset A\nset A", "A,A", ""},
		{"venn-beta\nset A\nset B\nset C\nunion A,B,C[\"all\"]", "A,B,C,all", ""},
		{"venn-beta\nset A\nset B\nunion B,A[\"ba\"]\nunion A,B[\"ab\"]", "A,B,ab,ab", ""},
		{"venn-beta\nset a-b_c\nset 1x", "", "line 3"},
		{"venn-beta\ntitle Hi\nset A", "Hi,A", ""},
	} {
		s, err := Render(c.src, newCtx(t, "redux-color"))
		switch {
		case c.err != "":
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: error %v, want %q", c.src, err, c.err)
			}
		case err != nil:
			t.Errorf("%q: %v", c.src, err)
		case words(s) != c.texts:
			t.Errorf("%q: texts %q, want %q", c.src, words(s), c.texts)
		}
	}
}

// The drawing of venn-beta/set A/set B/union A,B["AB"] with mermaid.js's
// sizes and colors (redux-color).
func TestDraw(t *testing.T) {
	s, err := Render("venn-beta\ntitle T\nset A\nset B\nunion A,B[\"AB\"]\nstyle A,B fill:#ff0000, color:#00ff00\nstyle B stroke:#0000ff, stroke-width:7, fill-opacity:0.5", newCtx(t, "redux-color"))
	if err != nil {
		t.Fatal(err)
	}
	if s.ViewBox != (scene.Rect{W: 800, H: 450}) {
		t.Errorf("view box %v", s.ViewBox)
	}
	ts, ps := texts(s), paths(s)
	if len(ts) != 4 || len(ps) != 3 {
		t.Fatalf("%d texts, %d paths", len(ts), len(ps))
	}
	if ts[0].Size != 32 || ts[0].Y != 16 || ts[0].Baseline != scene.MiddleBaseline {
		t.Errorf("title %+v", ts[0])
	}
	// Labels at their text centres, floored, 24px, .35em down, under the title.
	for i, want := range []struct{ x, y float64 }{{202, 213}, {598, 213}, {400, 212}} {
		if got := ts[i+1]; got.X != want.x || got.Y != want.y+24+0.35*24 || got.Size != 24 {
			t.Errorf("label %d at %v,%v size %v, want %v", i, got.X, got.Y, got.Size, want)
		}
	}
	a, b, ab := ps[0], ps[1], ps[2]
	if a.StrokeWidth != 2.5 || math.Abs(a.Fill.A-0.1) > 1e-9 || math.Abs(a.Stroke.A-0.95) > 1e-9 {
		t.Errorf("A: width %v, fill %v, stroke %v", a.StrokeWidth, a.Fill, a.Stroke)
	}
	if b.StrokeWidth != 7 || b.Fill.A != 0.5 || b.Stroke != (scene.Color{B: 255, A: 0.95}) {
		t.Errorf("B: width %v, fill %v, stroke %v", b.StrokeWidth, b.Fill, b.Stroke)
	}
	if ab.Fill != (scene.Color{R: 255, A: 1}) || !ab.Stroke.IsNone() || ts[3].Color != (scene.Color{G: 255, A: 1}) {
		t.Errorf("A,B: fill %v, stroke %v, text %v", ab.Fill, ab.Stroke, ts[3].Color)
	}
}

// Set colors: the palette in turn, the text darker (lighter on a dark
// background); a fill that is not a color cannot be darkened.
func TestColors(t *testing.T) {
	s, err := Render("venn-beta\nset A\nset B", newCtx(t, "default"))
	if err != nil {
		t.Fatal(err)
	}
	ps, ts := paths(s), texts(s)
	if ps[0].Stroke.R == ps[1].Stroke.R && ps[0].Stroke.G == ps[1].Stroke.G {
		t.Errorf("same color for two sets: %v", ps[0].Stroke)
	}
	if ts[0].Color == ps[0].Stroke || ts[0].Color.IsNone() {
		t.Errorf("text color %v, stroke %v", ts[0].Color, ps[0].Stroke)
	}
	dark, err := Render("venn-beta\nset A", newCtx(t, "dark"))
	if err != nil {
		t.Fatal(err)
	}
	if d, l := texts(dark)[0].Color, texts(s)[0].Color; int(d.R)+int(d.G)+int(d.B) <= int(l.R)+int(l.G)+int(l.B) {
		t.Errorf("text on dark %v, on light %v", d, l)
	}
	if _, err := Render("venn-beta\nset A\nstyle A fill:nope", newCtx(t, "default")); err == nil {
		t.Error("fill:nope darkened")
	}
	if s, err := Render("venn-beta\nset A\nstyle A fill:nope, color:red", newCtx(t, "default")); err != nil || !paths(s)[0].Fill.IsNone() {
		t.Errorf("fill:nope with a color: %v", err)
	}
}

func TestFillOpacity(t *testing.T) {
	for v, want := range map[string]float64{"0.3": 0.3, " 40% ": 0.4, "2": 1, "-1": 0, "x": 0.25, "NaN": 0.25} {
		if got := fillOpacity(map[string]string{"fill-opacity": v}); math.Abs(got-want) > 1e-12 {
			t.Errorf("%q: %v, want %v", v, got, want)
		}
	}
	if got := fillOpacity(nil); got != 0.1 {
		t.Errorf("unset: %v", got)
	}
}

func TestEnsurePairwiseSubsets(t *testing.T) {
	got := ensurePairwiseSubsets([]Subset{
		{Sets: []string{"A"}, Size: 8}, {Sets: []string{"B"}, Size: 4}, {Sets: []string{"C"}, Size: 2},
		{Sets: []string{"A", "B"}, Size: 1}, {Sets: []string{"A", "B", "C", "D"}, Size: 1},
	})
	var out []string
	for _, s := range got[5:] {
		out = append(out, fmt.Sprint(s.Sets, s.Size))
	}
	if want := "[A C] 0.5,[A D] 2.5,[B C] 0.5,[B D] 2.5,[C D] 2.5"; strings.Join(out, ",") != want {
		t.Errorf("added %v, want %v", out, want)
	}
}

// The text nodes sit in a grid about their area's text centre: one node a
// little below it, more in columns and rows.
func TestTextNodes(t *testing.T) {
	s, err := Render("venn-beta\nset A\n  text a1\nset B\n  text b1\n  text b2\n  text b3\nunion A,B[\"AB\"]\n  text ab[\"a long label that wraps inside its cell\"]\nstyle b2 color:#ff0000", newCtx(t, "redux-color"))
	if err != nil {
		t.Fatal(err)
	}
	ts := texts(s)
	byText := map[string]*scene.Text{}
	for _, x := range ts {
		byText[x.Runs[0].Text] = x
	}
	a, a1 := byText["A"], byText["a1"]
	if a1 == nil || a1.Y <= a.Y-30 || a1.Size != 20 {
		t.Fatalf("a1 %+v under A %+v", a1, a)
	}
	b1, b2, b3 := byText["b1"], byText["b2"], byText["b3"]
	if b1.Y != b2.Y || b1.X >= b2.X || b3.Y <= b1.Y || b2.Color != (scene.Color{R: 255, A: 1}) {
		t.Errorf("grid b1 %v,%v b2 %v,%v b3 %v,%v color %v", b1.X, b1.Y, b2.X, b2.Y, b3.X, b3.Y, b2.Color)
	}
	if n := len(ts) - 3 - 4; n < 2 {
		t.Errorf("the long label in %d lines", n)
	}
}

// The layout gives venn.js's circles and text centres to the bit
// (@upsetjs/venn.js 2.0.0's layout, run in Chrome's arithmetic).
func TestLayout(t *testing.T) {
	as := []area{
		{sets: []string{"Desirable"}, size: 10, weight: 1}, {sets: []string{"Feasible"}, size: 10, weight: 1}, {sets: []string{"Viable"}, size: 10, weight: 1},
		{sets: []string{"Desirable", "Feasible"}, size: 2.5, weight: 1}, {sets: []string{"Feasible", "Viable"}, size: 2.5, weight: 1},
		{sets: []string{"Desirable", "Viable"}, size: 2.5, weight: 1}, {sets: []string{"Desirable", "Feasible", "Viable"}, size: 10.0 / 9, weight: 1},
	}
	cs, tc, err := layout(as, 800, 426, 15, seed)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string][3]float64{
		"Desirable": {319.1607358702014, 283.00808994735337, 127.9919100526466},
		"Feasible":  {480.8392641297986, 283.00808994735337, 127.9919100526466},
		"Viable":    {399.9989648005297, 142.99191005264657, 127.9919100526466},
	} {
		if c := cs.get(id); c.x != want[0] || c.y != want[1] || c.radius != want[2] {
			t.Errorf("%s: %v %v %v, want %v", id, c.x, c.y, c.radius, want)
		}
	}
	for k, want := range map[string]point{
		"Viable":                    {399.99999999997544, 93.25933569166762},
		"Desirable,Feasible":        {399.99999999998306, 312.8160041977949},
		"Desirable,Feasible,Viable": {400.00000000001916, 236.33654092293227},
	} {
		if tc[k] != want {
			t.Errorf("%s centre %v, want %v", k, tc[k], want)
		}
	}
}

func TestAreaPath(t *testing.T) {
	if areaPath(nil, 0) != nil || areaPath([]*circle{nil}, 0) != nil || areaPath([]*circle{{x: math.NaN(), radius: 1}}, 0) != nil {
		t.Error("a path for no circle")
	}
	far := []*circle{{radius: 1}, {x: 10, radius: 1}}
	if areaPath(far, 0) != nil {
		t.Error("a path for disjoint circles")
	}
	if b, _ := scene.BoundsOf([]scene.Item{&scene.Path{Segs: areaPath([]*circle{{x: 5, y: 5, radius: 2}}, 10)}}, nil); math.Abs(b.X-3)+math.Abs(b.Y-13)+math.Abs(b.W-4)+math.Abs(b.H-4) > 1e-9 {
		t.Errorf("circle in %v", b)
	}
}

func FuzzRender(f *testing.F) {
	for _, s := range []string{
		"venn-beta\nset A\nset B\nunion A,B[\"x\"]:2\n  text t[\"l\"]\nstyle A fill:#f00",
		"venn-beta\ntitle T\nset \"a b\":0\nset C\nunion \"a b\",C\ntext C c1",
		"venn-beta\nset A\nset B\nset C\nset D\nunion A,B,C,D\nunion A,B:9",
	} {
		f.Add(s)
	}
	ctx := newCtx(f, "redux-color")
	f.Fuzz(func(t *testing.T, src string) {
		s, err := Render(src, ctx)
		if err != nil {
			return
		}
		for _, x := range texts(s) {
			if math.IsNaN(x.X) || math.IsNaN(x.Y) {
				t.Fatalf("%q: text at %v,%v", src, x.X, x.Y)
			}
		}
	})
}
