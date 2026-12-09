package docx

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// look is the look of the Word file: what the docx section of the theme sets,
// with the defaults of the file where it sets nothing.
type look struct {
	page                       string
	margin                     int // twips
	body, heading, mono, maths string
	size                       int // half-points
	colour                     map[string]string
	header, footer             [3]string // left, centre, right
	skipFirst, mirror          bool
}

// keys are the keys of the docx section, each with what it takes.
var themeKeys = map[string]string{
	"page.size": "A3, A4, A5, Letter or Legal", "page.margin": "a length: 25mm, 1in, 72pt",
	"font.body": "the name of a font", "font.heading": "the name of a font", "font.mono": "the name of a font", "font.math": "the name of a font",
	"font.size":      "a size in points: 11pt",
	"colour.heading": "a colour", "colour.link": "a colour", "colour.caption": "a colour", "colour.code-background": "a colour",
	"colour.sidebar-background": "a colour", "colour.example-background": "a colour", "colour.note": "a colour", "colour.tip": "a colour",
	"colour.important": "a colour", "colour.warning": "a colour", "colour.caution": "a colour", "colour.quote-bar": "a colour",
	"header.left": "text", "header.centre": "text", "header.right": "text",
	"footer.left": "text", "footer.centre": "text", "footer.right": "text",
	"running.skip-first-page": "true or false", "running.mirror": "true or false",
}

func defaultLook() *look {
	return &look{
		page: "A4", margin: 1418, body: "Calibri", heading: "Calibri", mono: "Consolas", maths: "Cambria Math", size: 22,
		colour: map[string]string{
			"heading": "1F3864", "link": "0563C1", "caption": "44546A", "code-background": "F5F5F5", "sidebar-background": "F2F2F2",
			"example-background": "F8F8F8", "quote-bar": "A6A6A6",
			"note": "2E75B6", "tip": "548235", "important": "C55A11", "warning": "BF9000", "caution": "C00000",
		},
		header: [3]string{"", "", "{title}"}, footer: [3]string{"", "{page}", ""},
	}
}

var hexRx = regexp.MustCompile(`^#?([0-9a-fA-F]{6})$`)

// loadLook resolves the theme a request names and reads its docx section.
func loadLook(ref string, packs []render.ThemePack) (*look, error) {
	l := defaultLook()
	if ref == "" && len(packs) == 0 {
		return l, nil
	}
	cat := theme.NewCatalog(defaulttheme.Pack())
	root := theme.Ref{Name: "default"}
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
	res, err := cat.Resolve(root)
	if err != nil {
		return nil, err
	}
	vals := map[string]string{}
	flatten(res.Docx, "", vals)
	keys := make([]string, 0, len(vals))
	for k := range vals {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := themeKeys[k]; !ok {
			return nil, fmt.Errorf("docx.%s is not a key of the docx section: the keys are %s", k, strings.Join(sortedThemeKeys(), ", "))
		}
		if err := l.set(k, vals[k], res.Colours); err != nil {
			return nil, fmt.Errorf("docx.%s: %w", k, err)
		}
	}
	return l, nil
}

func sortedThemeKeys() []string {
	ks := make([]string, 0, len(themeKeys))
	for k := range themeKeys {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func flatten(n *yaml.Node, prefix string, out map[string]string) {
	if n == nil || n.Kind != yaml.MappingNode {
		return
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i].Value, n.Content[i+1]
		if k == "colours" {
			k = "colour"
		}
		if k == "center" {
			k = "centre"
		}
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		if v.Kind == yaml.MappingNode {
			flatten(v, path, out)
		} else {
			out[path] = v.Value
		}
	}
}

func (l *look) set(key, v string, names map[string]string) error {
	switch {
	case key == "page.size":
		if _, ok := pages[strings.ToUpper(v)]; !ok {
			return fmt.Errorf("%q is not a page size: use A3, A4, A5, Letter or Legal", v)
		}
		l.page = strings.ToUpper(v)
	case key == "page.margin":
		n, ok := twips(v)
		if !ok || n < 360 {
			return fmt.Errorf("%q is not a length of at least 6mm: write 25mm, 1in or 72pt", v)
		}
		l.margin = n
	case key == "font.size":
		n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "pt"), 64)
		if err != nil || n < 6 || n > 72 {
			return fmt.Errorf("%q is not a size between 6pt and 72pt", v)
		}
		l.size = int(n * 2)
	case strings.HasPrefix(key, "font."):
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("write the name of a font")
		}
		*map[string]*string{"font.body": &l.body, "font.heading": &l.heading, "font.mono": &l.mono, "font.math": &l.maths}[key] = strings.TrimSpace(v)
	case strings.HasPrefix(key, "colour."):
		if n, ok := names[v]; ok {
			v = n
		}
		m := hexRx.FindStringSubmatch(strings.TrimSpace(v))
		if m == nil {
			return fmt.Errorf("%q is not a colour: write #rrggbb or the name of a colour of the theme", v)
		}
		l.colour[strings.TrimPrefix(key, "colour.")] = strings.ToUpper(m[1])
	case strings.HasPrefix(key, "header."), strings.HasPrefix(key, "footer."):
		zone := map[string]int{"left": 0, "centre": 1, "right": 2}[key[7:]]
		if key[0] == 'h' {
			l.header[zone] = v
		} else {
			l.footer[zone] = v
		}
	case key == "running.skip-first-page", key == "running.mirror":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%q is not true or false", v)
		}
		if key == "running.mirror" {
			l.mirror = b
		} else {
			l.skipFirst = b
		}
	}
	return nil
}

// twips reads a length (25mm, 2.5cm, 1in, 72pt) in twentieths of a point.
func twips(s string) (int, bool) {
	s = strings.TrimSpace(s)
	for unit, per := range map[string]float64{"mm": 56.6929, "cm": 566.929, "in": 1440, "pt": 20} {
		if strings.HasSuffix(s, unit) {
			v, err := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(s, unit)), 64)
			if err != nil || v <= 0 || v > 1000 {
				return 0, false
			}
			return int(v*per + 0.5), true
		}
	}
	return 0, false
}
