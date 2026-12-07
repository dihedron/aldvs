package patterns

import (
	"io/fs"
	"strings"
	"testing"
)

func TestEveryEmbeddedSetHasItsLicence(t *testing.T) {
	sets, _ := fs.Glob(FS, "*.txt")
	if len(sets) != 10 {
		t.Fatalf("sets = %v", sets)
	}
	for _, s := range sets {
		tag := strings.TrimSuffix(s, ".txt")
		if b, err := fs.ReadFile(FS, "LICENSE-"+tag+".md"); err != nil || len(b) == 0 {
			t.Errorf("%s has no licence notice: %v", tag, err)
		}
		if b, _ := fs.ReadFile(FS, s); len(b) == 0 {
			t.Errorf("%s is empty", s)
		}
	}
}
