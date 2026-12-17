package mermaid_test

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dihedron/aldvs/internal/mermaid"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams"
	"github.com/dihedron/aldvs/internal/mermaid/text"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

// notoFonts are the fonts aldvs measures diagrams with.
func notoFonts(t testing.TB) *text.Fonts {
	t.Helper()
	faces, ok := fonts.Family("Noto Sans")
	if !ok {
		t.Fatal("no Noto Sans")
	}
	fs := text.NewFonts()
	for _, name := range []string{"trebuchet ms", "verdana", "arial", "sans-serif"} {
		for _, f := range faces {
			if err := fs.Add(name, f.Data); err != nil {
				t.Fatal(err)
			}
		}
	}
	return fs
}

// render draws src, failing the test when it takes longer than limit.
func render(t testing.TB, fs *text.Fonts, src string, limit time.Duration) (string, error) {
	t.Helper()
	type result struct {
		svg string
		err error
	}
	done := make(chan result, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- result{err: &panicError{p}}
			}
		}()
		s, err := mermaid.Render(src, mermaid.Options{Fonts: fs})
		if err != nil {
			done <- result{err: err}
			return
		}
		done <- result{svg: s.SVG()}
	}()
	select {
	case r := <-done:
		if p, ok := r.err.(*panicError); ok {
			t.Fatalf("panic: %v\n%s", p.v, src)
		}
		return r.svg, r.err
	case <-time.After(limit):
		t.Fatalf("no result after %v:\n%s", limit, src)
	}
	return "", nil
}

type panicError struct{ v any }

func (p *panicError) Error() string { return "panic" }

// A box that contains itself is an error, not a layout that never ends.
func TestParentCycleIsAnError(t *testing.T) {
	fs := notoFonts(t)
	for _, src := range []string{
		"stateDiagram-v2\n  state Review {\n    Submitted --> Review\n  }\n",
		"classDiagram\nnamespace A {\nclass A\n}\n",
		"flowchart TD\nsubgraph A\nsubgraph B\nx\nend\nend\nsubgraph B\nA\nend\n",
	} {
		if _, err := render(t, fs, src, 10*time.Second); err == nil || !strings.Contains(err.Error(), "contains itself") {
			t.Errorf("err = %v, want one saying a box contains itself, for:\n%s", err, src)
		}
	}
}

// packet.bitsPerRow below 1 takes the default; a huge one is capped.
func TestPacketBitsPerRow(t *testing.T) {
	fs := notoFonts(t)
	want, err := render(t, fs, "packet-beta\n0-15: \"a\"\n", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, bpr := range []string{"0", "-1"} {
		got, err := render(t, fs, "---\nconfig:\n  packet:\n    bitsPerRow: "+bpr+"\n---\npacket-beta\n0-15: \"a\"\n", 5*time.Second)
		if err != nil || got != want {
			t.Errorf("bitsPerRow %s: err %v, same drawing as the default: %v", bpr, err, got == want)
		}
	}
	if got, err := render(t, fs, "---\nconfig:\n  packet:\n    bitsPerRow: 100000000\n---\npacket-beta\n0-15: \"a\"\n", 5*time.Second); err != nil || len(got) > 1<<20 {
		t.Errorf("huge bitsPerRow: err %v, %d bytes", err, len(got))
	}
}

// Hostile YAML front matter is an error, not a panic.
func TestFrontMatterUnhashableKey(t *testing.T) {
	if _, err := render(t, notoFonts(t), "---\n<<: {}\n[a]: b\n---\ngraph TD\nA-->B\n", 5*time.Second); err == nil {
		t.Error("no error")
	}
}

// Mindmap and kanban are drawn.
func TestMindmapAndKanban(t *testing.T) {
	fs := notoFonts(t)
	for _, src := range []string{
		"mindmap\n  root((Root))\n    A\n      A1\n    B\n",
		"kanban\n  Todo\n    t1[Write the spec]\n  Done\n    t2[Read]\n",
	} {
		svg, err := render(t, fs, src, 10*time.Second)
		if err != nil {
			t.Errorf("%v:\n%s", err, src)
			continue
		}
		for _, w := range []string{"Root", "A1", "Write", "Todo"} {
			if strings.Contains(src, w) && !strings.Contains(svg, w) {
				t.Errorf("%q is not drawn", w)
			}
		}
	}
}

// Every diagram of the corpus is drawn or refused within 5 s, never with a
// panic.
func TestCorpusSmoke(t *testing.T) {
	fs := notoFonts(t)
	files, err := filepath.Glob("testdata/corpus/*/*.mmd")
	if err != nil || len(files) == 0 {
		t.Fatalf("no corpus: %v", err)
	}
	drawn := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := render(t, fs, string(b), 5*time.Second); err == nil {
			drawn++
		}
	}
	t.Logf("%d of %d drawn", drawn, len(files))
	if drawn < len(files)/2 {
		t.Errorf("only %d of %d drawn", drawn, len(files))
	}
}

// FuzzRender: any source is drawn or refused in time, without a panic.
func FuzzRender(f *testing.F) {
	files, _ := filepath.Glob("testdata/corpus/*/*.mmd")
	for _, p := range files {
		if b, err := os.ReadFile(p); err == nil {
			f.Add(string(b))
		}
	}
	fs := notoFonts(f)
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 8<<10 {
			return
		}
		render(t, fs, src, 10*time.Second)
	})
}

// testdata/viewboxes.json holds the size of every corpus diagram drawn by
// the text engine before its move to pkg/text/textshape
// (.specs/aldvs-mermaid-text.md, X1): each stays within 1%. GOLDEN=write
// rewrites it.
func TestCorpusViewBoxes(t *testing.T) {
	fs := notoFonts(t)
	files, _ := filepath.Glob("testdata/corpus/*/*.mmd")
	got := map[string][2]float64{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s, err := mermaid.Render(string(b), mermaid.Options{Fonts: fs})
		if err != nil {
			continue
		}
		got[filepath.ToSlash(f)] = [2]float64{s.ViewBox.W, s.ViewBox.H}
	}
	if os.Getenv("GOLDEN") == "write" {
		b, _ := json.MarshalIndent(got, "", " ")
		if err := os.WriteFile("testdata/viewboxes.json", b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile("testdata/viewboxes.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][2]float64
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for f, w := range want {
		g, ok := got[f]
		if !ok {
			t.Errorf("%s: no longer drawn", f)
			continue
		}
		if math.Abs(g[0]-w[0]) > 0.01*w[0] || math.Abs(g[1]-w[1]) > 0.01*w[1] {
			t.Errorf("%s: %v, was %v", f, g, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d drawn, was %d", len(got), len(want))
	}
}

// lines is head followed by n lines made by line(i).
func lines(head string, n int, line func(i int) string) string {
	var b strings.Builder
	b.WriteString(head)
	for i := range n {
		b.WriteString(line(i))
	}
	return b.String()
}

// Large or hostile diagrams are refused or drawn within 10 s, never with a
// panic, and a document cannot raise the limits (M14 to M18).
func TestLimits(t *testing.T) {
	fs := notoFonts(t)
	er := lines("erDiagram\n", 600, func(i int) string { return fmt.Sprintf("A%d ||--o{ A%d : r\n", i, i+1) })
	categories := make([]string, 3000)
	values := make([]string, 3000)
	for i := range categories {
		categories[i], values[i] = fmt.Sprintf("c%d", i), "1"
	}
	for _, c := range []struct {
		name, src, err string
	}{
		{"nested groups", lines("architecture-beta\ngroup g0(cloud)[G]\n", 100, func(i int) string {
			return fmt.Sprintf("group g%d(cloud)[G] in g%d\n", i+1, i)
		}), ""},
		{"xychart categories", "xychart-beta\nx-axis [" + strings.Join(categories, ", ") + "]\nbar [" + strings.Join(values, ", ") + "]\n", ""},
		{"er edges", er, "Edge limit exceeded"},
		{"er edges, maxEdges in front matter", "---\nconfig:\n  maxEdges: 100000\n---\n" + er, "Edge limit exceeded"},
		{"er edges, maxEdges in a directive", "%%{init: {\"maxEdges\": 100000}}%%\n" + er, "Edge limit exceeded"},
		{"mindmap nodes", lines("mindmap\n  root\n", 600, func(i int) string { return fmt.Sprintf("    n%d\n", i) }), "Edge limit exceeded"},
		{"text size", "graph TD\n" + strings.Repeat("%% filler\n", 5001), "Maximum text size"},
		{"text size in front matter", "---\nconfig:\n  maxTextSize: 1000000\n---\ngraph TD\n" + strings.Repeat("%% filler\n", 5001), "Maximum text size"},
		// The jison lexers read the rest of the line at every word (M21).
		{"long line, class", "classDiagram\n" + strings.Repeat("a ", 24000) + "\n", ""},
		{"long line, state", "stateDiagram-v2\nstate " + strings.Repeat("a ", 24000) + "\n", ""},
		{"state nodes", lines("stateDiagram-v2\n", 1001, func(i int) string { return fmt.Sprintf("s%d\n", i) }), "Node limit exceeded"},
		{"architecture services", lines("architecture-beta\n", 251, func(i int) string { return fmt.Sprintf("service s%d(server)[S]\n", i) }), "the limit is 250"},
		{"c4 nested boundaries", lines("C4Context\n", 101, func(i int) string { return fmt.Sprintf("Boundary(b%d, \"B\") {\n", i) }) +
			"Person(p, \"P\")\n" + strings.Repeat("}\n", 101), "nested deeper than 100"},
		// mermaid.js draws nothing of a boundary inside itself: no path reaches it.
		{"c4 boundary inside itself", "C4Context\nBoundary(a, \"A\") {\nBoundary(a, \"A\") {\nPerson(p, \"P\")\n}\n}\n", ""},
		{"c4 elements", lines("C4Context\n", 1001, func(i int) string { return fmt.Sprintf("Person(p%d, \"P\")\n", i) }), "more than 1000"},
		{"long line, c4", "C4Context\nPerson(a, \"" + strings.Repeat("a ", 24000) + "\")\n", ""},
		{"block nested", lines("block\n", 101, func(int) string { return "block\n" }) + "a\n" + strings.Repeat("end\n", 101), "nested deeper than 100"},
		{"block elements", lines("block\n", 1001, func(i int) string { return fmt.Sprintf("a%d\n", i) }), "more than 1000"},
		{"block spaces", "block\n" + strings.Repeat("space:1000\n", 2), "more than 1000"},
		{"long line, block", "block\na[\"" + strings.Repeat("a ", 24000) + "\"]\n", ""},
		{"ishikawa nested", lines("ishikawa\nE\n", 101, func(i int) string { return strings.Repeat(" ", i+1) + "c\n" }), "nested deeper than 100"},
		// Causes cost linear work: no limit below the document's.
		{"ishikawa causes", lines("ishikawa\nE\n", 3000, func(i int) string { return fmt.Sprintf(" c%d\n  s\n", i) }), ""},
		{"long line, ishikawa", "ishikawa\nE\n " + strings.Repeat("a ", 24000) + "\n", ""},
		{"wardley elements", lines("wardley-beta\n", 1001, func(i int) string { return fmt.Sprintf("component c%d [0.5, 0.5]\n", i) }), "more than 1000"},
		{"long line, wardley", "wardley-beta\ncomponent " + strings.Repeat("a ", 24000) + "[0.5, 0.5]\n", ""},
		{"railroad nested", "railroad-ebnf-beta\na = " + strings.Repeat("(", 101) + "b" + strings.Repeat(")", 101) + " ;\n", "nested deeper than 100"},
		// Rules and terms cost linear work: no limit below the document's.
		{"railroad rules", lines("railroad-ebnf-beta\n", 3000, func(i int) string { return fmt.Sprintf("r%d = a | b ;\n", i) }), ""},
		{"long line, railroad", "railroad-ebnf-beta\na = \"" + strings.Repeat("a ", 24000) + "\" ;\n", ""},
		// Frame names have three digits at most: 1000 of them are distinct.
		{"eventmodeling frames", lines("eventmodeling\n", 1001, func(i int) string { return fmt.Sprintf("tf %.*d evt N%d.E\n", 3-i/1000*2, i%1000, i) }), "more than 1000"},
		{"eventmodeling lanes", lines("eventmodeling\n", 1000, func(i int) string { return fmt.Sprintf("tf %03d evt N%d.E ->> 000\n", i, i) }), ""},
		{"venn sets", lines("venn-beta\n", 65, func(i int) string { return fmt.Sprintf("set S%d\n", i) }), "more than 64"},
		{"venn disjoint sets", lines("venn-beta\n", 64, func(i int) string { return fmt.Sprintf("set S%d\n", i) }), ""},
		{"venn chained unions", lines("venn-beta\nset S0\n", 31, func(i int) string { return fmt.Sprintf("set S%d\nunion S%d,S%d\n", i+1, i, i+1) }), ""},
		{"venn text nodes", lines("venn-beta\nset A\nset B\nunion A,B\n", 3000, func(i int) string { return fmt.Sprintf("text A,B t%d\n", i) }), ""},
		{"long line, venn", "venn-beta\nset A[\"" + strings.Repeat("a ", 24000) + "\"]\n", ""},
		{"long line, eventmodeling", "eventmodeling\ntf 01 ui A { " + strings.Repeat("a ", 24000) + "}\n", ""},
	} {
		_, err := render(t, fs, c.src, 10*time.Second)
		switch {
		case c.err == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s: error %v, want %q", c.name, err, c.err)
		}
	}
}
