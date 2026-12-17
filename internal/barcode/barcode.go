// Package barcode draws QR codes and barcodes as SVG (.specs/aldvs-barcodes.md):
// qrcode names the 2D codes, barcode the 1D codes, and the type attribute
// chooses the symbology. The encoders are github.com/boombuler/barcode.
package barcode

import (
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	bc "github.com/boombuler/barcode"
	"github.com/boombuler/barcode/aztec"
	"github.com/boombuler/barcode/codabar"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/code93"
	"github.com/boombuler/barcode/datamatrix"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/pdf417"
	"github.com/boombuler/barcode/qr"
	"github.com/boombuler/barcode/twooffive"

	"github.com/dihedron/aldvs/pkg/svgreader"
)

// Limits on untrusted input (T-BC-01).
const (
	MaxData  = 4 << 10 // bytes of data in a code
	MaxCodes = 256     // distinct codes in a document (Cache)
	max1D    = 10_000  // modules of a 1D code
	max2D    = 600 * 600
)

// Error is a code that cannot be drawn (barcode.invalid, barcode.limit) or an
// attribute that was ignored (barcode.attribute).
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func fail(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

type options struct {
	typ                      string
	xdim, ydim, height, mrg  float64
	fg, bg                   string // #rrggbb; bg "" is transparent
	qrLevel                  qr.ErrorCorrectionLevel
	pdfLevel                 byte
	checksum, fullASCII, txt bool
}

type encoder func(data string, o *options) (bc.Barcode, error)

// kinds are the types of each name; the first of defaults is the default.
var kinds = map[string]map[string]encoder{
	"qrcode": {
		"qr":         func(d string, o *options) (bc.Barcode, error) { return qr.Encode(d, o.qrLevel, qr.Auto) },
		"datamatrix": func(d string, _ *options) (bc.Barcode, error) { return datamatrix.Encode(d) },
		"aztec":      func(d string, _ *options) (bc.Barcode, error) { return aztec.Encode([]byte(d), 23, 0) },
		"pdf417":     func(d string, o *options) (bc.Barcode, error) { return pdf417.Encode(d, o.pdfLevel) },
	},
	"barcode": {
		"code128": func(d string, _ *options) (bc.Barcode, error) { return code128.Encode(d) },
		"code39":  func(d string, o *options) (bc.Barcode, error) { return code39.Encode(d, o.checksum, o.fullASCII) },
		"code93":  func(d string, o *options) (bc.Barcode, error) { return code93.Encode(d, o.checksum, o.fullASCII) },
		"ean8":    eanOf(7),
		"ean13":   eanOf(12),
		"codabar": func(d string, _ *options) (bc.Barcode, error) { return codabar.Encode(d) },
		"code25":  func(d string, _ *options) (bc.Barcode, error) { return twooffive.Encode(d, false) },
		"code25interleaved": func(d string, _ *options) (bc.Barcode, error) {
			return twooffive.Encode(d, true)
		},
	},
}

var defaults = map[string]string{"qrcode": "qr", "barcode": "code128"}

// eanOf encodes an EAN of n digits and its check digit: ean.Encode would
// take either length.
func eanOf(n int) encoder {
	return func(d string, o *options) (bc.Barcode, error) {
		if len(d) != n && len(d) != n+1 {
			return nil, fmt.Errorf("%s takes %d or %d digits", o.typ, n, n+1)
		}
		if strings.Trim(d, "0123456789") != "" {
			return nil, fmt.Errorf("%s takes only digits", o.typ)
		}
		return ean.Encode(d)
	}
}

// IsBlock says a block is a code: a listing or literal block styled qrcode
// or barcode.
func IsBlock(name, style string) bool {
	return (name == "listing" || name == "literal") && defaults[style] != ""
}

// Draw draws data as the code name (qrcode or barcode) with the attributes
// of the block or macro. warnings are the attributes ignored; err is an
// *Error when the code cannot be drawn.
func Draw(name, data string, attrs map[string]string) (svg []byte, warnings []*Error, err error) {
	o, warnings, err := parse(name, attrs)
	if err != nil {
		return nil, warnings, err
	}
	code, err := o.encode(data)
	if err != nil {
		return nil, warnings, err
	}
	return o.svg(code, data), warnings, nil
}

// encode is Draw without the drawing.
func encode(name, data string, attrs map[string]string) (bc.Barcode, []*Error, error) {
	o, warnings, err := parse(name, attrs)
	if err != nil {
		return nil, warnings, err
	}
	code, err := o.encode(data)
	return code, warnings, err
}

func typeList(name string) string {
	return strings.Join(slices.Sorted(maps.Keys(kinds[name])), ", ")
}

// parse reads the attributes; an invalid one is a warning and its default.
func parse(name string, a map[string]string) (*options, []*Error, error) {
	types, ok := kinds[name]
	if !ok {
		return nil, nil, fail("barcode.invalid", "%s is not qrcode or barcode", name)
	}
	o := &options{typ: a["type"]}
	if o.typ == "" {
		o.typ = defaults[name]
	}
	if _, ok := types[o.typ]; !ok {
		for other, ts := range kinds {
			if _, ok := ts[o.typ]; ok && other != name {
				dim := map[string]string{"qrcode": "2D", "barcode": "1D"}[other]
				return nil, nil, fail("barcode.invalid", "%s is a %s code: use %s", o.typ, dim, other)
			}
		}
		return nil, nil, fail("barcode.invalid", "%s has no type %q: the types are %s", name, o.typ, typeList(name))
	}
	var warns []*Error
	warn := func(key, format string, args ...any) {
		warns = append(warns, fail("barcode.attribute", "%s=%q is ignored: "+format, append([]any{key, a[key]}, args...)...))
	}
	num := func(key string, def, lo, hi float64) float64 {
		s, ok := a[key]
		if !ok || s == "" {
			return def
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil || math.IsNaN(v) {
			warn(key, "not a number")
			return def
		}
		return min(max(v, lo), hi)
	}
	colour := func(key, def string, clear bool) string {
		s, ok := a[key]
		if !ok || s == "" {
			return def
		}
		if clear && s == "transparent" {
			return ""
		}
		c, err := svgreader.ParseColor(s)
		if err != nil || c.IsNone {
			warn(key, "not a colour")
			return def
		}
		return fmt.Sprintf("#%02x%02x%02x", byte(math.Round(c.R*255)), byte(math.Round(c.G*255)), byte(math.Round(c.B*255)))
	}
	flag := func(key string) bool {
		v, ok := a[key]
		return ok && v != "false"
	}
	o.xdim = num("xdim", 1, 0.1, 100)
	o.ydim = num("ydim", o.xdim, 0.1, 100)
	o.height = num("height", 100, 1, 1000)
	o.mrg = num("margin", 10, 0, 1000)
	o.fg = colour("foreground", "#000000", false)
	o.bg = colour("background", "#ffffff", true)
	o.checksum, o.fullASCII, o.txt = flag("checksum"), flag("full-ascii"), flag("text")
	o.qrLevel, o.pdfLevel = qr.M, 2
	if lv, ok := a["level"]; ok && lv != "" {
		switch o.typ {
		case "qr":
			if k := strings.Index("LMQH", strings.ToUpper(lv)); len(lv) == 1 && k >= 0 {
				o.qrLevel = qr.ErrorCorrectionLevel(k)
			} else {
				warn("level", "QR levels are L, M, Q and H")
			}
		case "pdf417":
			if n, err := strconv.Atoi(lv); err == nil && n >= 0 && n <= 8 {
				o.pdfLevel = byte(n)
			} else {
				warn("level", "PDF417 levels are 0 to 8")
			}
		}
	}
	return o, warns, nil
}

// encode runs the encoder under recover (T-BC-02) and checks the size.
func (o *options) encode(data string) (code bc.Barcode, err error) {
	switch {
	case data == "":
		return nil, fail("barcode.invalid", "%s: no data", o.typ)
	case len(data) > MaxData:
		return nil, fail("barcode.limit", "%s: the data is longer than %d bytes", o.typ, MaxData)
	}
	defer func() {
		if p := recover(); p != nil {
			code, err = nil, fail("barcode.invalid", "%s cannot encode the data: %v", o.typ, p)
		}
	}()
	enc := kinds["qrcode"][o.typ]
	if enc == nil {
		enc = kinds["barcode"][o.typ]
	}
	code, e := enc(data, o)
	if e != nil {
		return nil, fail("barcode.invalid", "%s cannot encode the data: %v", o.typ, e)
	}
	b := code.Bounds()
	if b.Dy() == 1 && b.Dx() > max1D || b.Dx()*b.Dy() > max2D {
		return nil, fail("barcode.limit", "%s: the code has %d modules, more than %d", o.typ, b.Dx()*b.Dy(), map[bool]int{true: max1D, false: max2D}[b.Dy() == 1])
	}
	return code, nil
}

// dark says a module of the library's image is a bar.
func dark(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r+g+b < 3*0x8000
}

// run is n dark modules from (x, y), in modules from the code's corner.
type run struct{ x, y, n int }

// runs merges the dark modules of each row.
func runs(code bc.Barcode) []run {
	b := code.Bounds()
	var out []run
	for y := b.Min.Y; y < b.Max.Y; y++ {
		start := -1
		for x := b.Min.X; x <= b.Max.X; x++ {
			on := x < b.Max.X && dark(code.At(x, y))
			switch {
			case on && start < 0:
				start = x
			case !on && start >= 0:
				out = append(out, run{start - b.Min.X, y - b.Min.Y, x - start})
				start = -1
			}
		}
	}
	return out
}

func num(v float64) string {
	return strconv.FormatFloat(math.Round(v*1000)/1000, 'f', -1, 64)
}

// svg draws the code: the background, one path of the runs, and the text
// line of a 1D code.
func (o *options) svg(code bc.Barcode, data string) []byte {
	b := code.Bounds()
	oneD := code.Metadata().Dimensions == 1
	mw, mh := o.xdim, o.ydim
	if oneD {
		mh = o.height
	}
	font := 10 * o.xdim
	w, h := float64(b.Dx())*mw+2*o.mrg, float64(b.Dy())*mh+2*o.mrg
	text := oneD && o.txt
	if text {
		h += 1.2 * font
	}
	var s strings.Builder
	fmt.Fprintf(&s, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %[1]s %[2]s" shape-rendering="crispEdges">`, num(w), num(h))
	if o.bg != "" {
		fmt.Fprintf(&s, `<rect width="%s" height="%s" fill="%s"/>`, num(w), num(h), o.bg)
	}
	fmt.Fprintf(&s, `<path fill="%s" d="`, o.fg)
	for _, r := range runs(code) {
		fmt.Fprintf(&s, "M%s %sh%sv%sh-%[3]sz", num(o.mrg+float64(r.x)*mw), num(o.mrg+float64(r.y)*mh), num(float64(r.n)*mw), num(mh))
	}
	s.WriteString(`"/>`)
	if text {
		fmt.Fprintf(&s, `<text x="%s" y="%s" font-family="monospace" font-size="%s" text-anchor="middle" fill="%s">`, num(w/2), num(o.mrg+mh+font), num(font), o.fg)
		_ = xml.EscapeText(&s, []byte(data)) // a strings.Builder does not fail
		s.WriteString(`</text>`)
	}
	s.WriteString(`</svg>`)
	return []byte(s.String())
}

// keys are the attributes that change the drawing.
var keys = []string{"type", "xdim", "ydim", "height", "margin", "foreground", "background", "level", "checksum", "full-ascii", "text"}

type entry struct {
	svg   []byte
	warns []*Error
	err   error
}

// Cache draws each distinct code of a document once, and at most MaxCodes
// of them. The zero value is ready; it is not safe for concurrent use.
type Cache struct {
	m map[[32]byte]entry
}

// Draw is the package's Draw, reused for the same name, data and attributes.
func (c *Cache) Draw(name, data string, attrs map[string]string) ([]byte, []*Error, error) {
	h := sha256.New()
	for _, s := range []string{name, data} {
		_, _ = fmt.Fprintf(h, "%d:%s", len(s), s) // a hash does not fail
	}
	for _, k := range keys {
		if v, ok := attrs[k]; ok {
			_, _ = fmt.Fprintf(h, "%s=%d:%s", k, len(v), v)
		}
	}
	var sum [32]byte
	h.Sum(sum[:0])
	if e, ok := c.m[sum]; ok {
		return e.svg, e.warns, e.err
	}
	if len(c.m) >= MaxCodes {
		return nil, nil, fail("barcode.limit", "more than %d codes in the document", MaxCodes)
	}
	if c.m == nil {
		c.m = map[[32]byte]entry{}
	}
	svg, warns, err := Draw(name, data, attrs)
	c.m[sum] = entry{svg, warns, err}
	return svg, warns, err
}
