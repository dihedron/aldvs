package wardley

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

const h = "wardley-beta\n"

// The outcomes mermaid.js 12.2.0 gives (probed in Chrome).
func TestParse(t *testing.T) {
	for _, c := range []struct {
		name, src, err string
		check          func(*Map) string
		want           string
	}{
		{"axes alone", h, "", func(m *Map) string { return fmt.Sprint(len(m.Nodes)) + "0" }, "00"},
		{"title on the header line", "wardley-beta title X", "", func(m *Map) string { return m.Title + "0" }, "X0"},
		{"strategy prefix", h + "component buyer [0.5, 0.5]", "expecting a name, got \"buy\"", nil, ""},
		{"integer coordinate", h + "component A [1, 0.5]", "expecting number, got integer", nil, ""},
		{"digit first", h + "component 9lives [0.5,0.5]", "expecting a name, got integer", nil, ""},
		{"arrow in a name", h + "component A-> [0.5,0.5]", "expecting \"[\", got arrow", nil, ""},
		{"one stage", h + "evolution A\n", "expecting arrow", nil, ""},
		{"note without quotes", h + "note x [0.5, 0.5]", "expecting string, got name", nil, ""},
		{"orphan pipeline", h + "pipeline X {\n component a [0.5]\n}", "must reference an existing component", nil, ""},
		{"box out of range", h + "annotations [200, 20]", "Annotations box visibility must be between 0-1 (decimal) or 0-100 (percentage). Received: 200", nil, ""},
		{"lexer", h + "component A [0.5, 0.5] *", "unexpected character", nil, ""},
		{"percent", h + "component A [1.5, 0.5]", "", func(m *Map) string {
			return fmt.Sprint(m.Nodes[0].X, m.Nodes[0].Y)
		}, "50 1.5"},
		{"again", h + "component A [0.5, 0.5]\ncomponent A [0.6, 0.6] label [5, 5]\ncomponent A [0.7, 0.7]", "", func(m *Map) string {
			n := m.Nodes[0]
			return fmt.Sprint(len(m.Nodes), n.X, *n.LabelX)
		}, "1 70 5"},
		{"links", h + "component A [0.5,0.5]\ncomponent B [0.4,0.4]\nA -> B ; uses it\nA -.-> B\nA +<> B\nA +'flow'< B\nA > B\nA +> B\nB -> A +<", "", func(m *Map) string {
			var out []string
			for _, l := range m.Links {
				out = append(out, fmt.Sprintf("%s>%s:%s:%s:%v", l.Source, l.Target, l.Label, l.Flow, l.Dashed))
			}
			return strings.Join(out, " ")
		}, "A>B:uses it::false A>B:::true A>B::bidirectional:false A>B:flow:backward:false A>B:::false A>B::forward:false B>A::backward:false"},
		{"pipeline", h + "component X [0.5,0.5] (buy)\npipeline X {\n\n component a [0.5]\n component b [0.2] label [-1, 2]\n}\nX -> b", "", func(m *Map) string {
			pl := m.Pipelines[0]
			return fmt.Sprint(pl.Node, pl.Components, m.Links[0].Target, m.byID["X"].PipelineParent, *m.byID["X_b"].LabelX)
		}, "X[X_a X_b]X_btrue -1"},
		{"evolve", h + "component A [0.5,0.5]\nevolve A 0.9\nevolve A 0.8\nevolve B 0.5", "", func(m *Map) string {
			return fmt.Sprint(m.Trends)
		}, "[{A 80 50}]"},
		{"decorations", h + "component A [0.5,0.5] (inertia)\ncomponent B [0.5,0.4] inertia\ncomponent C [0.5,0.3] (build) inertia\ncomponent D [0.5,0.2] label [-5, -6] (market) (inertia)", "", func(m *Map) string {
			var out []string
			for _, n := range m.Nodes {
				out = append(out, fmt.Sprint(n.Inertia, n.Strategy))
			}
			return strings.Join(out, " ") + fmt.Sprint(*m.Nodes[3].LabelY)
		}, "true true truebuild truemarket-6"},
		{"title comment", h + "title T %% c\ncomponent A [0.5,0.5] %% c", "", func(m *Map) string { return m.Title }, "T"},
		{"size and stages", h + "size [100, 200]\nevolution A@0.2 / a -> \"B\"@0.5 -> C@1.0\n", "", func(m *Map) string {
			return fmt.Sprint(m.Width, m.Height, m.Stages, m.Boundaries)
		}, "100 200 [A / a B C] [0.2 0.5 1]"},
		{"annotations", h + "annotations [10, 0.2]\nannotation 2,[0.5, 0.25] \"x\"\nannotation 1,[1, 2] 'y'", "", func(m *Map) string {
			return fmt.Sprint(*m.Box, m.Annotations)
		}, "[20 10] [{2 25 50 x} {1 2 100 y}]"},
		{"accessibility", h + "accTitle: t\naccDescr {\n d\n}\naccDescr: e %% c\ncomponent \"A \\\"q\\\"\" [0.5,0.5]\r\n", "", func(m *Map) string { return m.Nodes[0].Label }, `A "q"`},
		{"forces", h + "accelerator X [0.5, 0.25]\ndeaccelerator \"Y\" [0.2, 0.3]", "", func(m *Map) string {
			return fmt.Sprint(m.Accelerators, m.Deaccelerators)
		}, "[{X 25 50}] [{Y 30 20}]"},
	} {
		m, err := Parse(c.src)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: error %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := c.check(m); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestLimit(t *testing.T) {
	src := h + strings.Repeat("component A [0.5, 0.5]\n", maxElements+1)
	if _, err := Parse(src); err == nil || !strings.Contains(err.Error(), "more than 1000") {
		t.Errorf("error %v", err)
	}
}

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func TestRender(t *testing.T) {
	th, err := theme.Get("default", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "classic"}
	files, _ := filepath.Glob("../../testdata/corpus/wardley/*.mmd")
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	for _, f := range files {
		src, _ := os.ReadFile(f)
		doc, err := config.Preprocess(string(src))
		if err != nil {
			t.Fatal(err)
		}
		sc, err := Render(doc.Code, ctx)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if sc.ViewBox.W <= 0 || len(sc.Items) == 0 {
			t.Errorf("%s: empty drawing", f)
		}
	}
	// What the corpus lacks: a grid, a pipeline parent with inertia and
	// links, links to itself, a box with no text to list, a title from the
	// front matter.
	ctx.Config = config.Defaults().With(map[string]any{"wardley-beta": map[string]any{"showGrid": true}})
	ctx.Title = "Front"
	sc, err := Render(h+"component X [0.5,0.5] (inertia)\npipeline X {\n component a [0.3]\n component b [0.6]\n}\n"+
		"component Y [0.9,0.9]\nY -> X\nX -> Y\nY -> Y\nX -> a\nannotations [0.5, 0.5]\nannotation 1,[0.5, 0.5] \"\"", ctx)
	if err != nil || sc.ViewBox.W != 900 {
		t.Errorf("%v %+v", err, sc)
	}
	if _, err := Render(h+"component A [0.5", ctx); err == nil {
		t.Error("broken map drawn")
	}
}

func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/corpus/wardley/*.mmd")
	for _, file := range files {
		src, _ := os.ReadFile(file)
		f.Add(string(src))
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			return
		}
		_, _ = Parse(src)
	})
}
