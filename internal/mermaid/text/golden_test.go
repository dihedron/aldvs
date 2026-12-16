package text

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

// golden.json holds widths, extents and wraps measured by the text engine
// before its move to pkg/text/textshape (.specs/aldvs-mermaid-text.md, X1
// and X4). GOLDEN=write rewrites it.
type golden struct {
	Widths  map[string]float64    `json:"widths"`
	Extents map[string][3]float64 `json:"extents"`
	Wraps   map[string][]string   `json:"wraps"`
}

var goldenLabels = []string{
	"Hello", "Load Balancer", "AVA Tw To Yo", "office affluent ffi", "naïve café résumé",
	"Ångström Ærø Œuvre", "x = 42 + y", "PaymentService.process()", "«quoted» “text”",
	"a  b   c", "1,234.56 €", "Ελληνικά Кириллица", "分布式键值存储", "emoji 😀 here",
	"é combining", "Sharded KV Store", "API 网关", "需要统计?", "→ ← ⇒",
	"The quick brown fox jumps over the lazy dog",
}

var goldenWraps = []string{
	"The quick brown fox jumps over the lazy dog",
	"A long label that a mindmap node has to wrap across several lines of text",
	"分布式键值存储系统的分片和复制",
	"hyphen-ated words-and/slashes keep their break opportunities",
	"Supercalifragilisticexpialidocious is one word wider than the box",
	"mixed 中文 and English text in one label",
}

func goldenStyles() map[string]Style {
	out := map[string]Style{}
	for _, size := range []float64{12, 14, 16} {
		for _, w := range []int{400, 700} {
			for _, it := range []bool{false, true} {
				st := Style{Family: `"trebuchet ms", verdana, arial, sans-serif`, Size: size, Weight: w, Italic: it}
				out[jsonKey(st)] = st
			}
		}
	}
	return out
}

func jsonKey(v any) string { b, _ := json.Marshal(v); return string(b) }

func measureGolden(t *testing.T) golden {
	fs := testFonts(t)
	g := golden{Widths: map[string]float64{}, Extents: map[string][3]float64{}, Wraps: map[string][]string{}}
	for k, st := range goldenStyles() {
		a, d := fs.Extents(st)
		g.Extents[k] = [3]float64{a, d, fs.XHeight(st)}
		for _, l := range goldenLabels {
			g.Widths[k+" "+l] = fs.Width(l, st)
		}
		if st.Size == 14 {
			for _, l := range goldenWraps {
				for _, w := range []float64{60, 120, 200} {
					g.Wraps[jsonKey([]any{k, l, w})] = fs.Wrap(l, st, w)
				}
			}
		}
	}
	return g
}

func TestGolden(t *testing.T) {
	got := measureGolden(t)
	if os.Getenv("GOLDEN") == "write" {
		b, _ := json.MarshalIndent(got, "", " ")
		if err := os.WriteFile("testdata/golden.json", b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var want golden
	if err := json.Unmarshal(b, &want); err != nil {
		t.Fatal(err)
	}
	for k, w := range want.Widths {
		if g := got.Widths[k]; math.Abs(g-w) > 0.005*w+1.0/64 {
			t.Errorf("width %s: %v, was %v", k, g, w)
		}
	}
	for k, w := range want.Extents {
		if g := got.Extents[k]; g != w {
			t.Errorf("extents %s: %v, was %v", k, g, w)
		}
	}
	for k, w := range want.Wraps {
		if g := got.Wraps[k]; jsonKey(g) != jsonKey(w) {
			t.Errorf("wrap %s: %q, was %q", k, g, w)
		}
	}
}
