package theme

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // image formats a theme may hold
	_ "image/jpeg" // image formats a theme may hold
	_ "image/png"  // image formats a theme may hold
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/aldvs/pkg/svgreader"
	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

// Problem is something wrong in a pack.
type Problem struct {
	Error   bool // false for a warning
	Message string
}

func (p Problem) String() string {
	if p.Error {
		return "error: " + p.Message
	}
	return "warning: " + p.Message
}

var imageMacro = regexp.MustCompile(`image:([^\s\[]+)\[`)

// Check checks a pack in depth: the name of its file, the themes it extends
// (found in the catalogue, without a cycle), every font file it names (in
// fonts/, and a font), every file of images/ (a picture), and every picture
// the theme refers to (in images/ of the pack or of one it extends). The pack
// need not be in the catalogue.
func (c *Catalog) Check(p *Pack) []Problem {
	var out []Problem
	fail := func(f string, a ...any) { out = append(out, Problem{true, fmt.Sprintf(f, a...)}) }
	warn := func(f string, a ...any) { out = append(out, Problem{false, fmt.Sprintf(f, a...)}) }
	m := p.Manifest
	if !strings.HasPrefix(p.Path, "http://") && !strings.HasPrefix(p.Path, "https://") && filepath.Ext(p.Path) == ".zip" {
		if want := m.FileName(); filepath.Base(p.Path) != want {
			fail("the file is %s, but the manifest says %s", filepath.Base(p.Path), want)
		}
	}
	// the chain: parents found, no cycle, colours resolve
	probe := &Catalog{builtin: c.builtin, dir: c.dir, used: append([]*Pack{p}, c.used...)}
	v := m.Version
	res, err := probe.Resolve(Ref{Name: m.Name, Version: &v})
	if err != nil {
		fail("%v", err)
	}
	// fonts
	names := make([]string, 0, len(m.Fonts))
	for n := range m.Fonts {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f := m.Fonts[n]
		if f.Regular == "" {
			fail("font %s has no regular file", n)
		}
		for s := StyleRegular; s <= StyleBoldItalic; s++ {
			file := f.file(s)
			if file == "" {
				if s != StyleRegular {
					warn("font %s has no %s file: the regular file is used", n, s)
				}
				continue
			}
			b, err := readBounded(p.FS, fontPath(file), maxPackBytes)
			if err != nil {
				fail("font %s: %s is not in the pack", n, fontPath(file))
				continue
			}
			if _, err := ot.ParseFont(b, 0); err != nil {
				fail("font %s: %s is not a font: %v", n, fontPath(file), err)
			}
		}
	}
	// pictures
	have := map[string]bool{}
	_ = fs.WalkDir(p.FS, "images", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		have[strings.TrimPrefix(name, "images/")] = true
		b, err := readBounded(p.FS, name, maxPackBytes)
		if err == nil {
			err = decode(name, b)
		}
		if err != nil {
			fail("%s is not a picture: %v", name, err)
		}
		return nil
	})
	for _, ref := range imageRefs(m.PDF) {
		if have[ref] {
			continue
		}
		found := false
		joined := path.Join("images", ref)
		if res != nil && strings.HasPrefix(joined, "images/") {
			for _, q := range res.Chain {
				if _, err := fs.Stat(q.FS, joined); err == nil {
					found = true
				}
			}
		}
		if !found {
			fail("the theme uses the picture %s, which is not in images/", ref)
		}
	}
	// style files
	named := map[string]bool{}
	for r, f := range m.Files {
		named[f] = true
		if r != "html" && strings.ToLower(path.Ext(f)) != ".dotx" {
			continue
		}
		b, err := readBounded(p.FS, f, maxPackBytes)
		if err != nil {
			fail("%s: %v", f, err)
			continue
		}
		if r == "html" {
			if err := CheckCSS(b); err != nil {
				fail("%s: %v", f, err)
			}
		} else if err := checkTemplate(b); err != nil {
			fail("%s: %v", f, err)
		}
	}
	// strays
	entries, _ := fs.ReadDir(p.FS, ".")
	for _, e := range entries {
		if n := e.Name(); n != ManifestName && n != "fonts" && n != "images" && !named[n] {
			warn("%s is not part of a pack: only %s, fonts/, images/ and the style files theme.yaml names are", n, ManifestName)
		}
	}
	return out
}

func decode(name string, b []byte) error {
	if strings.EqualFold(path.Ext(name), ".svg") {
		_, err := svgreader.Parse(bytes.NewReader(b))
		return err
	}
	_, _, err := image.Decode(bytes.NewReader(b))
	return err
}

// imageRefs lists the pictures a tree names: image:NAME[...] in any text, and
// the image of a rule.
func imageRefs(n *yaml.Node) []string {
	seen := map[string]bool{}
	var walk func(n *yaml.Node, key string)
	walk = func(n *yaml.Node, key string) {
		if n == nil {
			return
		}
		switch n.Kind {
		case yaml.ScalarNode:
			for _, m := range imageMacro.FindAllStringSubmatch(n.Value, -1) {
				seen[m[1]] = true
			}
			if key == "image" && n.Value != "" && !imageMacro.MatchString(n.Value) {
				seen[n.Value] = true
			}
		case yaml.MappingNode:
			for i := 0; i < len(n.Content); i += 2 {
				walk(n.Content[i+1], n.Content[i].Value)
			}
		default:
			for _, c := range n.Content {
				walk(c, "")
			}
		}
	}
	walk(n, "")
	out := make([]string, 0, len(seen))
	for r := range seen {
		if !strings.Contains(r, "://") && !path.IsAbs(r) {
			out = append(out, r)
		}
	}
	sort.Strings(out)
	return out
}

// CheckCSS compiles a stylesheet as far as a pack needs: braces and comments
// balance, and nothing in it can close the <style> element it is embedded in.
func CheckCSS(b []byte) error {
	if strings.Contains(strings.ToLower(string(b)), "</style") {
		return fmt.Errorf("it holds </style, which would end the style element of the page")
	}
	depth, line, inStr := 0, 1, byte(0)
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\n':
			line++
		case inStr != 0:
			switch c {
			case '\\':
				i++
			case inStr:
				inStr = 0
			}
		case c == '"' || c == '\'':
			inStr = c
		case c == '/' && i+1 < len(b) && b[i+1] == '*':
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return fmt.Errorf("line %d: a comment is not closed", line)
			}
			line += bytes.Count(b[i:i+2+end], []byte("\n"))
			i += end + 3
		case c == '{':
			depth++
		case c == '}':
			if depth--; depth < 0 {
				return fmt.Errorf("line %d: a } closes nothing", line)
			}
		}
	}
	if depth > 0 {
		return fmt.Errorf("a { is not closed")
	}
	return nil
}

// checkTemplate checks that a Word template is a package with the parts the
// docx renderer takes from it.
func checkTemplate(b []byte) error {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("it is not a Word template (a zip): %v", err)
	}
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, part := range []string{"[Content_Types].xml", "word/styles.xml"} {
		if !have[part] {
			return fmt.Errorf("it is not a Word template: no %s", part)
		}
	}
	return nil
}
