package pdf

import (
	"fmt"
	"github.com/dihedron/aldvs/pkg/render"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// defaultName is the theme the built-in files define.
const defaultName = "default"

// oldKeys are the sections of the layout themes had before packs: they now
// live under pdf:.
var oldKeys = []string{"page", "base", "heading", "title", "code", "list", "admonition", "block", "image", "table", "caption", "footnote", "header", "footer", "title-page"}

// load reads a theme: a theme file (nil for none) laid over the default
// theme, which it extends unless it names another.
func load(data []byte) (*Theme, error) { return loadWith(data, "", nil) }

// loadWith reads the theme a request names: the packs it brings, the theme
// file laid over what it names.
func loadWith(data []byte, ref string, packs []render.ThemePack) (*Theme, error) {
	res, err := resolve(data, ref, packs)
	if err != nil {
		return nil, err
	}
	return fromResolved(res)
}

// resolve merges a theme file with the themes it extends.
func resolve(data []byte, ref string, packs []render.ThemePack) (*theme.Resolved, error) {
	cat := theme.NewCatalog(defaulttheme.Pack())
	root := theme.Ref{Name: defaultName}
	if ref != "" {
		r, err := theme.ParseRef(ref)
		if err != nil {
			return nil, err
		}
		root = r
	}
	for _, tp := range packs {
		fsys := make(fstest.MapFS, len(tp.Files))
		for n, b := range tp.Files {
			fsys[n] = &fstest.MapFile{Data: b}
		}
		p, err := theme.PackFromFS(fsys, tp.Path)
		if err != nil {
			return nil, err
		}
		cat.Use(p)
	}
	if data != nil {
		if err := rejectOldLayout(data); err != nil {
			return nil, err
		}
		m, err := theme.ParseLoose(data)
		if err != nil {
			return nil, err
		}
		if m.Name == defaultName {
			return nil, fmt.Errorf("the name %s is the built-in theme: give your theme a name of its own", defaultName)
		}
		// a theme file has no pack: its files, if it names any, are missing
		if err := m.LoadFiles(fstest.MapFS{}); err != nil {
			return nil, fmt.Errorf("the theme file names a style file, which only a pack can hold: %w", err)
		}
		cat.Use(&theme.Pack{Manifest: m, FS: fstest.MapFS{}, Path: "the theme file"})
		root = theme.Ref{Name: m.Name}
	}
	return cat.Resolve(root)
}

// rejectOldLayout tells a theme in the layout of before the packs where its
// keys went.
func rejectOldLayout(data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil // the manifest reader says what is wrong
	}
	m := doc.Content[0]
	for i := 0; i < len(m.Content); i += 2 {
		k, v := m.Content[i], m.Content[i+1]
		old := slices.Contains(oldKeys, k.Value)
		if k.Value == "fonts" && v.Kind == yaml.MappingNode {
			for j := 0; j < len(v.Content); j += 2 {
				old = old || slices.Contains([]string{"serif", "sans", "mono"}, v.Content[j].Value)
			}
		}
		if old {
			return fmt.Errorf("line %d: %s is a key of the old layout of themes: the PDF settings go under pdf: now, and fonts are named (see .specs/aldvs-themes.md)", k.Line, k.Value)
		}
	}
	return nil
}

// fromResolved reads the pdf section of a resolved theme.
func fromResolved(res *theme.Resolved) (*Theme, error) {
	tree, err := relocate(res.PDF)
	if err != nil {
		return nil, err
	}
	cascade(tree)
	if err := name(tree, res); err != nil {
		return nil, err
	}
	t := &Theme{Resolved: res}
	if err := checkKnown(tree, reflect.TypeOf(*t), ""); err != nil {
		return nil, err
	}
	if err := tree.Decode(t); err != nil {
		return nil, err
	}
	// a list of levels replaces the whole list in a theme that has one: keep
	// the default entries a short list does not reach
	for i := len(t.Heading.Levels); i < len(defaultLevels()); i++ {
		t.Heading.Levels = append(t.Heading.Levels, defaultLevels()[i])
	}
	return t, t.validate()
}

// defaultLevels are the headings of the default theme.
var defaultLevels = sync.OnceValue(func() []Level {
	tree, err := relocate(defaulttheme.Pack().Manifest.PDF)
	var levels []Level
	if err == nil {
		if h := (mapping{tree}).get("heading"); h != nil {
			if n := (mapping{h}).get("levels"); n != nil {
				err = n.Decode(&levels)
			}
		}
	}
	if err != nil {
		panic("the default theme is broken: " + err.Error())
	}
	return levels
})

// ---- layout: the pdf tree to the sections the renderer reads ----

// blockGroups are the elements that live inside pdf.block, and the section
// each is read as.
var blockGroups = map[string]string{
	"heading": "heading", "code": "code", "list": "list", "admonition": "admonition",
	"example": "example", "sidebar": "sidebar", "quote": "quote", "table": "table", "image": "image", "drop-cap": "drop-cap",
}

// blockLeaves are the values pdf.block holds for all the blocks.
var blockLeaves = []string{"padding", "radius", "border-color", "border-width", "border-style"}

var kinds = []string{"note", "tip", "important", "warning", "caution"}

type mapping struct{ n *yaml.Node }

func newMap(from *yaml.Node) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Line: from.Line, Column: from.Column}
}

func (m mapping) get(key string) *yaml.Node {
	if i := indexKey(m.n, key); i >= 0 {
		return m.n.Content[i+1]
	}
	return nil
}

func indexKey(n *yaml.Node, key string) int {
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func (m mapping) set(k *yaml.Node, v *yaml.Node) {
	if i := indexKey(m.n, k.Value); i >= 0 {
		m.n.Content[i+1] = v
		return
	}
	m.n.Content = append(m.n.Content, k, v)
}

// section returns the mapping of a section, made if it is not there.
func (m mapping) section(key string, from *yaml.Node) mapping {
	if v := m.get(key); v != nil {
		return mapping{v}
	}
	v := newMap(from)
	m.set(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key, Line: from.Line}, v)
	return mapping{v}
}

// relocate returns the pdf tree in the shape of Theme: the spellings
// colour and color are one, pdf.text is base, the elements of pdf.block are
// sections of their own, and the colour of an admonition kind is the kind.
func relocate(pdf *yaml.Node) (*yaml.Node, error) {
	src, err := spelled(pdf, "pdf")
	if err != nil {
		return nil, err
	}
	out := mapping{newMap(src)}
	for i := 0; i < len(src.Content); i += 2 {
		k, v := src.Content[i], src.Content[i+1]
		switch k.Value {
		case "page", "title", "footnote", "header", "footer", "title-page", "watermark", "roles":
			out.set(k, v)
		case "text":
			out.set(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "base", Line: k.Line}, v)
		case "block":
			if err := relocateBlock(out, v); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("line %d: pdf.%s is not a section of a pdf theme: the sections are page, text, title, block, footnote, header, footer, title-page, watermark and roles", k.Line, k.Value)
		}
	}
	for _, sec := range []string{"page", "base", "title", "footnote", "header", "footer", "title-page", "watermark"} {
		if v := out.get(sec); v != nil && v.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("line %d: pdf.%s must be a mapping of keys", v.Line, strings.Replace(sec, "base", "text", 1))
		}
	}
	return out.n, nil
}

func relocateBlock(out mapping, block *yaml.Node) error {
	if block.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: pdf.block must be a mapping of keys", block.Line)
	}
	for i := 0; i < len(block.Content); i += 2 {
		k, v := block.Content[i], block.Content[i+1]
		if sec, ok := blockGroups[k.Value]; ok {
			if v.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: pdf.block.%s must be a mapping of keys", v.Line, k.Value)
			}
			if err := relocateElement(out, k, sec, v); err != nil {
				return err
			}
			continue
		}
		if !slices.Contains(blockLeaves, k.Value) {
			return fmt.Errorf("line %d: pdf.block.%s is not an element of a block: the elements are %s", k.Line, k.Value, strings.Join(sortedKeys(blockGroups), ", "))
		}
		out.section("block", block).set(k, v)
	}
	return nil
}

// relocateElement puts one element of pdf.block in its section; the
// elements with parts of their own give those parts to other sections.
func relocateElement(out mapping, k *yaml.Node, sec string, v *yaml.Node) error {
	dst := out.section(sec, v)
	for j := 0; j < len(v.Content); j += 2 {
		ik, iv := v.Content[j], v.Content[j+1]
		switch {
		case sec == "image" && ik.Value == "caption":
			if iv.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: pdf.block.image.caption must be a mapping of keys", iv.Line)
			}
			for c := 0; c < len(iv.Content); c += 2 {
				out.section("caption", iv).set(iv.Content[c], iv.Content[c+1])
			}
		case sec == "admonition" && ik.Value == "label":
			if iv.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: pdf.block.admonition.label must be a mapping of keys", iv.Line)
			}
			for c := 0; c < len(iv.Content); c += 2 {
				lk, lv := iv.Content[c], iv.Content[c+1]
				if lk.Value != "text-transform" {
					return fmt.Errorf("line %d: pdf.block.admonition.label.%s is not a key of a label: the key is text-transform", lk.Line, lk.Value)
				}
				dst.set(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "label-transform", Line: lk.Line}, lv)
			}
		case sec == "admonition" && ik.Value == "kinds":
			if iv.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: pdf.block.admonition.kinds must be a mapping of kinds", iv.Line)
			}
			for c := 0; c < len(iv.Content); c += 2 {
				kind, spec := iv.Content[c], iv.Content[c+1]
				if !slices.Contains(kinds, kind.Value) {
					return fmt.Errorf("line %d: pdf.block.admonition.kinds.%s is not a kind of admonition: the kinds are %s", kind.Line, kind.Value, strings.Join(kinds, ", "))
				}
				col := mapping{spec}.get("color")
				if spec.Kind != yaml.MappingNode || col == nil || len(spec.Content) != 2 {
					return fmt.Errorf("line %d: pdf.block.admonition.kinds.%s takes a colour: write {colour: name}", kind.Line, kind.Value)
				}
				dst.set(kind, col)
			}
		case sec == "quote" && (ik.Value == "bar-color" || ik.Value == "bar-width"):
			name := "quote-" + ik.Value // quote-bar-color is read as quote-bar
			if ik.Value == "bar-color" {
				name = "quote-bar"
			}
			out.section("block", v).set(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name, Line: ik.Line}, iv)
		default:
			dst.set(ik, iv)
			if sec == "sidebar" && ik.Value == "background" {
				out.section("block", v).set(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "sidebar-background", Line: ik.Line}, iv)
			}
		}
	}
	return nil
}

// sortedKeys returns the keys of a map in order.
func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// spelled returns a copy of the tree with every key written color, whichever
// spelling the theme used. Both spellings in one mapping are an error.
func spelled(n *yaml.Node, path string) (*yaml.Node, error) {
	cp := *n
	cp.Content = nil
	switch n.Kind {
	case yaml.MappingNode:
		seen := map[string]string{}
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			norm := strings.ReplaceAll(k.Value, "colour", "color")
			if was, dup := seen[norm]; dup && was != k.Value {
				return nil, fmt.Errorf("line %d: %s.%s and %s.%s are both given: use one spelling", k.Line, path, was, path, k.Value)
			}
			seen[norm] = k.Value
			nk := *k
			nk.Value = norm
			nv, err := spelled(v, path+"."+norm)
			if err != nil {
				return nil, err
			}
			cp.Content = append(cp.Content, &nk, nv)
		}
	case yaml.SequenceNode:
		for i, v := range n.Content {
			nv, err := spelled(v, fmt.Sprintf("%s[%d]", path, i))
			if err != nil {
				return nil, err
			}
			cp.Content = append(cp.Content, nv)
		}
	default:
		cp.Content = n.Content
	}
	return &cp, nil
}

// cascade gives an element the font and colour of the element that contains
// it when it sets none.
func cascade(tree *yaml.Node) {
	root := mapping{tree}
	base := root.get("base")
	if base == nil {
		return
	}
	b := mapping{base}
	for _, c := range []struct {
		section string
		keys    []string
	}{
		{"heading", []string{"font", "color"}}, {"title", []string{"font", "color"}},
		{"code", []string{"font", "color"}}, {"header", []string{"font", "color"}},
		{"footer", []string{"font", "color"}}, {"caption", []string{"color"}},
	} {
		el := root.section(c.section, base)
		for _, key := range c.keys {
			if el.get(key) == nil {
				if v := b.get(key); v != nil {
					el.set(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key, Line: v.Line}, v)
				}
			}
		}
	}
}

// ---- names: colours and fonts by name ----

// colourKeys are the keys whose value is a colour.
var colourKeys = []string{
	"color", "background", "border-color", "bar-color", "header-background", "header-color",
	"stripe-background", "sidebar-background", "quote-bar",
	"note", "tip", "important", "warning", "caution",
}

// name replaces the names of colours by their value and checks the names of
// fonts. It changes the tree, which relocate made.
func name(n *yaml.Node, res *theme.Resolved) error {
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if v.Kind == yaml.ScalarNode {
				switch {
				case slices.Contains(colourKeys, k.Value) && !strings.HasPrefix(v.Value, "#"):
					hex, ok := res.Colours[v.Value]
					if !ok {
						return fmt.Errorf("line %d, column %d: %q is not a colour: write \"#rrggbb\" or the name of one of the colours of the theme (%s)", v.Line, v.Column, v.Value, strings.Join(sortedKeys(res.Colours), ", "))
					}
					nv := *v
					nv.Value = hex
					n.Content[i+1] = &nv
				case k.Value == "font" && v.Value != "":
					if _, ok := res.Fonts[v.Value]; !ok {
						return fmt.Errorf("line %d, column %d: %q is not a font of the theme: the fonts are %s", v.Line, v.Column, v.Value, strings.Join(sortedKeys(res.Fonts), ", "))
					}
				}
				continue
			}
			if err := name(v, res); err != nil {
				return err
			}
		}
	case yaml.SequenceNode:
		for _, v := range n.Content {
			if err := name(v, res); err != nil {
				return err
			}
		}
	}
	return nil
}

// ---- unknown keys ----

var yamlNode = reflect.TypeOf(yaml.Node{})

// checkKnown fails on a key that the type does not have: yaml.Node.Decode
// ignores them, and a typo in a theme must not pass.
func checkKnown(n *yaml.Node, t reflect.Type, path string) error {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
		if n.Kind == yaml.SequenceNode {
			for _, e := range n.Content {
				if err := checkKnown(e, t, path); err != nil {
					return err
				}
			}
			return nil
		}
	}
	if t.Kind() == reflect.Map && n.Kind == yaml.MappingNode { // roles: a name, then a struct
		for i := 0; i < len(n.Content); i += 2 {
			if err := checkKnown(n.Content[i+1], t.Elem(), path+"."+n.Content[i].Value); err != nil {
				return err
			}
		}
		return nil
	}
	if t.Kind() != reflect.Struct || t == yamlNode || n.Kind != yaml.MappingNode {
		return nil
	}
	fields := map[string]reflect.Type{}
	collect(t, fields)
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		ft, ok := fields[k.Value]
		where := strings.TrimPrefix(path+"."+k.Value, ".")
		if !ok {
			return fmt.Errorf("line %d, column %d: %s is not a key of a theme here: the keys are %s", k.Line, k.Column, where, strings.Join(sortedKeys(fields), ", "))
		}
		if err := checkKnown(v, ft, where); err != nil {
			return err
		}
	}
	return nil
}

func collect(t reflect.Type, into map[string]reflect.Type) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		if opts == "inline" {
			collect(f.Type, into)
			continue
		}
		if tag == "-" || !f.IsExported() {
			continue
		}
		if tag == "" {
			tag = strings.ToLower(f.Name) // the yaml default
		}
		into[tag] = f.Type
	}
}

// defaultThemeFile is the default theme as a file to copy: a theme of its
// own, named custom, that extends the default one and sets everything the
// default sets, so that it renders the same. The fonts stay out: a theme
// file has no fonts directory, and the default theme names its own.
func defaultThemeFile() []byte {
	y := string(defaulttheme.YAML)
	if i, j := strings.Index(y, "\nfonts:"), strings.Index(y, "\ncolours:"); i >= 0 && j > i {
		y = y[:i] + y[j:]
	}
	y = strings.Replace(y, "name: default\ndescription: The built-in theme of aldvs.\n", "name: custom\ndescription: My theme.\nextends: default\n", 1)
	// a theme file has no pack: the pdf style goes inline
	y = strings.Replace(y, "pdf: pdf.yaml\n", "pdf:\n"+indent(string(defaulttheme.PDFYAML)), 1)
	return []byte(y)
}

// indent shifts every line of a block two spaces to the right.
func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}
