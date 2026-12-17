package text

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

// testFonts are aldvs's Noto Sans under the families the tests name.
func testFonts(t testing.TB) *Fonts {
	t.Helper()
	faces, ok := fonts.Family("Noto Sans")
	if !ok {
		t.Fatal("no Noto Sans")
	}
	fs := NewFonts()
	for _, name := range []string{"Recursive Variable", "arial"} {
		for _, f := range faces {
			if err := fs.Add(name, f.Data); err != nil {
				t.Fatal(err)
			}
		}
	}
	return fs
}

func TestWrapBreaksAtSpacesAndBetweenCJK(t *testing.T) {
	fs := testFonts(t)
	st := Style{Family: `"Recursive Variable", arial, sans-serif`, Size: 14}
	got := fs.Wrap("The quick brown fox jumps over the lazy dog", st, 120)
	for _, l := range got {
		if fs.Width(l, st) > 120 {
			t.Errorf("line %q wider than 120", l)
		}
	}
	if len(got) < 3 {
		t.Errorf("lines %q", got)
	}
	cjk := fs.Wrap("分布式键值存储系统的分片和复制", st, 60)
	if len(cjk) < 3 || fs.Width(cjk[0], st) > 60 {
		t.Errorf("CJK lines %q", cjk)
	}
}

func BenchmarkWidth(b *testing.B) {
	fs := testFonts(b)
	st := Style{Family: `"Recursive Variable", arial, sans-serif`, Size: 14}
	words := []string{"Load Balancer", "API 网关", "Sharded KV Store", "Redis Cluster", "需要统计?"}
	b.Run("cached", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			fs.Width(words[i%len(words)], st)
		}
	})
	b.Run("uncached", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			fs.widths = map[widthKey]float64{}
			fs.Width(words[i%len(words)], st)
		}
	})
}

// TestInk pins Chrome's getBBox widths of SVG text in Noto Sans 16px
// (mermaid.js 12.2.0's railroad boxes, less their padding).
func TestInk(t *testing.T) {
	fs := testFonts(t)
	st := Style{Family: "arial", Size: 16}
	for s, want := range map[string]float64{"c": 8, "_": 9, "if": 11.128, "letter": 40.728, "array": 39.848, "local-part": 71.168} {
		l, r := fs.Ink(s, st)
		if got := r - l; got < want-0.05 || got > want+0.05 {
			t.Errorf("%q: %.3f, want %.3f", s, got, want)
		}
	}
	if l, r := fs.Ink("", st); l != 0 || r != 0 {
		t.Errorf("empty: %v %v", l, r)
	}
	if _, r := fs.Ink("ab", Style{Family: "nothing", Size: 16}); r != 16 {
		t.Errorf("no font: %v", r)
	}
}
