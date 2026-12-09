package svgreader

import (
	"image"
	"strings"
	"testing"
)

func raster(t *testing.T, src string, w, h int) (*image.NRGBA, []string) {
	t.Helper()
	doc, err := Parse(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	var warns []string
	img, err := doc.Rasterize(w, h, func(m string) { warns = append(warns, m) })
	if err != nil {
		t.Fatal(err)
	}
	return img, warns
}

func px(img *image.NRGBA, x, y int) [4]uint8 {
	i := img.PixOffset(x, y)
	return [4]uint8{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}
}

func near(a, b [4]uint8, tol int) bool {
	for i := range a {
		if d := int(a[i]) - int(b[i]); d > tol || d < -tol {
			return false
		}
	}
	return true
}

const svgHead = `<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40" viewBox="0 0 40 40">`

func TestRasterFillsShapes(t *testing.T) {
	img, _ := raster(t, svgHead+`<rect x="0" y="0" width="20" height="40" fill="#ff0000"/>`+
		`<circle cx="30" cy="20" r="8" fill="rgb(0,0,255)"/></svg>`, 40, 40)
	if got := px(img, 5, 20); !near(got, [4]uint8{255, 0, 0, 255}, 1) {
		t.Errorf("red rect: %v", got)
	}
	if got := px(img, 30, 20); !near(got, [4]uint8{0, 0, 255, 255}, 1) {
		t.Errorf("blue circle: %v", got)
	}
	if got := px(img, 24, 2); got[3] != 0 {
		t.Errorf("the ground is transparent: %v", got)
	}
	if got := px(img, 30, 30); got[3] != 0 {
		t.Errorf("outside the circle: %v", got)
	}
}

func TestRasterStrokesAndDashes(t *testing.T) {
	img, _ := raster(t, svgHead+`<line x1="0" y1="10" x2="40" y2="10" stroke="#00ff00" stroke-width="4" stroke-dasharray="10 10"/>`+
		`<polyline points="5,30 20,30 20,38" fill="none" stroke="#000" stroke-width="3" stroke-linejoin="round"/></svg>`, 40, 40)
	if got := px(img, 5, 10); !near(got, [4]uint8{0, 255, 0, 255}, 1) {
		t.Errorf("dash: %v", got)
	}
	if got := px(img, 15, 10); got[3] != 0 {
		t.Errorf("gap: %v", got)
	}
	if got := px(img, 12, 30); got[3] != 255 {
		t.Errorf("polyline: %v", got)
	}
	if got := px(img, 20, 35); got[3] != 255 {
		t.Errorf("the turn: %v", got)
	}
}

func TestRasterGradients(t *testing.T) {
	img, _ := raster(t, svgHead+`<defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#000000"/><stop offset="1" stop-color="#ffffff"/></linearGradient>`+
		`<radialGradient id="r" cx="0.5" cy="0.5" r="0.5"><stop offset="0" stop-color="#ff0000"/><stop offset="1" stop-color="#0000ff"/></radialGradient></defs>`+
		`<rect width="40" height="20" fill="url(#g)"/><rect y="20" width="40" height="20" fill="url(#r)"/></svg>`, 40, 40)
	l, m, r := px(img, 1, 5), px(img, 20, 5), px(img, 38, 5)
	if l[0] >= m[0] || m[0] >= r[0] || r[0] < 230 || l[0] > 25 {
		t.Errorf("linear: %v %v %v", l, m, r)
	}
	c, e := px(img, 20, 30), px(img, 1, 30)
	if c[0] < 200 || c[2] > 60 {
		t.Errorf("radial centre should be red: %v", c)
	}
	if e[2] < 150 {
		t.Errorf("radial edge should be blue: %v", e)
	}
}

func TestRasterEvenOddAndOpacity(t *testing.T) {
	img, _ := raster(t, svgHead+`<path d="M0 0H40V40H0Z M10 10H30V30H10Z" fill="#000" fill-rule="evenodd"/>`+
		`<rect x="12" y="12" width="4" height="4" fill="#ff0000" opacity="0.5"/></svg>`, 40, 40)
	if got := px(img, 20, 20); got[3] != 0 {
		t.Errorf("the hole: %v", got)
	}
	if got := px(img, 35, 35); got[3] != 255 {
		t.Errorf("the ring: %v", got)
	}
	if got := px(img, 14, 14); got[3] < 120 || got[3] > 135 {
		t.Errorf("half opaque: %v", got)
	}
}

func TestRasterAntialiasesAndScales(t *testing.T) {
	img, _ := raster(t, svgHead+`<polygon points="0,0 40,0 0,40" fill="#000"/></svg>`, 80, 80)
	edge := px(img, 40, 39)
	if edge[3] == 0 || edge[3] == 255 {
		t.Errorf("the diagonal has no soft edge: %v", edge)
	}
	if got := px(img, 10, 10); got[3] != 255 {
		t.Errorf("scaled up: %v", got)
	}
}

func TestRasterWarnsAndRefuses(t *testing.T) {
	_, warns := raster(t, svgHead+`<text x="1" y="10">hi</text></svg>`, 10, 10)
	if len(warns) == 0 || !strings.Contains(warns[0], "text") {
		t.Errorf("no warning about text: %v", warns)
	}
	doc, _ := Parse(strings.NewReader(svgHead + `</svg>`))
	for _, wh := range [][2]int{{0, 10}, {10, -1}, {1 << 20, 1 << 20}} {
		if _, err := doc.Rasterize(wh[0], wh[1], nil); err == nil {
			t.Errorf("accepted %v", wh)
		}
	}
}

func TestRasterCapsAndJoins(t *testing.T) {
	for _, cap := range []string{"butt", "round", "square"} {
		for _, join := range []string{"miter", "round", "bevel"} {
			img, _ := raster(t, svgHead+`<path d="M5 20 L20 5 L35 20" fill="none" stroke="#000" stroke-width="6" stroke-linecap="`+cap+`" stroke-linejoin="`+join+`"/></svg>`, 40, 40)
			if got := px(img, 20, 6); got[3] == 0 {
				t.Errorf("%s %s: the apex is empty", cap, join)
			}
		}
	}
	// a point with a round cap is a dot, with a butt cap nothing
	dot, _ := raster(t, svgHead+`<path d="M20 20 L20 20" stroke="#000" stroke-width="10" stroke-linecap="round"/></svg>`, 40, 40)
	if px(dot, 20, 20)[3] == 0 {
		t.Error("no dot")
	}
}

func TestRasterClipPath(t *testing.T) {
	img, warns := raster(t, svgHead+`<defs><clipPath id="c"><rect x="0" y="0" width="20" height="40"/></clipPath></defs>`+
		`<rect width="40" height="40" fill="#ff0000" clip-path="url(#c)"/></svg>`, 40, 40)
	if got := px(img, 5, 20); !near(got, [4]uint8{255, 0, 0, 255}, 1) {
		t.Errorf("inside the clip: %v", got)
	}
	if got := px(img, 30, 20); got[3] != 0 {
		t.Errorf("outside the clip: %v", got)
	}
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
}

func TestRasterGroupOpacityIsOneObject(t *testing.T) {
	// two overlapping squares in a group at 50%: where they overlap the pixel is
	// not more opaque than elsewhere in the group
	img, _ := raster(t, svgHead+`<g opacity="0.5"><rect x="0" y="0" width="30" height="30" fill="#000"/><rect x="10" y="10" width="30" height="30" fill="#000"/></g></svg>`, 40, 40)
	a, b := px(img, 5, 5), px(img, 20, 20)
	if a[3] < 120 || a[3] > 135 || b[3] != a[3] {
		t.Errorf("alpha alone %d, where the squares overlap %d: both should be about 127", a[3], b[3])
	}
}
