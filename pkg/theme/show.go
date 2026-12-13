package theme

import (
	"bytes"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// leaf is a value of a theme and the theme that gave it.
type leaf struct {
	value, from string
	// over is the value this one replaced, and the theme it came from; empty
	// when it replaced nothing.
	overValue, overFrom string
}

// flow writes a node as one line of YAML.
func flow(n *yaml.Node) string {
	if n.Kind == yaml.ScalarNode {
		return n.Value
	}
	c := *n
	setFlow(&c)
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	_ = enc.Encode(&c)
	_ = enc.Close()
	return strings.TrimSpace(b.String())
}

func setFlow(n *yaml.Node) {
	if n.Kind == yaml.MappingNode || n.Kind == yaml.SequenceNode {
		n.Style = yaml.FlowStyle
	}
	if len(n.Content) == 0 {
		return
	}
	n.Content = slices.Clone(n.Content)
	for i, c := range n.Content {
		cc := *c
		setFlow(&cc)
		n.Content[i] = &cc
	}
}

// leaves lists the values of a tree by path. A sequence, an empty mapping and
// a scalar are values.
func leaves(n *yaml.Node, prefix string, into map[string]string) {
	if n == nil {
		return
	}
	if n.Kind == yaml.MappingNode && len(n.Content) > 0 {
		for i := 0; i < len(n.Content); i += 2 {
			leaves(n.Content[i+1], prefix+"."+n.Content[i].Value, into)
		}
		return
	}
	into[prefix] = flow(n)
}

// manifestLeaves are the values one pack sets: its fonts, colours and pdf
// section, by path.
func manifestLeaves(m *Manifest) map[string]string {
	out := map[string]string{}
	for k, f := range m.Fonts {
		var parts []string
		for s := StyleRegular; s <= StyleBoldItalic; s++ {
			if file := f.file(s); file != "" {
				parts = append(parts, s.String()+": "+file)
			}
		}
		if f.Family != "" {
			parts = append(parts, "family: "+f.Family)
		}
		out["fonts."+k] = "{" + strings.Join(parts, ", ") + "}"
	}
	for k, v := range m.Colours {
		out["colours."+k] = v
	}
	if m.PDF != nil {
		leaves(m.PDF, "pdf", out)
	}
	if m.Docx != nil {
		leaves(m.Docx, "docx", out)
	}
	return out
}

// Show writes the effective theme as YAML, one value to a line, each with a
// comment that says which theme gave it and, when it replaced a parent's
// value, what that was. colour adds ANSI colour to the comments and to the
// values the theme itself sets.
func (r *Resolved) Show(w io.Writer, colour bool) error {
	src := map[string]*leaf{}
	for _, p := range r.Chain {
		key := p.Manifest.Key()
		for path, v := range manifestLeaves(p.Manifest) {
			l := &leaf{value: v, from: key}
			if old, ok := src[path]; ok && old.value != v {
				l.overValue, l.overFrom = old.value, old.from
			} else if ok {
				l.overFrom = old.from // the same value, set again
			}
			src[path] = l
		}
	}
	last := r.Chain[len(r.Chain)-1].Manifest.Key()
	paint := func(code, s string) string {
		if !colour {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	comment := func(l *leaf) string {
		c := "# " + l.from
		switch {
		case l.overValue != "":
			c += "; overrides " + l.overValue + " from " + l.overFrom
		case l.overFrom != "":
			c += "; the same as " + l.overFrom
		}
		return paint("2", c)
	}
	var out strings.Builder
	chain := make([]string, len(r.Chain))
	for i, p := range r.Chain {
		chain[i] = p.Manifest.Key()
	}
	fmt.Fprintf(&out, "# %s\n# the chain, from the root: %s\n", last, strings.Join(chain, " > "))
	var emit func(n *yaml.Node, path string, depth int)
	emit = func(n *yaml.Node, path string, depth int) {
		ind := strings.Repeat("  ", depth)
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i].Value, n.Content[i+1]
			p := path + "." + k
			if v.Kind == yaml.MappingNode && len(v.Content) > 0 {
				fmt.Fprintf(&out, "%s%s:\n", ind, k)
				emit(v, p, depth+1)
				continue
			}
			l := src[p]
			if l == nil { // a value no pack sets: it came from a merge of lists
				l = &leaf{value: flow(v), from: last}
			}
			val := l.value
			if l.from == last {
				val = paint("1", val)
			}
			fmt.Fprintf(&out, "%s%s: %s  %s\n", ind, k, val, comment(l))
		}
	}
	section := func(name string, paths map[string]*leaf) {
		var keys []string
		for p := range paths {
			if strings.HasPrefix(p, name+".") {
				keys = append(keys, p)
			}
		}
		if len(keys) == 0 {
			return
		}
		sort.Strings(keys)
		fmt.Fprintf(&out, "%s:\n", name)
		for _, p := range keys {
			l := paths[p]
			val := l.value
			if name == "colours" && strings.HasPrefix(val, "#") {
				val = `"` + val + `"`
			}
			if l.from == last {
				val = paint("1", val)
			}
			fmt.Fprintf(&out, "  %s: %s  %s\n", strings.TrimPrefix(p, name+"."), val, comment(l))
		}
	}
	section("fonts", src)
	section("colours", src)
	if len(r.PDF.Content) > 0 {
		out.WriteString("pdf:\n")
		emit(r.PDF, "pdf", 1)
	}
	if len(r.Docx.Content) > 0 {
		out.WriteString("docx:\n")
		emit(r.Docx, "docx", 1)
	}
	for _, p := range r.Chain {
		for _, rn := range []string{"docx", "html"} {
			if f, ok := p.Manifest.Files[rn]; ok && (rn == "html" || strings.EqualFold(path.Ext(f), ".dotx")) {
				fmt.Fprintf(&out, "%s: %s  %s\n", rn, f, paint("2", "# "+p.Manifest.Key()))
			}
		}
	}
	_, err := io.WriteString(w, out.String())
	return err
}
