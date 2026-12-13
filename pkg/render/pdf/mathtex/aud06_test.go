package mathtex

import (
	"strings"
	"testing"
)

func TestAUD06BracelessAndChemDepthBounded(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"braceless frac", strings.Repeat(`\frac`, 200) + "a" + strings.Repeat("b", 200)},
		{"braceless sqrt", strings.Repeat(`\sqrt`, 200) + "x"},
		{"braceless rm", strings.Repeat(`\rm `, 200) + "x"},
		{"nested chem braces", `\ce{` + strings.Repeat("{", 100) + "H2O" + strings.Repeat("}", 100) + `}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, err := convert(tc.src, false, nil)
			if err != nil {
				return
			}
			if !strings.Contains(out, "nested too deeply") {
				t.Fatalf("%s did not hit maxDepth:\n%s", tc.name, out[:min(len(out), 200)])
			}
		})
	}
}
