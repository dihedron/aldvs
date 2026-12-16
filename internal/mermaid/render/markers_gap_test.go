package render

import (
	"math"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/scene"
)

// The neo look ("-margin" markers) pulls an edge back by markerOffsets and
// draws the head from there: the head's tip must reach the box, within half
// a pixel, neither short of it nor into it.
func TestMarginHeadsMeetTheBox(t *testing.T) {
	for _, kind := range []string{"extension", "composition", "aggregation", "dependency"} {
		off := markerOffsets[kind]
		for _, end := range []string{"Start", "End"} {
			name := kind + end + "-margin"
			d := markerDefs[name]
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, p := range d.parts {
				for _, s := range p.segs {
					if s.Op == scene.MoveTo || s.Op == scene.LineTo {
						lo, hi = math.Min(lo, s.P[0].X), math.Max(hi, s.P[0].X)
					}
				}
			}
			// The tip is the point farthest along the edge: the right end of
			// an end marker, the left end of a start marker.
			reach := hi - d.refX
			if end == "Start" {
				reach = d.refX - lo
			}
			if gap := off - reach; math.Abs(gap) > 0.5 {
				t.Errorf("%s: the tip is %.2f from the box", name, gap)
			}
		}
	}
}
