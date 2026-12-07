package pdf

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend"
)

// calloutRune is where the callouts of a listing begin among the private use
// characters: <3> at the end of a line of code is the character calloutRune+3
// until the items of the line are made, and then a numbered disc.
const calloutRune = 0xE000

// calloutTail is a run of callout marks at the end of a line of code, and the
// comment mark before it, which Asciidoctor drops.
var calloutTail = regexp.MustCompile(`(?m)[ \t]*(?://|#|--|;;)?[ \t]*(?:<\d{1,3}>[ \t]*)+$`)

var calloutMark = regexp.MustCompile(`<(\d{1,3})>`)

// markCallouts replaces the callout marks at the end of the lines of code,
// "<1>" and "<1> <2>", with one private use character each.
func markCallouts(code string) string {
	return calloutTail.ReplaceAllStringFunc(code, func(tail string) string {
		var sb strings.Builder
		sb.WriteString(" ")
		for _, m := range calloutMark.FindAllStringSubmatch(tail, -1) {
			n, _ := strconv.Atoi(m[1])
			sb.WriteRune(rune(calloutRune + n))
		}
		return sb.String()
	})
}

// withCallouts turns the private use characters of the items into numbered
// discs, the way Asciidoctor draws a callout, at the size of the text.
func (b *builder) withCallouts(items []any, size bag.ScaledPoint) []any {
	var out []any
	for _, it := range items {
		switch v := it.(type) {
		case string:
			out = append(out, b.calloutSplit(v, size)...)
		case *frontend.Text:
			v.Items = b.withCallouts(v.Items, size)
			out = append(out, v)
		default:
			out = append(out, it)
		}
	}
	return out
}

func (b *builder) calloutSplit(s string, size bag.ScaledPoint) []any {
	var out []any
	var run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			out = append(out, run.String())
			run.Reset()
		}
	}
	for _, r := range s {
		if r > calloutRune && r <= calloutRune+999 {
			if disc := b.callout(int(r-calloutRune), size); disc != nil {
				flush()
				out = append(out, disc)
				continue
			}
			run.WriteString("<" + strconv.Itoa(int(r-calloutRune)) + ">")
			continue
		}
		run.WriteRune(r)
	}
	flush()
	return out
}

// callout is the numbered disc of a callout: white digits on a dark disc, as
// tall as the text. It is nil when the drawing fails and the caller keeps
// the plain mark.
func (b *builder) callout(n int, size bag.ScaledPoint) any {
	pt := float64(size) / float64(bag.MustSP("1pt"))
	digits := strconv.Itoa(n)
	fs := 52.0
	if len(digits) > 1 {
		fs = 40
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%[1]gpt" height="%[1]gpt" viewBox="0 0 100 100">`+
		`<circle cx="50" cy="52" r="44" fill="#444444"/>`+
		`<text x="50" y="%[2]g" font-family="sans-serif" font-weight="bold" font-size="%[3]g" text-anchor="middle" fill="#ffffff">%[4]s</text></svg>`,
		pt*1.0, 52+fs*0.35, fs, digits)
	pic, err := b.picture("callout-"+digits+".svg", []byte(svg), nil, b.width)
	if err != nil {
		return nil
	}
	return inlinePicture(pic)
}
