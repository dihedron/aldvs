package theme

import (
	"fmt"
	"io/fs"
	"net/mail"
	"regexp"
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
	// PDF is the section of the PDF renderer, kept as written.
	PDF *yaml.Node
	// Docx is the section of the Word renderer, kept as written.
	Docx *yaml.Node
}

// Font names the files of a font, in the fonts/ directory of the pack.
type Font struct {
	Regular, Bold, Italic, BoldItalic string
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
	case "pdf":
		if v.Kind != yaml.MappingNode {
			return at("the pdf section must be a mapping")
		}
		m.PDF = v
	case "docx":
		if v.Kind != yaml.MappingNode {
			return at("the docx section must be a mapping")
		}
		m.Docx = v
	default:
		return at("unknown key: the keys are name, version, description, author, maintainer, extends, fonts, colours, pdf and docx")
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
				default:
					return nil, fmt.Errorf("line %d: fonts.%s: %q is not a style: use regular, bold, italic or bold-italic", s.Line, k.Value, s.Value)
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
