package theme

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Look is the look a theme sets once, for every output: the values of its
// colours, fonts and text that the renderers other than the PDF one share. The
// keys are the names of the docx section (colour.heading, font.body,
// font.size...), because they are the plainest; the values are "#rrggbb"
// colours, font names of the theme, and lengths such as 11pt. The page keys,
// margins and running heads are the PDF's own and are not in it.
type Look map[string]string

// lookPaths says where in the merged pdf section each key of a Look is, and the
// colours of the manifest that give the rest.
var lookPaths = map[string][]string{
	"colour.text":               {"text", "colour"},
	"colour.heading":            {"block", "heading", "colour"},
	"colour.code-background":    {"block", "code", "background"},
	"colour.sidebar-background": {"block", "sidebar", "background"},
	"colour.quote-bar":          {"block", "quote", "bar-colour"},
	"colour.caption":            {"block", "image", "caption", "colour"},
	"colour.rule":               {"block", "border-colour"},
	"colour.table-head":         {"block", "table", "header-background"},
	"colour.table-stripe":       {"block", "table", "stripe-background"},
	"colour.table-rule":         {"block", "table", "border-colour"},
	"colour.note":               {"block", "admonition", "kinds", "note", "colour"},
	"colour.tip":                {"block", "admonition", "kinds", "tip", "colour"},
	"colour.important":          {"block", "admonition", "kinds", "important", "colour"},
	"colour.warning":            {"block", "admonition", "kinds", "warning", "colour"},
	"colour.caution":            {"block", "admonition", "kinds", "caution", "colour"},
	"text.align":                {"text", "align"},
	"text.hyphenate":            {"text", "hyphenate"},
	"font.body":                 {"text", "font"},
	"font.heading":              {"block", "heading", "font"},
	"font.mono":                 {"block", "code", "font"},
	"font.size":                 {"text", "size"},
	"font.leading":              {"text", "leading"},
	"font.title-size":           {"title", "size"},
	"page.size":                 {"page", "size"},
}

// Look reads the shared look of a resolved theme.
func (r *Resolved) Look() Look {
	l := Look{}
	for k, path := range lookPaths {
		v := Scalar(r.PDF, path...)
		if strings.HasPrefix(k, "colour.") {
			v = r.colour(v)
		}
		if v != "" {
			l[k] = v
		}
	}
	for i := 0; i < 6; i++ {
		if v := Scalar(r.PDF, "block", "heading", "levels", strconv.Itoa(i), "size"); v != "" {
			l["font.h"+strconv.Itoa(i+1)+"-size"] = v
		}
	}
	for k, name := range map[string]string{"colour.background": "default-background-colour", "colour.link": "default-link-colour", "colour.muted": "default-muted-colour"} {
		if v := r.Colours[name]; v != "" {
			l[k] = v
		}
	}
	// one margin when the four sides agree
	m := Scalar(r.PDF, "page", "margin", "top")
	for _, side := range []string{"right", "bottom", "left"} {
		if Scalar(r.PDF, "page", "margin", side) != m {
			m = ""
		}
	}
	if m != "" {
		l["page.margin"] = m
	}
	return l
}

// colour is the "#rrggbb" a colour name or literal stands for, or "".
func (r *Resolved) colour(v string) string {
	if c, ok := r.Colours[v]; ok {
		return c
	}
	if hexRx.MatchString(v) {
		return v
	}
	return ""
}

// Since is what l sets differently from base, the look of the default theme:
// a renderer that has defaults of its own takes only these over them.
func (l Look) Since(base Look) Look {
	out := Look{}
	for k, v := range l {
		if base[k] != v {
			out[k] = v
		}
	}
	return out
}

// Scalar is the value at a path of keys in a yaml mapping (a number indexes a
// list), or "" when there is none.
func Scalar(n *yaml.Node, path ...string) string {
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
			if err != nil || i < 0 || i >= len(n.Content) {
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
