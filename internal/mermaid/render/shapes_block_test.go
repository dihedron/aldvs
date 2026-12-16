package render

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/text"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
)

type themeMap map[string]string

func (m themeMap) Get(name string) string { return m[name] }

func TestArrowPoints(t *testing.T) {
	for dirs, n := range map[string]int{
		"right,left,up,down": 16, "x,y": 16, "right,left,up": 6, "right,left,down": 4, "right,up,down": 4,
		"left,up,down": 4, "x": 10, "y": 10, "right,up": 3, "right,down": 3, "left,up": 3, "left,down": 3,
		"right": 9, "left": 7, "up": 7, "down": 7, "": 1, "right ": 1,
	} {
		var list []string
		if dirs != "" {
			list = strings.Split(dirs, ",")
		}
		if got := len(arrowPoints(list, 100, 40, 20, 4)); got != n {
			t.Errorf("%q: %d points, want %d", dirs, got, n)
		}
	}
}

func TestBlockShapes(t *testing.T) {
	faces, ok := fonts.Family("Noto Sans")
	if !ok {
		t.Fatal("no Noto Sans")
	}
	fs := text.NewFonts()
	for _, f := range faces {
		if err := fs.Add("sans-serif", f.Data); err != nil {
			t.Fatal(err)
		}
	}
	th := themeMap{
		"fontFamily": "sans-serif", "mainBkg": "#ececff", "nodeBorder": "#9370db",
		"clusterBkg": "#ffffde", "clusterBorder": "#aaaa33", "borderColorArray": "#ff0000,#00ff00",
		"bkgColorArray": "#ffeeee",
	}
	slot := 1
	d := &Data{DiagramType: "block", Nodes: []*Node{
		{ID: "g", Shape: "composite", ColorIndex: &slot},
		{ID: "t", Label: "Title", Shape: "composite", CSSStyles: []string{"stroke:#000"}},
		{ID: "a", Label: "Go", Shape: "block_arrow", Padding: 8, Directions: []string{"right"}, WidthInColumns: 2},
	}}
	sizes := map[string]float64{}
	_, err := Render(d, &diagram.Context{Theme: th, Fonts: fs, Look: "classic"}, Options{Place: func(ps []*Placed) error {
		for _, p := range ps {
			sizes[p.ID] = p.W
			p.Width, p.Height = 200, 60
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	if sizes["g"] != 0 || sizes["t"] == 0 || sizes["a"] == 0 {
		t.Errorf("measured %v", sizes)
	}
}
