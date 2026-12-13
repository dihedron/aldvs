package subset

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

// FuzzSubset subsets hostile fonts: static, with layout dropped, and with the
// original glyph ids retained.
func FuzzSubset(f *testing.F) {
	files, _ := filepath.Glob("../testdata/fonts/*")
	more, _ := filepath.Glob("../ot/testdata/*")
	for _, p := range append(files, more...) {
		if b, err := os.ReadFile(p); err == nil && len(b) < 1<<20 {
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		font, err := ot.ParseFont(data, 0)
		if err != nil {
			return
		}
		for _, flags := range []Flags{0, FlagDropLayoutTables, FlagRetainGIDs, FlagDropLayoutTables | FlagDowngradeCFF2} {
			in := NewInput()
			in.Flags = flags
			if flags&FlagDowngradeCFF2 != 0 {
				in.PinAllAxesToDefault(font)
			}
			in.AddGlyphs(0, 1, 2, 3, 36, 37)
			plan, err := CreatePlan(font, in)
			if err != nil {
				continue
			}
			_, _ = plan.Execute()
		}
	})
}
