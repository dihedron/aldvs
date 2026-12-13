package pdf

import (
	"context"
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
)

func TestAUD10DropCapColourAndColorAccepted(t *testing.T) {
	th := New()
	for name, yamlSrc := range map[string]string{
		"british colour": "name: test\nversion: 1.0.0\npdf:\n  block:\n    drop-cap:\n      colour: \"#112233\"\n",
		"us color":       "name: test\nversion: 1.0.0\npdf:\n  block:\n    drop-cap:\n      color: \"#112233\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			diags, err := th.CheckTheme(context.Background(), []byte(yamlSrc))
			if err != nil {
				t.Fatalf("CheckTheme error: %v", err)
			}
			for _, d := range diags {
				if d.Severity == render.SeverityError {
					t.Fatalf("unexpected theme error: %+v", d)
				}
			}
		})
	}
}
