package svgreader

import (
	"errors"
	"strings"
	"testing"
)

func TestAUD06SVGDoSLimits(t *testing.T) {
	t.Run("rasterize int overflow", func(t *testing.T) {
		doc, err := Parse(strings.NewReader(`<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := doc.Rasterize(1<<32, 1<<32, nil); err == nil {
			t.Fatal("expected error for overflowing w*h")
		}
	})

	t.Run("dashed caps segment count", func(t *testing.T) {
		sp := []subpath{{pts: []pt{{0, 0}, {1000, 0}}}}
		// 1000 / 0.002 = 500,000 segments if uncapped; cap should fall back to original subpath.
		got := dashed(sp, []float64{0.001, 0.001}, 0)
		if len(got) > 100_000 {
			t.Fatalf("dashed produced %d segments (uncapped)", len(got))
		}
		// Tiny dash below threshold must return immediately without looping.
		got = dashed(sp, []float64{1e-9}, 0)
		if len(got) != 1 {
			t.Fatalf("tiny dash produced %d segments, want 1", len(got))
		}
	})

	t.Run("nested defs respects MaxDepth", func(t *testing.T) {
		n := MaxDepth + 20
		svg := `<svg viewBox="0 0 10 10">` + strings.Repeat("<defs>", n) + strings.Repeat("</defs>", n) + `</svg>`
		if _, err := Parse(strings.NewReader(svg)); !errors.Is(err, ErrLimit) {
			t.Fatalf("expected ErrLimit for nested <defs>, got %v", err)
		}
	})

	t.Run("gradient stops respect MaxElements", func(t *testing.T) {
		svg := `<svg viewBox="0 0 10 10"><defs><linearGradient id="g">` +
			strings.Repeat(`<stop/>`, MaxElements+1) +
			`</linearGradient></defs></svg>`
		if _, err := Parse(strings.NewReader(svg)); !errors.Is(err, ErrLimit) {
			t.Fatalf("expected ErrLimit for excessive gradient stops, got %v", err)
		}
	})
}
