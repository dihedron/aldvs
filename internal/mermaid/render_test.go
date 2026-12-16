package mermaid_test

import (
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
