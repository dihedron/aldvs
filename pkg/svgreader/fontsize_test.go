package svgreader

import (
	"strings"
	"testing"
)

// TestFontSizeIsResolved: a font size is resolved against the size the text
// inherits; keywords take the CSS scale (Pikchr writes font-size:initial on
// its <svg> and percentages on its texts).
func TestFontSizeIsResolved(t *testing.T) {
	tests := []struct {
		name, svg string
		want      float64
	}{
		{"unset", `<svg><text>a</text></svg>`, 12},
		{"number", `<svg><text font-size="20">a</text></svg>`, 20},
		{"pt", `<svg><text font-size="12pt">a</text></svg>`, 16},
		{"initial on the root", `<svg style="font-size:initial"><text>a</text></svg>`, 16},
		{"medium", `<svg><text font-size="medium">a</text></svg>`, 16},
		{"large", `<svg><text font-size="large">a</text></svg>`, 19.2},
		{"larger", `<svg><g font-size="10"><text font-size="larger">a</text></g></svg>`, 12},
		{"inherit", `<svg><g font-size="10"><text font-size="inherit">a</text></g></svg>`, 10},
		{"percent of the root", `<svg style='font-size:initial;'><text font-size="125%">a</text></svg>`, 20},
		{"em of a group", `<svg><g font-size="10"><text font-size="1.5em">a</text></g></svg>`, 15},
		{"percent of unset", `<svg><text font-size="50%">a</text></svg>`, 6},
		{"garbage inherits", `<svg><g font-size="10"><text font-size="huge">a</text></g></svg>`, 10},
		{"negative inherits", `<svg><g font-size="10"><text font-size="-3">a</text></g></svg>`, 10},
		{"style wins", `<svg><text font-size="8" style="font-size:9px">a</text></svg>`, 9},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(strings.NewReader(tt.svg))
			if err != nil {
				t.Fatal(err)
			}
			txt, ok := firstText(doc.Elements)
			if !ok {
				t.Fatal("no text")
			}
			if txt.FontSize != tt.want {
				t.Errorf("font size %v, want %v", txt.FontSize, tt.want)
			}
		})
	}
}

func firstText(es []Element) (Text, bool) {
	for _, e := range es {
		switch e := e.(type) {
		case Text:
			return e, true
		case Group:
			if t, ok := firstText(e.Children); ok {
				return t, true
			}
		}
	}
	return Text{}, false
}
