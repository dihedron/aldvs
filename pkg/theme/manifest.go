package theme

import (
	"fmt"
	"io"
	"io/fs"
	"net/mail"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Manifest is theme.yaml, the file at the root of a pack.
type Manifest struct {
	Name        string
	Version     Version // 0.0.0 when the file gives none
	Description string
	Author      string // "Name <address>"
	Maintainer  string // "Name <address>"
	// Extends is the parent theme. It is the zero Ref only for the theme
	// "default", which has no parent; any other theme that names none extends
	// "default".
	Extends Ref
	Fonts   map[string]Font
	// Colours are the named colours: "#rrggbb", or the name of another
	// colour of the same theme or of a theme it extends.
	Colours map[string]string
	// PDF is the section of the PDF renderer, kept as written: given inline
	// in theme.yaml, or read from the file Files names (LoadFiles).
	PDF *yaml.Node
	// Docx is the section of the Word renderer, kept as written, as PDF.
	Docx *yaml.Node
	// Files names, for a renderer, the file of the pack that holds its style:
	// pdf: pdf.yaml, docx: style.dotx, html: style.css. A renderer whose key
	// is a mapping has its settings inline and no file.
	Files map[string]string
}

// styleExts are the kinds of file each renderer takes as its style.
var styleExts = map[string][]string{
	"pdf":  {".yaml", ".yml"},
	"docx": {".yaml", ".yml", ".dotx"},
	"html": {".css"},
}

// Font names the files of a font, in the fonts/ directory of the pack.
type Font struct {
	Regular, Bold, Italic, BoldItalic string
	// Family is the CSS font-family of the font in HTML output, which does not
	// carry the files; empty: the system fonts.
	Family string
}

var nameRx = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Ref names a theme, and optionally one of its versions.
type Ref struct {
	Name    string
	Version *Version // nil: the highest release
}

// ParseRef reads "name" or "name@1.0.3".
func ParseRef(s string) (Ref, error) {
	name, ver, hasVer := strings.Cut(s, "@")
	if !nameRx.MatchString(name) {
		return Ref{}, fmt.Errorf("%q is not a theme: write a name of lower case letters, digits and -, like enterprise or enterprise@1.0.3", s)
	}
	r := Ref{Name: name}
	if hasVer {
		v, err := ParseVersion(ver)
		if err != nil {
			return Ref{}, fmt.Errorf("%q: %w", s, err)
		}
		r.Version = &v
	}
	return r, nil
}

// String is the reference as ParseRef reads it.
func (r Ref) String() string {
	if r.Version == nil {
		return r.Name
	}
	return r.Name + "@" + r.Version.String()
}

// FileName is the name a pack of this manifest has in a theme directory.
func (m *Manifest) FileName() string {
	return m.Name + "-" + m.Version.String() + ".zip"
}

// Key is the name and version of the theme, "name@1.0.3".
func (m *Manifest) Key() string { return m.Name + "@" + m.Version.String() }

// LooseName is the name of a theme file that gives none.
const LooseName = "custom"

// ParseManifest reads and checks a manifest.
func ParseManifest(data []byte) (*Manifest, error) { return parseManifest(data, false) }

// ParseLoose reads a theme file that is not part of a pack, a bare theme.yaml
// given by path: it may leave out the name, which is then LooseName.
func ParseLoose(data []byte) (*Manifest, error) { return parseManifest(data, true) }

func parseManifest(data []byte, loose bool) (*Manifest, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("theme.yaml is not valid yaml: %w", err)
	}
	if err := checkYAMLTree(&doc, 0); err != nil {
		return nil, fmt.Errorf("theme.yaml: %w", err)
	}
	if doc.Kind == 0 {
		if loose {
			return &Manifest{Name: LooseName, Extends: Ref{Name: "default"}}, nil
		}
		return nil, fmt.Errorf("theme.yaml is empty: it needs at least a name")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: theme.yaml must be a mapping of keys, starting with name", root.Line)
	}
	m := &Manifest{}
	var haveName, haveColours bool
	for i := 0; i < len(root.Content); i += 2 {
		k, v := root.Content[i], root.Content[i+1]
		if err := m.set(k, v, &haveName, &haveColours); err != nil {
			return nil, err
		}
	}
	if !haveName && loose {
		m.Name, haveName = LooseName, true
	}
	if !haveName {
		return nil, fmt.Errorf("theme.yaml has no name: write name: followed by lower case letters, digits and -")
	}
	if m.Extends == (Ref{}) && m.Name != "default" {
		m.Extends = Ref{Name: "default"}
	}
	return m, nil
}

func (m *Manifest) set(k, v *yaml.Node, haveName, haveColours *bool) error {
	at := func(format string, a ...any) error {
		return fmt.Errorf("line %d: %s: "+format, append([]any{k.Line, k.Value}, a...)...)
	}
	scalar := func() (string, error) {
		if v.Kind != yaml.ScalarNode {
			return "", at("write a single value")
		}
		return v.Value, nil
	}
	var err error
	switch k.Value {
	case "name":
		var s string
		if s, err = scalar(); err == nil && !nameRx.MatchString(s) {
			err = at("%q is not a name: use lower case letters, digits and -, starting with a letter", s)
		}
		m.Name, *haveName = s, err == nil
	case "version":
		var s string
		if s, err = scalar(); err == nil {
			if m.Version, err = ParseVersion(s); err != nil {
				err = at("%v", err)
			}
		}
	case "description":
		m.Description, err = scalar()
	case "author", "maintainer":
		var s string
		if s, err = scalar(); err == nil {
			if a, perr := mail.ParseAddress(s); perr != nil || a.Name == "" {
				err = at("%q is not a person: write Name <address>", s)
			} else if k.Value == "author" {
				m.Author = s
			} else {
				m.Maintainer = s
			}
		}
	case "extends":
		var s string
		if s, err = scalar(); err == nil {
			if m.Extends, err = ParseRef(s); err != nil {
				err = at("%v", err)
			}
		}
	case "fonts":
		m.Fonts, err = parseFonts(v)
	case "colours", "colors":
		if *haveColours {
			return at("colours and colors are both given: use one of them")
		}
		*haveColours = true
		m.Colours, err = parseColours(v)
	case "pdf", "docx", "html":
		switch {
		case v.Kind == yaml.ScalarNode:
			if err = m.styleFile(k.Value, v.Value); err != nil {
				err = at("%v", err)
			}
		case v.Kind == yaml.MappingNode && k.Value == "pdf":
			m.PDF = v
		case v.Kind == yaml.MappingNode && k.Value == "docx":
			m.Docx = v
		default:
			err = at("write the name of a file of the pack%s", map[bool]string{true: ", or the settings as a mapping"}[k.Value != "html"])
		}
	default:
		return at("unknown key: the keys are name, version, description, author, maintainer, extends, fonts, colours, pdf, docx and html")
	}
	return err
}

func parseFonts(n *yaml.Node) (map[string]Font, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: fonts must be a mapping of names to files", n.Line)
	}
	fonts := map[string]Font{}
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !nameRx.MatchString(k.Value) {
			return nil, fmt.Errorf("line %d: fonts: %q is not a font name: use lower case letters, digits and -", k.Line, k.Value)
		}
		var f Font
		switch v.Kind {
		case yaml.ScalarNode:
			f.Regular = v.Value
		case yaml.MappingNode:
			for j := 0; j < len(v.Content); j += 2 {
				s, val := v.Content[j], v.Content[j+1]
				var dst *string
				switch s.Value {
				case "regular":
					dst = &f.Regular
				case "bold":
					dst = &f.Bold
				case "italic":
					dst = &f.Italic
				case "bold-italic":
					dst = &f.BoldItalic
				case "family":
					dst = &f.Family
				default:
					return nil, fmt.Errorf("line %d: fonts.%s: %q is not a style: use regular, bold, italic, bold-italic or family", s.Line, k.Value, s.Value)
				}
				*dst = val.Value
			}
			if f.Regular == "" {
				return nil, fmt.Errorf("line %d: fonts.%s: a font needs a regular file", k.Line, k.Value)
			}
		default:
			return nil, fmt.Errorf("line %d: fonts.%s: write a file name, or regular, bold, italic and bold-italic", k.Line, k.Value)
		}
		for _, file := range []string{f.Regular, f.Bold, f.Italic, f.BoldItalic} {
			if file != "" && (!fs.ValidPath(file) || strings.Contains(file, `\`)) {
				return nil, fmt.Errorf("line %d: fonts.%s: %q is not a file of the fonts directory: write a plain file name", k.Line, k.Value, file)
			}
		}
		fonts[k.Value] = f
	}
	return fonts, nil
}

var hexRx = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func parseColours(n *yaml.Node) (map[string]string, error) {
	if n.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: colours must be a mapping of names to colours", n.Line)
	}
	colours := map[string]string{}
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if !nameRx.MatchString(k.Value) {
			return nil, fmt.Errorf("line %d: colours: %q is not a colour name: use lower case letters, digits and -", k.Line, k.Value)
		}
		if v.Kind != yaml.ScalarNode || !hexRx.MatchString(v.Value) && !nameRx.MatchString(v.Value) {
			return nil, fmt.Errorf("line %d: colours.%s: %q is not a colour: write \"#rrggbb\" or the name of another colour", v.Line, k.Value, v.Value)
		}
		colours[k.Value] = strings.ToLower(v.Value)
	}
	return colours, nil
}

// styleFile records the file that holds the style of a renderer.
func (m *Manifest) styleFile(renderer, file string) error {
	if !fs.ValidPath(file) || file == "." || strings.HasPrefix(file, "fonts/") || strings.HasPrefix(file, "images/") || file == ManifestName {
		return fmt.Errorf("%q is not a file of the pack: write a plain name like %s", file, "style"+styleExts[renderer][0])
	}
	if !slices.Contains(styleExts[renderer], strings.ToLower(path.Ext(file))) {
		return fmt.Errorf("%q is not a style for %s: it takes %s", file, renderer, strings.Join(styleExts[renderer], ", "))
	}
	if m.Files == nil {
		m.Files = map[string]string{}
	}
	m.Files[renderer] = file
	return nil
}

// LoadFiles reads the style files the manifest names from the pack's file
// system: the yaml ones become the pdf and docx sections, as if they were
// written inline. Every file named must be there. The others (a stylesheet, a
// template) are read by the renderer that uses them, through Resolved.
func (m *Manifest) LoadFiles(fsys fs.FS) error {
	for _, r := range []string{"pdf", "docx", "html"} {
		file, ok := m.Files[r]
		if !ok {
			continue
		}
		isYAML := false
		if ext := strings.ToLower(path.Ext(file)); ext == ".yaml" || ext == ".yml" {
			isYAML = true
		}
		limit := int64(maxStyleBytes)
		if isYAML {
			limit = maxYAMLStyleBytes
		}
		b, err := readLimitedCap(fsys, file, limit)
		if err != nil {
			return fmt.Errorf("%s: %s: %w", r, file, err)
		}
		if !isYAML {
			continue
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(b, &doc); err != nil {
			return fmt.Errorf("%s is not valid yaml: %w", file, err)
		}
		if err := checkYAMLTree(&doc, 0); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		if doc.Kind != 0 {
			if node = doc.Content[0]; node.Kind != yaml.MappingNode {
				return fmt.Errorf("line %d: %s must be a mapping of keys", node.Line, file)
			}
		}
		if r == "pdf" {
			m.PDF = node
		} else {
			m.Docx = node
		}
	}
	return nil
}

// maxStyleBytes is the most a style file of a pack may hold; YAML style files
// use the tighter maxYAMLStyleBytes limit.
const (
	maxStyleBytes     = 32 << 20
	maxYAMLStyleBytes = 1 << 20
	maxYAMLDepth      = 32
)

// checkYAMLTree rejects YAML alias nodes (which bypass AST validation and can
// expand exponentially during Decode) and excessive nesting depth.
func checkYAMLTree(n *yaml.Node, depth int) error {
	if n == nil {
		return nil
	}
	if depth > maxYAMLDepth {
		return fmt.Errorf("line %d: yaml nesting is deeper than %d levels", n.Line, maxYAMLDepth)
	}
	if n.Kind == yaml.AliasNode {
		return fmt.Errorf("line %d: yaml aliases are not allowed in themes", n.Line)
	}
	for _, c := range n.Content {
		if err := checkYAMLTree(c, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func readLimited(fsys fs.FS, file string) ([]byte, error) {
	return readLimitedCap(fsys, file, maxStyleBytes)
}

func readLimitedCap(fsys fs.FS, file string, limit int64) ([]byte, error) {
	f, err := fsys.Open(file)
	if err != nil {
		return nil, fmt.Errorf("it is not in the pack")
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("it is larger than %d bytes", limit)
	}
	return b, nil
}
