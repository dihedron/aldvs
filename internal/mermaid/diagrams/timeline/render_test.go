package timeline_test

import (
	"math"
	"os"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
)

// The view box is mermaid's (its getBBox leaves the arrowheads out), the
// title is placed by the box's width, and the dashed lines of events lie
// under the events, as mermaid.js 12.2.0 draws them.
func TestMermaidLayout(t *testing.T) {
	src, err := os.ReadFile("../../testdata/corpus/timeline/01.mmd")
	if err != nil {
		t.Fatal(err)
	}
	s, err := mermaid.Render(string(src), mermaid.Options{Fonts: datatest.Fonts(t)})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(s.ViewBox.W-1190) > 0.01 || math.Abs(s.ViewBox.H-549.4) > 0.01 {
		t.Errorf("view box %v×%v, mermaid.js 1190×549.4", s.ViewBox.W, s.ViewBox.H)
	}
	var title *scene.Text
	dashed, eventsAfter := -1, false
	for i, it := range s.Items {
		switch it := it.(type) {
		case *scene.Text:
			if it.Y == 20 {
				title = it
			}
		case *scene.Path:
			if it.Dash != nil && dashed < 0 {
				dashed = i
			}
			if dashed >= 0 && i > dashed && it.Dash == nil && it.Fill != scene.None && it.Stroke == scene.None {
				eventsAfter = true
			}
		}
	}
	// mermaid.js puts it at 245 (box.width / 2 - leftMargin; the lab draws
	// both the same).
	if title == nil || math.Abs(title.X-245) > 0.01 {
		t.Errorf("title %+v", title)
	}
	if dashed < 0 || !eventsAfter {
		t.Errorf("an event's line is not under its events (line at %d)", dashed)
	}
}

// A vertical timeline places its title by the box's width too.
func TestVerticalTitle(t *testing.T) {
	s, err := mermaid.Render("timeline TD\ntitle T\n2002 : LinkedIn\n2004 : Facebook : Google\n", mermaid.Options{Fonts: datatest.Fonts(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range s.Items {
		if tx, ok := it.(*scene.Text); ok && tx.Y == 20 {
			if tx.X <= 0 || tx.X >= s.ViewBox.X+s.ViewBox.W {
				t.Errorf("title at %v, view box %+v", tx.X, s.ViewBox)
			}
			return
		}
	}
	t.Error("no title")
}
