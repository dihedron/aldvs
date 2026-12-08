package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dihedron/galley/pkg/text/textshape/ot"
)

func TestRun(t *testing.T) {
	const src = "../../testdata/fonts/NotoSans-Regular.ttf"
	if _, err := os.Stat(src); err != nil {
		t.Skip(err)
	}
	d := t.TempDir()
	txt := filepath.Join(d, "t.txt")
	if err := os.WriteFile(txt, []byte("ÀÉ\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(d, "sub.ttf")
	if err := run([]string{"-font", src, "-text", "ж", "-o", out, txt}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil || len(b) > 100_000 {
		t.Fatalf("%d bytes, %v", len(b), err)
	}
	f, err := ot.ParseFont(b, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range "Aaж ÀÉ" {
		if !f.HasGlyph(ot.Codepoint(r)) {
			t.Errorf("no glyph for %q", r)
		}
	}
	if f.HasGlyph(ot.Codepoint(0x3a9)) {
		t.Error("a character that was not asked for is kept")
	}
	for name, args := range map[string][]string{"no args": nil, "no font": {"-font", "none", "-o", out}, "bad flag": {"-zz"}, "bad index": {"-font", src, "-index", "9", "-o", out}} {
		if run(args) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
