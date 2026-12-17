package ishikawa

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

// tree writes a node as "text(child child)".
func tree(n *Node) string {
	if n == nil {
		return "<nil>"
	}
	s := n.Text
	if len(n.Children) > 0 {
		var cs []string
		for _, c := range n.Children {
			cs = append(cs, tree(c))
		}
		s += "(" + strings.Join(cs, " ") + ")"
	}
	return s
}

func TestParse(t *testing.T) {
	for _, c := range []struct{ name, src, want, err string }{
		{"tree", "ishikawa-beta\n  E\n  A\n    a1\n      a11\n    a2\n  B\n", "E(A(a1(a11) a2) B)", ""},
		{"case", "ISHIKAWA\n  E\n  A", "E(A)", ""},
		{"effect on the header line", "ishikawa Effect\n  A", "Effect(A)", ""},
		{"below the first cause", "ishikawa\n  E\n      A\n    B\n  C", "E(A B C)", ""},
		{"comments", "%% before\nishikawa\n  E\n  %% c\n    A\n  B", "E(A B)", ""},
		{"only comments", "ishikawa\n%% c", "<nil>", ""},
		{"sanitized", "ishikawa\n  a <script>x</script>b", "a b", ""},
		{"empty", "ishikawa", "", "expecting text, got end of input"},
		{"blank line first", "ishikawa\n\n  \n  E\n    A", "", "expecting newline, got indentation"},
		{"keyword", "ishikawa\n  E\n    ishikawa x", "", "expecting newline, got ishikawa"},
		{"no header", "E\n  A", "", "expecting ishikawa, got text"},
	} {
		root, err := Parse(c.src)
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
		if got := tree(root); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

func TestDepth(t *testing.T) {
	var b strings.Builder
	b.WriteString("ishikawa\nE\n")
	for i := range maxDepth + 1 {
		b.WriteString(strings.Repeat(" ", i+1) + "c\n")
	}
	if _, err := Parse(b.String()); err == nil || !strings.Contains(err.Error(), "nested deeper") {
		t.Errorf("error %v", err)
	}
}

func TestWrapText(t *testing.T) {
	for _, c := range []struct {
		in   string
		max  int
		want string
	}{
		{"short", 15, "short"},
		{"Beautification filter applied", 15, "Beautification\nfilter applied"},
		{"Supercalifragilistic word", 6, "Supercalifragilistic\nword"},
		{"Blurry Photo", 11, "Blurry\nPhoto"},
	} {
		if got := wrapText(c.in, c.max); got != c.want {
			t.Errorf("wrapText(%q, %d) = %q, want %q", c.in, c.max, got, c.want)
		}
	}
}

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func context(t *testing.T) *diagram.Context {
	th, err := theme.Get("default", nil)
	if err != nil {
		t.Fatal(err)
	}
	return &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "classic"}
}

func TestRender(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/corpus/ishikawa/*.mmd")
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	ctx := context(t)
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
		if sc.ViewBox.W <= 0 || sc.ViewBox.H <= 0 || len(sc.Items) == 0 {
			t.Errorf("%s: empty drawing %+v", f, sc.ViewBox)
		}
	}
	// The corpus diagram as mermaid.js 12.2.0 lays it out: the spine at
	// 500 × 11/14 (eleven of the fourteen sub-causes above it).
	src, _ := os.ReadFile("../../testdata/corpus/ishikawa/01.mmd")
	sc, err := Render(string(src), ctx)
	if err != nil {
		t.Fatal(err)
	}
	spine := sc.Items[0].(*scene.Path).Segs
	if y := spine[0].P[0].Y; math.Abs(y-392.857) > 1e-3 || spine[1].P[0].X != 0 {
		t.Errorf("spine %v", spine)
	}
	if vb := sc.ViewBox; math.Abs(vb.X+394.78) > 3 || math.Abs(vb.W-486.78) > 3 || math.Abs(vb.H-583.13) > 3 {
		t.Errorf("view box %+v", vb)
	}
	// An effect without causes is the head alone.
	sc, err = Render("ishikawa\n  Effect", ctx)
	if err != nil || len(sc.Items) != 3 {
		t.Errorf("head alone: %v, %d items", err, len(sc.Items))
	}
	if sc, err := Render("ishikawa\n%% c", ctx); err != nil || len(sc.Items) != 0 {
		t.Errorf("comments only: %v", err)
	}
	if _, err := Render("ishikawa", ctx); err == nil {
		t.Error("empty diagram drawn")
	}
	// Both sides with sub-causes of odd depth: labels above and below.
	if _, err := Render("ishikawa\n  E\n  A\n    a\n      a1\n  B\n    b\n      b1\n      b2", ctx); err != nil {
		t.Error(err)
	}
}

func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/corpus/ishikawa/*.mmd")
	for _, file := range files {
		src, _ := os.ReadFile(file)
		f.Add(string(src))
	}
	f.Add("ishikawa Effect\n  A\n%% c\n    b\n\n  \n")
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			return
		}
		_, _ = Parse(src)
	})
}
