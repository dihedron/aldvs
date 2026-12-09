package html

import (
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// The look of a theme is one set of values, shared by the outputs: the colours
// and fonts of theme.yaml and the text, title, heading, code, table and
// admonition keys of its pdf section. themeVars turns what a theme changes,
// against the default theme, into CSS custom properties that default.css reads;
// the keys of the page (margins, running heads) have no meaning in HTML.

// varDef is a custom property and the place of its value in the pdf section.
type varDef struct {
	name string
	path []string
}

// colourVars are the properties set together: when a theme changes one, it sets
// all, so that the dark scheme of default.css never mixes with its colours.
var colourVars = []varDef{
	{"fg", []string{"text", "colour"}},
	{"heading", []string{"block", "heading", "colour"}},
	{"code-bg", []string{"block", "code", "background"}},
	{"rule", []string{"block", "border-colour"}},
	{"th-bg", []string{"block", "table", "header-background"}},
	{"stripe-bg", []string{"block", "table", "stripe-background"}},
	{"table-rule", []string{"block", "table", "border-colour"}},
	{"note", []string{"block", "admonition", "kinds", "note", "colour"}},
	{"tip", []string{"block", "admonition", "kinds", "tip", "colour"}},
	{"important", []string{"block", "admonition", "kinds", "important", "colour"}},
	{"warning", []string{"block", "admonition", "kinds", "warning", "colour"}},
	{"caution", []string{"block", "admonition", "kinds", "caution", "colour"}},
}

// fontVars are the families a theme names with family: in its fonts.
var fontVars = []varDef{
	{"font-body", []string{"text", "font"}},
	{"font-heading", []string{"block", "heading", "font"}},
	{"font-mono", []string{"block", "code", "font"}},
}

var defaultResolved = sync.OnceValue(func() *theme.Resolved {
	res, err := theme.NewCatalog(defaulttheme.Pack()).Resolve(theme.Ref{Name: "default"})
	if err != nil {
		panic(err) // the built-in theme is checked by its own tests
	}
	return res
})

// themeVars is a :root rule with what res sets differently from the default
// theme; empty when it sets nothing.
func themeVars(res *theme.Resolved) string {
	got, base := vars(res), vars(defaultResolved())
	var b strings.Builder
	set := func(name string) {
		if v := got[name]; v != "" && v != base[name] {
			b.WriteString("--" + name + ":" + v + ";")
		}
	}
	changed := false
	for _, c := range colourVars {
		changed = changed || got[c.name] != base[c.name]
	}
	if got["bg"] != base["bg"] {
		changed = true
	}
	if changed {
		b.WriteString("color-scheme:light;")
		for _, n := range []string{"bg", "fg", "heading", "code-bg", "rule", "th-bg", "stripe-bg", "table-rule", "note", "tip", "important", "warning", "caution"} {
			if got[n] != "" {
				b.WriteString("--" + n + ":" + got[n] + ";")
			}
		}
	}
	for _, n := range []string{"font-size", "line-height", "title", "h1", "h2", "h3", "h4", "h5", "h6", "font-body", "font-heading", "font-mono"} {
		set(n)
	}
	if b.Len() == 0 {
		return ""
	}
	return ":root{" + b.String() + "}"
}

// vars reads the values of one resolved theme, each as CSS.
func vars(res *theme.Resolved) map[string]string {
	out := map[string]string{}
	pdf := res.PDF
	colour := func(v string) string {
		if c, ok := res.Colours[v]; ok {
			return c
		}
		if strings.HasPrefix(v, "#") {
			return v
		}
		return ""
	}
	out["bg"] = res.Colours["default-background-colour"]
	for _, c := range colourVars {
		out[c.name] = colour(scalar(pdf, c.path...))
	}
	for _, f := range fontVars {
		out[f.name] = quote(res.Fonts[scalar(pdf, f.path...)].Font.Family)
	}
	base, ok := points(scalar(pdf, "text", "size"))
	if !ok {
		return out
	}
	out["font-size"] = scalar(pdf, "text", "size")
	if lead, ok := points(scalar(pdf, "text", "leading")); ok {
		out["line-height"] = num(lead / base)
	}
	if t, ok := points(scalar(pdf, "title", "size")); ok {
		out["title"] = num(t/base) + "em"
	}
	for i := 0; i < 6; i++ {
		if s, ok := points(scalar(pdf, "block", "heading", "levels", strconv.Itoa(i), "size")); ok {
			out["h"+strconv.Itoa(i+1)] = num(s/base) + "em"
		}
	}
	return out
}

func quote(family string) string {
	if family == "" {
		return ""
	}
	return strconv.Quote(family)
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

// scalar is the value at a path of keys (an integer indexes a list), or "".
func scalar(n *yaml.Node, path ...string) string {
	for _, k := range path {
		if n == nil {
			return ""
		}
		switch n.Kind {
		case yaml.MappingNode:
			var next *yaml.Node
			for i := 0; i+1 < len(n.Content); i += 2 {
				if n.Content[i].Value == k {
					next = n.Content[i+1]
				}
			}
			n = next
		case yaml.SequenceNode:
			i, err := strconv.Atoi(k)
			if err != nil || i >= len(n.Content) {
				return ""
			}
			n = n.Content[i]
		default:
			return ""
		}
	}
	if n == nil || n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}
