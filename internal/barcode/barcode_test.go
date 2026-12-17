package barcode

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"

	bc "github.com/boombuler/barcode"
)

// good is data every type draws.
var good = []struct{ name, typ, data string }{
	{"qrcode", "", "https://example.org/a?b=c"},
	{"qrcode", "qr", "héllo wörld"},
	{"qrcode", "datamatrix", "SN-2026-000123"},
	{"qrcode", "aztec", "TICKET 4711 / SEAT 12A"},
	{"qrcode", "pdf417", "DOC:ID-0042;EXP:2030-01-31"},
	{"barcode", "", "ALDVS-0.20.0/build#42"},
	{"barcode", "code128", "IT-00451"},
	{"barcode", "code39", "PART 1234-A"},
	{"barcode", "code93", "INV-2026/0815"},
	{"barcode", "ean8", "9638507"},
	{"barcode", "ean8", "96385074"},
	{"barcode", "ean13", "400638133393"},
	{"barcode", "ean13", "4006381333931"},
	{"barcode", "codabar", "A40156B"},
	{"barcode", "code25", "1234567"},
	{"barcode", "code25interleaved", "12345670"},
}

func attrs(kv ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return m
}

// wellFormed reads svg as XML to its end.
func wellFormed(t *testing.T, svg []byte) {
	t.Helper()
	d := xml.NewDecoder(strings.NewReader(string(svg)))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatalf("not XML: %v\n%s", err, svg)
		}
	}
}

func size(t *testing.T, svg []byte) (w, h float64) {
	t.Helper()
	m := regexp.MustCompile(`<svg [^>]*width="([0-9.]+)" height="([0-9.]+)"`).FindSubmatch(svg)
	if m == nil {
		t.Fatalf("no size in %s", svg)
	}
	w, _ = strconv.ParseFloat(string(m[1]), 64)
	h, _ = strconv.ParseFloat(string(m[2]), 64)
	return w, h
}

func code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestDraw(t *testing.T) {
	for _, c := range good {
		t.Run(c.name+"/"+c.typ+"/"+c.data, func(t *testing.T) {
			a := map[string]string{}
			if c.typ != "" {
				a["type"] = c.typ
			}
			svg, warns, err := Draw(c.name, c.data, a)
			if err != nil || len(warns) > 0 {
				t.Fatalf("err %v, warnings %v", err, warns)
			}
			wellFormed(t, svg)
			if !strings.Contains(string(svg), `shape-rendering="crispEdges"`) || !strings.Contains(string(svg), `<path `) {
				t.Errorf("svg %s", svg)
			}
		})
	}
}

func TestDefaults(t *testing.T) {
	for name, want := range map[string]string{"qrcode": bc.TypeQR, "barcode": bc.TypeCode128} {
		code, _, err := encode(name, "ABC", attrs())
		if err != nil || code.Metadata().CodeKind != want {
			t.Errorf("%s: %v %v, want %s", name, code, err, want)
		}
	}
}

func TestRefused(t *testing.T) {
	cases := []struct {
		name, data string
		a          map[string]string
		code, msg  string
	}{
		{"barcode", "x", attrs("type", "qr"), "barcode.invalid", "qr is a 2D code: use qrcode"},
		{"qrcode", "x", attrs("type", "ean13"), "barcode.invalid", "ean13 is a 1D code: use barcode"},
		{"barcode", "x", attrs("type", "upca"), "barcode.invalid", "codabar, code128, code25, code25interleaved, code39, code93, ean13, ean8"},
		{"qrcode", "x", attrs("type", "QR"), "barcode.invalid", "aztec, datamatrix, pdf417, qr"},
		{"ean13", "x", attrs(), "barcode.invalid", "ean13"},
		{"barcode", "400638133393X", attrs("type", "ean13"), "barcode.invalid", "ean13"},
		{"barcode", "4006381333932", attrs("type", "ean13"), "barcode.invalid", "ean13"},
		{"barcode", "96385074", attrs("type", "ean13"), "barcode.invalid", "ean13 takes 12 or 13 digits"},
		{"barcode", "4006381333931", attrs("type", "ean8"), "barcode.invalid", "ean8 takes 7 or 8 digits"},
		{"barcode", "12345", attrs("type", "code25interleaved"), "barcode.invalid", "code25interleaved"},
		{"barcode", "lower", attrs("type", "code39"), "barcode.invalid", "code39"},
		{"barcode", "é", attrs(), "barcode.invalid", "code128"},
		{"barcode", "", attrs(), "barcode.invalid", "no data"},
		{"qrcode", strings.Repeat("x", 3000), attrs("level", "H"), "barcode.invalid", "qr"},
		{"qrcode", strings.Repeat("x", MaxData+1), attrs(), "barcode.limit", "4096"},
		{"barcode", strings.Repeat("A", 1000), attrs("type", "code39"), "barcode.limit", "modules"},
	}
	for _, c := range cases {
		t.Run(c.msg, func(t *testing.T) {
			_, _, err := Draw(c.name, c.data, c.a)
			if code(err) != c.code || !strings.Contains(err.Error(), c.msg) {
				t.Errorf("Draw(%s, %.20q, %v) = %v (%s), want %s with %q", c.name, c.data, c.a, err, code(err), c.code, c.msg)
			}
		})
	}
}

func TestPanic(t *testing.T) {
	saved := kinds["barcode"]["code39"]
	defer func() { kinds["barcode"]["code39"] = saved }()
	kinds["barcode"]["code39"] = func(string, *options) (bc.Barcode, error) { panic("boom") }
	_, _, err := Draw("barcode", "A", attrs("type", "code39"))
	if code(err) != "barcode.invalid" || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err %v", err)
	}
}

func TestSize(t *testing.T) {
	// EAN-13 is 95 modules wide; QR "A" at level M is version 1, 21 modules.
	cases := []struct {
		name, data string
		a          map[string]string
		w, h       float64
	}{
		{"barcode", "4006381333931", attrs("type", "ean13"), 95 + 20, 100 + 20},
		{"barcode", "4006381333931", attrs("type", "ean13", "xdim", "2", "margin", "5", "height", "50"), 200, 60},
		{"barcode", "4006381333931", attrs("type", "ean13", "text", ""), 115, 120 + 12},
		{"barcode", "4006381333931", attrs("type", "ean13", "text", "false"), 115, 120},
		{"qrcode", "A", attrs(), 21 + 20, 21 + 20},
		{"qrcode", "A", attrs("xdim", "4", "margin", "0"), 84, 84},
		{"qrcode", "A", attrs("xdim", "2", "ydim", "3", "margin", "1"), 44, 65},
		{"qrcode", "A", attrs("xdim", "1000", "margin", "-5"), 2100, 2100},
		{"qrcode", "A", attrs("xdim", "0.01", "margin", "0"), 2.1, 2.1},
		{"barcode", "4006381333931", attrs("type", "ean13", "height", "1e9", "margin", "0"), 95, 1000},
	}
	for _, c := range cases {
		svg, warns, err := Draw(c.name, c.data, c.a)
		if err != nil || len(warns) > 0 {
			t.Fatalf("%v: %v %v", c.a, err, warns)
		}
		if w, h := size(t, svg); w != c.w || h != c.h {
			t.Errorf("%v: %gx%g, want %gx%g", c.a, w, h, c.w, c.h)
		}
	}
}

func TestAttributes(t *testing.T) {
	cases := []struct {
		a        map[string]string
		has, not []string
		warn     string
	}{
		{attrs(), []string{`fill="#000000"`, `<rect width="41" height="41" fill="#ffffff"/>`}, nil, ""},
		{attrs("foreground", "#f00", "background", "navy"), []string{`fill="#ff0000"`, `fill="#000080"`}, nil, ""},
		{attrs("background", "transparent"), nil, []string{"<rect"}, ""},
		{attrs("foreground", `red" onload="x`), []string{`fill="#000000"`}, []string{"onload"}, "foreground"},
		{attrs("background", "none-such"), []string{`fill="#ffffff"`}, nil, "background"},
		{attrs("xdim", "abc"), []string{`width="41"`}, nil, "xdim"},
		{attrs("xdim", "NaN"), []string{`width="41"`}, nil, "xdim"},
		{attrs("level", "Z"), nil, nil, "level"},
	}
	for _, c := range cases {
		svg, warns, err := Draw("qrcode", "A", c.a)
		if err != nil {
			t.Fatal(err)
		}
		wellFormed(t, svg)
		for _, s := range c.has {
			if !strings.Contains(string(svg), s) {
				t.Errorf("%v: no %s in %s", c.a, s, svg)
			}
		}
		for _, s := range c.not {
			if strings.Contains(string(svg), s) {
				t.Errorf("%v: %s in %s", c.a, s, svg)
			}
		}
		switch {
		case c.warn == "" && len(warns) > 0:
			t.Errorf("%v: warnings %v", c.a, warns)
		case c.warn != "" && (len(warns) != 1 || warns[0].Code != "barcode.attribute" || !strings.Contains(warns[0].Message, c.warn)):
			t.Errorf("%v: warnings %v, want one on %s", c.a, warns, c.warn)
		}
	}
}

func TestLevels(t *testing.T) {
	n := func(name string, a map[string]string) int {
		code, warns, err := encode(name, "https://example.org", a)
		if err != nil || len(warns) > 0 {
			t.Fatalf("%v: %v %v", a, err, warns)
		}
		return code.Bounds().Dx() * code.Bounds().Dy()
	}
	if l, h := n("qrcode", attrs("level", "l")), n("qrcode", attrs("level", "H")); l >= h {
		t.Errorf("QR level L %d modules, H %d", l, h)
	}
	if l, h := n("qrcode", attrs("type", "pdf417", "level", "0")), n("qrcode", attrs("type", "pdf417", "level", "8")); l >= h {
		t.Errorf("PDF417 level 0 %d modules, 8 %d", l, h)
	}
	if _, warns, _ := encode("qrcode", "x", attrs("type", "pdf417", "level", "9")); len(warns) != 1 {
		t.Errorf("PDF417 level 9: %v", warns)
	}
	// code39 with its check character is one character wider
	plain, _, _ := encode("barcode", "ABC", attrs("type", "code39"))
	sum, _, _ := encode("barcode", "ABC", attrs("type", "code39", "checksum", ""))
	full, _, err := encode("barcode", "abc", attrs("type", "code39", "full-ascii", "true"))
	if err != nil || sum.Bounds().Dx() <= plain.Bounds().Dx() || full == nil {
		t.Errorf("code39: %d %d %v", plain.Bounds().Dx(), sum.Bounds().Dx(), err)
	}
}

// TestRuns checks the merged runs against the modules, for every type.
func TestRuns(t *testing.T) {
	for _, c := range good {
		a := attrs("type", c.typ)
		if c.typ == "" {
			a = attrs()
		}
		code, _, err := encode(c.name, c.data, a)
		if err != nil {
			t.Fatal(err)
		}
		b := code.Bounds()
		got := map[[2]int]bool{}
		for _, r := range runs(code) {
			if r.n <= 0 {
				t.Fatalf("%s: empty run %v", c.data, r)
			}
			for x := r.x; x < r.x+r.n; x++ {
				got[[2]int{x, r.y}] = true
			}
		}
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				if dark(code.At(x, y)) != got[[2]int{x - b.Min.X, y - b.Min.Y}] {
					t.Fatalf("%s: module %d,%d differs", c.data, x, y)
				}
			}
		}
	}
}

func TestText(t *testing.T) {
	svg, _, err := Draw("barcode", `A<&"]]>`, attrs("text", ""))
	if err != nil {
		t.Fatal(err)
	}
	wellFormed(t, svg)
	if !strings.Contains(string(svg), `>A&lt;&amp;&#34;]]&gt;</text>`) || !strings.Contains(string(svg), `font-family="monospace"`) {
		t.Errorf("%s", svg)
	}
	svg, _, _ = Draw("qrcode", "A", attrs("text", ""))
	if strings.Contains(string(svg), "<text") {
		t.Errorf("a 2D code has no text line: %s", svg)
	}
}

func TestCache(t *testing.T) {
	var c Cache
	a, _, err := c.Draw("qrcode", "A", attrs("xdim", "2", "role", "x"))
	b, _, _ := c.Draw("qrcode", "A", attrs("xdim", "2", "id", "y"))
	if err != nil || &a[0] != &b[0] {
		t.Errorf("not reused: %v", err)
	}
	if _, _, err := c.Draw("qrcode", "A", attrs("xdim", "3")); err != nil {
		t.Fatal(err)
	}
	// the refused count too, and a refused code stays refused
	if _, _, err := c.Draw("barcode", "x", attrs("type", "qr")); code(err) != "barcode.invalid" {
		t.Fatal(err)
	}
	if _, _, err := c.Draw("barcode", "x", attrs("type", "qr")); code(err) != "barcode.invalid" {
		t.Fatal(err)
	}
	for i := len(c.m); i < MaxCodes; i++ {
		if _, _, err := c.Draw("barcode", fmt.Sprint(i), nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := c.Draw("barcode", "one more", nil); code(err) != "barcode.limit" {
		t.Errorf("code %d: %v", MaxCodes+1, err)
	}
	if _, _, err := c.Draw("qrcode", "A", attrs("xdim", "2")); err != nil {
		t.Errorf("a drawn code is still served: %v", err)
	}
}

func TestIsBlock(t *testing.T) {
	for _, c := range []struct {
		name, style string
		want        bool
	}{{"listing", "qrcode", true}, {"literal", "barcode", true}, {"pass", "qrcode", false}, {"listing", "mermaid", false}, {"open", "barcode", false}} {
		if IsBlock(c.name, c.style) != c.want {
			t.Errorf("IsBlock(%s, %s) != %v", c.name, c.style, c.want)
		}
	}
}

func FuzzDraw(f *testing.F) {
	for _, c := range good {
		f.Add(c.name, c.typ, c.data, "2", "M", "#123")
	}
	f.Add("qrcode", "aztec", "\x00\xff", "1e308", "H", "red")
	f.Add("barcode", "codabar", "A--B", "-1", "", "")
	f.Fuzz(func(t *testing.T, name, typ, data, xdim, level, fg string) {
		svg, _, err := Draw(name, data, attrs("type", typ, "xdim", xdim, "level", level, "foreground", fg, "text", "", "checksum", ""))
		if err != nil {
			if code(err) == "" {
				t.Fatalf("error without a code: %v", err)
			}
			return
		}
		wellFormed(t, svg)
		if len(svg) > 4<<20 {
			t.Fatalf("svg of %d bytes", len(svg))
		}
	})
}

func BenchmarkQR40(b *testing.B) {
	data := strings.Repeat("x", 2300) // version 40 at level L
	for b.Loop() {
		if _, _, err := Draw("qrcode", data, attrs("level", "L")); err != nil {
			b.Fatal(err)
		}
	}
}
