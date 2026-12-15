package locale

import (
	"fmt"
	"io"
	"io/fs"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MaxFileBytes is the largest language YAML file read or parsed.
const MaxFileBytes = 1 << 20

const maxLocaleYAMLDepth = 16

func readBoundedLocale(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFileBytes {
		return nil, fmt.Errorf("larger than %d bytes", MaxFileBytes)
	}
	return b, nil
}

func checkLocaleYAML(n *yaml.Node, depth int) (int, string) {
	if n == nil {
		return 0, ""
	}
	if depth > maxLocaleYAMLDepth {
		return n.Line, fmt.Sprintf("yaml nesting is deeper than %d levels", maxLocaleYAMLDepth)
	}
	if n.Kind == yaml.AliasNode {
		return n.Line, "yaml aliases are not allowed in language files"
	}
	for _, c := range n.Content {
		if line, msg := checkLocaleYAML(c, depth+1); msg != "" {
			return line, msg
		}
	}
	return 0, ""
}

// Severity is how serious a problem of a language file is.
type Severity int

// The severities.
const (
	Warning Severity = iota
	Error
)

func (s Severity) String() string {
	if s == Error {
		return "error"
	}
	return "warning"
}

// Problem is something wrong in a language file.
type Problem struct {
	Line     int // 0 when it is about the file
	Severity Severity
	Message  string
}

func (p Problem) String() string {
	if p.Line == 0 {
		return fmt.Sprintf("%s: %s", p.Severity, p.Message)
	}
	return fmt.Sprintf("line %d: %s: %s", p.Line, p.Severity, p.Message)
}

// Pack is the labels of one language.
type Pack struct {
	Tag     string // normalised
	Name    string
	Source  string
	Aliases []string
	// Labels maps a key to its text; a key the file leaves out is absent.
	Labels map[string]string
}

var groups = []string{"admonition", "caption", "signifier", "reference", "title", "label", "signature"}

// Parse reads a language file, named name (it.yaml). It returns the pack and
// the problems; a file with an error gives no pack. A key that is missing is
// a warning, not an error.
func Parse(data []byte, name string) (*Pack, []Problem) {
	var ps []Problem
	fail := func(line int, format string, a ...any) {
		ps = append(ps, Problem{Line: line, Severity: Error, Message: fmt.Sprintf(format, a...)})
	}
	if len(data) > MaxFileBytes {
		fail(0, "the file is larger than %d bytes", MaxFileBytes)
		return nil, ps
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		fail(0, "the file is not valid yaml: %v", err)
		return nil, ps
	}
	if line, msg := checkLocaleYAML(&doc, 0); msg != "" {
		fail(line, "%s", msg)
		return nil, ps
	}
	if doc.Kind == 0 {
		fail(0, "the file is empty: it needs lang")
		return nil, ps
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		fail(root.Line, "the file must be a mapping of keys, starting with lang")
		return nil, ps
	}
	p := &Pack{Labels: map[string]string{}}
	var lang string
	var langLine int
	for i := 0; i < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		switch k.Value {
		case "lang":
			lang, langLine = scalar(v), k.Line
		case "name":
			p.Name = scalar(v)
		case "source":
			p.Source = scalar(v)
		case "aliases":
			for _, a := range v.Content {
				tag, err := NormalizeTag(a.Value)
				if err != nil {
					fail(a.Line, "aliases: %v", err)
					continue
				}
				p.Aliases = append(p.Aliases, tag)
			}
		default:
			if !isGroup(k.Value) {
				fail(k.Line, "%s is not a key of a language file: the keys are lang, name, source, aliases and %s", k.Value, strings.Join(groups, ", "))
				continue
			}
			if v.Kind != yaml.MappingNode {
				fail(k.Line, "%s must be a mapping of labels", k.Value)
				continue
			}
			for j := 0; j < len(v.Content); j += 2 {
				lk, lv := v.Content[j], v.Content[j+1]
				key := k.Value + "." + lk.Value
				switch text := strings.TrimSpace(lv.Value); {
				case !isKey(key):
					fail(lk.Line, "%s is not a label", key)
				case lv.Kind != yaml.ScalarNode:
					fail(lk.Line, "%s must be text", key)
				case text == "":
					fail(lk.Line, "%s is empty: leave the key out to use the label of the language it falls back to", key)
				case strings.ContainsAny(text, "\n\r"):
					fail(lk.Line, "%s has more than one line", key)
				default:
					p.Labels[key] = text
				}
			}
		}
	}
	want, err := NormalizeTag(strings.TrimSuffix(name, ".yaml"))
	switch {
	case err != nil:
		fail(0, "the file name %s is not a language tag", name)
	case lang == "":
		fail(0, "lang is missing: write lang: %s", want)
	default:
		got, err := NormalizeTag(lang)
		switch {
		case err != nil:
			fail(langLine, "lang is %q, which is not a language tag", lang)
		case got != want:
			fail(langLine, "lang is %s: the file is %s, so lang must be %s", got, name, want)
		}
		p.Tag = got
	}
	for _, pr := range ps {
		if pr.Severity == Error {
			return nil, ps
		}
	}
	for _, k := range keys {
		if _, ok := p.Labels[k.Key]; !ok {
			ps = append(ps, Problem{Severity: Warning, Message: fmt.Sprintf("%s is missing: the label is taken from the language this one falls back to, and last from en", k.Key)})
		}
	}
	return p, ps
}

func scalar(n *yaml.Node) string {
	if n.Kind != yaml.ScalarNode {
		return ""
	}
	return n.Value
}

func isGroup(s string) bool {
	for _, g := range groups {
		if g == s {
			return true
		}
	}
	return false
}

func isKey(key string) bool {
	_, ok := AttributeOf(key)
	return ok
}
