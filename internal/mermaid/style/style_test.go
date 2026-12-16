package style

import (
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/color"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
)

func TestColor(t *testing.T) {
	for in, want := range map[string]scene.Color{
		"#ECECFF":                       {R: 236, G: 236, B: 255, A: 1},
		"black":                         {R: 0, G: 0, B: 0, A: 1},
		"hsl(80, 100%, 56.2745098039%)": {R: 181, G: 255, B: 32, A: 1},
		"rgba(0, 0, 0, 0.5)":            {R: 0, G: 0, B: 0, A: 0.5},
		"#f9f":                          {R: 255, G: 153, B: 255, A: 1},
		"none":                          {},
	} {
		if got := Color(in); got != want {
			a, err := color.ChannelOf(in, color.A)
			t.Errorf("%s: %v, want %v (alpha %v %v)", in, got, want, a, err)
		}
	}
}

func TestDropShadow(t *testing.T) {
	for in, want := range map[string]*scene.Shadow{
		"drop-shadow(1px 2px 2px rgba(185, 185, 185, 1))": {DX: 1, DY: 2, Blur: 2, Color: scene.RGB(185, 185, 185)},
		"drop-shadow( 0px 1px 2px rgba(0, 0, 0, 0.25));":  {DX: 0, DY: 1, Blur: 2, Color: scene.Color{A: 0.25}},
		"drop-shadow(3px 5px)":                            {DX: 3, DY: 5, Color: scene.RGB(0, 0, 0)},
	} {
		if got := DropShadow(in); got == nil || *got != *want {
			t.Errorf("DropShadow(%q) = %+v, want %+v", in, got, want)
		}
	}
	for _, in := range []string{"url(#drop-shadow)", "none", ""} {
		if got := DropShadow(in); got != nil {
			t.Errorf("DropShadow(%q) = %+v, want nil", in, got)
		}
	}
}
