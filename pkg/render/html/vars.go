package html

import (
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// The look of a theme is set once, in theme.yaml, for every output
// (theme.Look). themeVars turns what a theme changes against the default
// theme into CSS custom properties that default.css reads; the keys of the
// page (margins, running heads) have no meaning in HTML and are not in a Look.

// colourVars maps the colour keys of a Look to the properties; when a theme
// changes one it sets all of them, so that the dark scheme of default.css
// never mixes with its colours.
var colourVars = map[string]string{
	"colour.background": "bg", "colour.text": "fg", "colour.heading": "heading", "colour.code-background": "code-bg",
	"colour.rule": "rule", "colour.table-head": "th-bg", "colour.table-stripe": "stripe-bg", "colour.table-rule": "table-rule",
	"colour.link": "link", "colour.muted": "muted", "colour.note": "note", "colour.tip": "tip",
	"colour.important": "important", "colour.warning": "warning", "colour.caution": "caution",
}

var defaultLook = sync.OnceValue(func() theme.Look {
	res, err := theme.NewCatalog(defaulttheme.Pack()).Resolve(theme.Ref{Name: "default"})
	if err != nil {
		panic(err) // the built-in theme is checked by its own tests
	}
	return res.Look()
})

// themeVars is a :root rule with what res sets differently from the default
// theme; empty when it sets nothing.
func themeVars(res *theme.Resolved) string {
	all := res.Look()
	got := all.Since(defaultLook())
	var b strings.Builder
	colours := false
	for k := range colourVars {
		_, set := got[k]
		colours = colours || set
	}
	if colours {
		b.WriteString("color-scheme:light;")
		keys := make([]string, 0, len(colourVars))
		for k := range colourVars {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if v := all[k]; v != "" {
				b.WriteString("--" + colourVars[k] + ":" + v + ";")
			}
		}
	}
	if v, ok := got["font.size"]; ok {
		b.WriteString("--font-size:" + v + ";")
	}
	base, ok := points(all["font.size"])
	if ok {
		if lead, ok := points(all["font.leading"]); ok && (got["font.leading"] != "" || got["font.size"] != "") {
			b.WriteString("--line-height:" + num(lead/base) + ";")
		}
		sizes := []string{"title", "h1", "h2", "h3", "h4", "h5", "h6"}
		for _, n := range sizes {
			key := "font." + n + "-size"
			if _, set := got[key]; !set && got["font.size"] == "" {
				continue
			}
			if s, ok := points(all[key]); ok {
				b.WriteString("--" + n + ":" + num(s/base) + "em;")
			}
		}
	}
	for k, name := range map[string]string{"font.body": "font-body", "font.heading": "font-heading", "font.mono": "font-mono"} {
		if _, set := got[k]; !set {
			continue
		}
		if f := res.Fonts[all[k]].Font.Family; f != "" {
			b.WriteString("--" + name + ":" + strconv.Quote(f) + ";")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return ":root{" + b.String() + "}"
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', 3, 64) }

// points reads a length such as 11pt, 4mm, 1.5cm or 0.2in as points.
func points(s string) (float64, bool) {
	for _, u := range []struct {
		suffix string
		pt     float64
	}{{"pt", 1}, {"mm", 72 / 25.4}, {"cm", 72 / 2.54}, {"in", 72}} {
		if v, ok := strings.CutSuffix(s, u.suffix); ok {
			f, err := strconv.ParseFloat(v, 64)
			return f * u.pt, err == nil && f > 0
		}
	}
	return 0, false
}
