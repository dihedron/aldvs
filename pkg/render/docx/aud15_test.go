package docx

import (
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/rendertest"
)

func TestConformance(t *testing.T) {
	rendertest.Run(t, func() render.Renderer { return New() })
}

func TestAUD15OMMLShortNaryDoesNotPanic(t *testing.T) {
	for _, mml := range []string{
		`<math><msub><mo>∑</mo></msub></math>`,
		`<math><msubsup><mo>∑</mo><mi>i</mi></msubsup></math>`,
		`<math><munderover><mo>∫</mo><mi>a</mi></munderover></math>`,
	} {
		out, err := omml(mml, "Cambria Math")
		if err != nil {
			t.Fatalf("omml(%s): %v", mml, err)
		}
		if out == "" {
			t.Fatalf("empty OMML for %s", mml)
		}
	}
}
