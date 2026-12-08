package locale

import (
	"os"
	"strings"
	"testing"
)

// the files for the scripts the embedded fonts lack are fixtures: they parse,
// and they are not embedded
func TestFixtureLanguageFiles(t *testing.T) {
	for _, tag := range []string{"zh-CN", "ar"} {
		b, err := os.ReadFile("testdata/lang/" + tag + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		p, ps := Parse(b, tag+".yaml")
		if p == nil {
			t.Fatalf("%s: %s", tag, problems(ps))
		}
		for _, pr := range ps {
			if pr.Severity == Error {
				t.Errorf("%s: %v", tag, pr)
			}
		}
		if len(p.Labels) != 15 {
			t.Errorf("%s: %d labels", tag, len(p.Labels))
		}
	}
	if b, _ := os.ReadFile("testdata/lang/zh-CN.yaml"); !strings.Contains(string(b), "注意") {
		t.Error("the Chinese fixture lost its caution")
	}
}
