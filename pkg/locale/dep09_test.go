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
