package locale

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestDEP09LocaleYAMLAliasDepthAndSize(t *testing.T) {
	// Alias rejected.
	if p, probs := Parse([]byte("lang: &l en\nname: *l\n"), "en.yaml"); p != nil || len(probs) == 0 {
		t.Fatalf("Parse(alias) should fail: p=%v probs=%v", p, probs)
	}

	// Oversized locale file rejected by both Parse and NewCatalog.
	big := make([]byte, MaxFileBytes+1)
	if p, probs := Parse(big, "xx.yaml"); p != nil || len(probs) == 0 {
		t.Fatalf("Parse(oversized) should fail")
	}
	_, errs := NewCatalog(fstest.MapFS{"xx.yaml": &fstest.MapFile{Data: big}})
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "larger") {
		t.Fatalf("NewCatalog(oversized) errs = %v, want size error", errs)
	}
}

func TestDEP09LocaleDepthAndMissingFile(t *testing.T) {
	deep := "a:\n"
	for i := 1; i < 20; i++ {
		deep += strings.Repeat("  ", i) + "a:\n"
	}
	if p, probs := Parse([]byte(deep+strings.Repeat("  ", 20)+"b: c\n"), "en.yaml"); p != nil || len(probs) == 0 ||
		!strings.Contains(probs[0].Message, "deeper") {
		t.Fatalf("Parse(deep) = %v, %v; want a depth error", p, probs)
	}
	if _, err := readBoundedLocale(fstest.MapFS{}, "none.yaml"); err == nil {
		t.Fatal("readBoundedLocale of a missing file must fail")
	}
}
