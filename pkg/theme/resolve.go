package theme

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// MaxChain is the most themes one theme may extend, itself included.
const MaxChain = 16

const maxChain = MaxChain

// FontRef is a named font and the pack that holds its files.
type FontRef struct {
	Font Font
	Pack *Pack
}

// Resolved is a theme with everything it extends merged in.
type Resolved struct {
	// Chain is the themes from the root parent to the theme asked for.
	Chain []*Pack
	// Fonts maps a font name to the last definition in the chain.
	Fonts map[string]FontRef
	// Colours maps a colour name to "#rrggbb".
	Colours map[string]string
	// PDF is the merged section of the PDF renderer; never nil.
	PDF *yaml.Node
	// Docx is the merged section of the Word renderer; never nil.
	Docx *yaml.Node
	// CSS is the stylesheets of the themes of the chain, the parent's first,
	// as one file: a later rule wins, as in the cascade. Nil when none of
	// them has one.
	CSS []byte
	// Template is the Word template (.dotx) of the last theme of the chain
	// that has one: a template is not merged. Nil when none has.
	Template []byte
}

// Resolve loads the theme a reference names and the themes it extends, up to
// the root, and merges them: a child wins over its parent, key by key. Maps
// merge deep; a list or a value of the child replaces the parent's.
func (c *Catalog) Resolve(r Ref) (*Resolved, error) {
	var path []*Pack
	var keys []string
	var from string // the child, for messages
	for {
		p, err := c.Find(r)
		if err != nil {
			if from != "" {
				return nil, fmt.Errorf("theme %q extends %q: %w", from, r, err)
			}
			return nil, err
		}
		key := p.Manifest.Key()
		if slices.Contains(keys, key) {
			return nil, fmt.Errorf("theme cycle: %s", strings.Join(append(keys, key), " -> "))
		}
		if len(path) == maxChain {
			return nil, fmt.Errorf("theme %s extends more than %d themes", keys[0], maxChain)
		}
		path, keys = append(path, p), append(keys, key)
		if p.Manifest.Extends == (Ref{}) {
			break
		}
		r, from = p.Manifest.Extends, key
	}
	slices.Reverse(path)
	return merge(path)
}

// MergeChain merges an ordered chain of packs from root parent to child into
// a Resolved theme. Callers resolving packs outside a local Catalog (such as a
// remote theme index) use MergeChain after building the inheritance chain.
func MergeChain(chain []*Pack) (*Resolved, error) {
	if len(chain) == 0 {
		return nil, fmt.Errorf("empty theme chain")
	}
	return merge(chain)
}

func merge(chain []*Pack) (*Resolved, error) {
	res := &Resolved{Chain: chain, Fonts: map[string]FontRef{}}
	raw := map[string]string{}
	for _, p := range chain {
		for k, f := range p.Manifest.Fonts {
			res.Fonts[k] = FontRef{Font: f, Pack: p}
		}
		for k, v := range p.Manifest.Colours {
			raw[k] = v
		}
		if p.Manifest.PDF != nil {
			res.PDF = mergeNode(res.PDF, p.Manifest.PDF)
		}
		if p.Manifest.Docx != nil {
			res.Docx = mergeNode(res.Docx, p.Manifest.Docx)
		}
	}
	for _, p := range chain {
		if f, ok := p.Manifest.Files["html"]; ok {
			b, err := readLimited(p.FS, f)
			if err != nil {
				return nil, fmt.Errorf("theme %s: html: %s: %w", p.Manifest.Key(), f, err)
			}
			res.CSS = append(append(res.CSS, "/* "+p.Manifest.Key()+" */\n"...), append(b, '\n')...)
		}
		if f, ok := p.Manifest.Files["docx"]; ok && strings.EqualFold(path.Ext(f), ".dotx") {
			b, err := readLimited(p.FS, f)
			if err != nil {
				return nil, fmt.Errorf("theme %s: docx: %s: %w", p.Manifest.Key(), f, err)
			}
			res.Template = b
		}
	}
	if res.PDF == nil {
		res.PDF = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	if res.Docx == nil {
		res.Docx = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	var err error
	if res.Colours, err = resolveColours(raw); err != nil {
		return nil, fmt.Errorf("theme %s: %w", chain[len(chain)-1].Manifest.Key(), err)
	}
	return res, nil
}

// resolveColours follows the names of colours that are other colours.
func resolveColours(raw map[string]string) (map[string]string, error) {
	out := make(map[string]string, len(raw))
	names := make([]string, 0, len(raw))
	for k := range raw {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v, seen := raw[k], []string{k}
		for !hexRx.MatchString(v) {
			next, ok := raw[v]
			if !ok {
				return nil, fmt.Errorf("colour %s is %q: there is no such colour", k, v)
			}
			if slices.Contains(seen, v) {
				return nil, fmt.Errorf("colour %s refers to itself: %s", k, strings.Join(append(seen, v), " -> "))
			}
			seen, v = append(seen, v), next
		}
		out[k] = v
	}
	return out, nil
}

// mergeNode returns over laid on base. Mappings merge by key; anything else
// in over replaces what is in base. Neither argument is changed.
func mergeNode(base, over *yaml.Node) *yaml.Node {
	if base == nil || base.Kind != yaml.MappingNode || over.Kind != yaml.MappingNode {
		return over
	}
	out := &yaml.Node{Kind: yaml.MappingNode, Tag: base.Tag, Line: base.Line, Column: base.Column}
	out.Content = append(out.Content, base.Content...)
	for i := 0; i < len(over.Content); i += 2 {
		k, v := over.Content[i], over.Content[i+1]
		if j := indexKey(out, k.Value); j >= 0 {
			out.Content[j+1] = mergeNode(out.Content[j+1], v)
		} else {
			out.Content = append(out.Content, k, v)
		}
	}
	return out
}

func indexKey(m *yaml.Node, key string) int {
	for i := 0; i < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// FontStyle picks a file of a font.
type FontStyle int

// The styles of a font.
const (
	StyleRegular FontStyle = iota
	StyleBold
	StyleItalic
	StyleBoldItalic
)

func (s FontStyle) String() string {
	return [...]string{"regular", "bold", "italic", "bold-italic"}[s]
}

// Has reports whether the font names a file for the style.
func (f Font) Has(s FontStyle) bool { return f.file(s) != "" }

func (f Font) file(s FontStyle) string {
	return [...]string{f.Regular, f.Bold, f.Italic, f.BoldItalic}[s]
}

// FontWarning says that a font has no file for a style, and that the regular
// file was used. ReadFont returns it with the regular file's bytes.
type FontWarning struct {
	Theme, Font string
	Style       FontStyle
}

func (w *FontWarning) Error() string {
	return fmt.Sprintf("theme %s: font %s has no %s file: the regular file is used", w.Theme, w.Font, w.Style)
}

func fontPath(file string) string { return "fonts/" + file }

// ReadFont returns the file of a named font. When the font has no file for
// the style it returns the regular file and a *FontWarning.
func (r *Resolved) ReadFont(name string, style FontStyle) ([]byte, error) {
	ref, ok := r.Fonts[name]
	if !ok {
		return nil, fmt.Errorf("there is no font %q in the theme", name)
	}
	file, warn := ref.Font.file(style), error(nil)
	if file == "" {
		file = ref.Font.Regular
		warn = &FontWarning{Theme: ref.Pack.Manifest.Key(), Font: name, Style: style}
	}
	b, err := readBounded(ref.Pack.FS, fontPath(file), maxPackBytes)
	if err != nil {
		return nil, fmt.Errorf("theme %s: font %s: %s is not in the pack", ref.Pack.Manifest.Key(), name, fontPath(file))
	}
	return b, warn
}

// MissingFonts lists the font files the theme names that are not in their
// packs, one error for each.
func (r *Resolved) MissingFonts() []error {
	names := make([]string, 0, len(r.Fonts))
	for n := range r.Fonts {
		names = append(names, n)
	}
	sort.Strings(names)
	var errs []error
	for _, n := range names {
		ref := r.Fonts[n]
		for s := StyleRegular; s <= StyleBoldItalic; s++ {
			file := ref.Font.file(s)
			if file == "" {
				continue
			}
			if _, err := fs.Stat(ref.Pack.FS, fontPath(file)); err != nil {
				errs = append(errs, fmt.Errorf("theme %s: font %s: %s is not in the pack", ref.Pack.Manifest.Key(), n, fontPath(file)))
			}
		}
	}
	return errs
}
