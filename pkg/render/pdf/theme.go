package pdf

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2/styles"
	"go.yaml.in/yaml/v3"

	"github.com/dihedron/galley/pkg/render/pdf/themes/default"
	"github.com/dihedron/galley/pkg/render/pdf/themes/default/fonts"
	"github.com/dihedron/galley/pkg/typeset/bag"
)

var defaultTheme = defaulttheme.YAML

// Length is a size in points, read from "12pt", "5mm", "2cm" or "1in".
type Length struct {
	SP bag.ScaledPoint
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (l *Length) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	sp, err := parseLength(s)
	if err != nil {
		return fmt.Errorf("line %d, column %d: %w", n.Line, n.Column, err)
	}
	l.SP = sp
	return nil
}

func parseLength(s string) (bag.ScaledPoint, error) {
	s = strings.TrimSpace(s)
	for _, unit := range []string{"pt", "mm", "cm", "in"} {
		num, ok := strings.CutSuffix(s, unit)
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
		if err != nil || v < 0 || v > 10000 {
			return 0, fmt.Errorf("%q is not a length: write a number from 0 to 10000 and a unit (pt, mm, cm, in)", s)
		}
		sp, err := bag.SP(strconv.FormatFloat(v, 'f', -1, 64) + unit)
		if err != nil {
			return 0, fmt.Errorf("%q is not a length: %v", s, err)
		}
		return sp, nil
	}
	return 0, fmt.Errorf("%q is not a length: write a number and a unit (pt, mm, cm, in)", s)
}

// Color is an RGB colour, read from "#rrggbb".
type Color string

// UnmarshalYAML implements yaml.Unmarshaler.
func (c *Color) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	if len(s) != 7 || s[0] != '#' {
		return fmt.Errorf("line %d, column %d: %q is not a colour: write \"#rrggbb\"", n.Line, n.Column, s)
	}
	if _, err := strconv.ParseUint(s[1:], 16, 32); err != nil {
		return fmt.Errorf("line %d, column %d: %q is not a colour: write \"#rrggbb\"", n.Line, n.Column, s)
	}
	*c = Color(strings.ToLower(s))
	return nil
}

// Percent is a share of the text width, read from "75%".
type Percent float64

// UnmarshalYAML implements yaml.Unmarshaler.
func (p *Percent) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "%"), 64)
	if err != nil || !strings.HasSuffix(strings.TrimSpace(s), "%") || v <= 0 || v > 100 {
		return fmt.Errorf("line %d, column %d: %q is not a share: write a percentage above 0 and up to 100, like \"75%%\"", n.Line, n.Column, s)
	}
	*p = Percent(v)
	return nil
}

// Edge is the corners and the line round a box. A key left out takes the
// value of the group block, or the default of the kind of box.
type Edge struct {
	Radius      *Length `yaml:"radius"`
	BorderWidth *Length `yaml:"border-width"`
	BorderColor *Color  `yaml:"border-color"`
}

// Theme is the look of the PDF output.
type Theme struct {
	Page struct {
		Size   string `yaml:"size"`
		Margin struct {
			Top, Right, Bottom, Left Length
		} `yaml:"margin"`
	} `yaml:"page"`
	Fonts struct {
		Serif string `yaml:"serif"`
		Sans  string `yaml:"sans"`
		Mono  string `yaml:"mono"`
	} `yaml:"fonts"`
	Base struct {
		Font       string `yaml:"font"`
		Size       Length `yaml:"size"`
		Leading    Length `yaml:"leading"`
		Color      Color  `yaml:"color"`
		Align      string `yaml:"align"`
		SpaceAfter Length `yaml:"space-after"`
		Hyphenate  bool   `yaml:"hyphenate"`
	} `yaml:"base"`
	Heading struct {
		Font   string  `yaml:"font"`
		Color  Color   `yaml:"color"`
		Levels []Level `yaml:"levels"`
	} `yaml:"heading"`
	Title struct {
		Font       string `yaml:"font"`
		Color      Color  `yaml:"color"`
		Size       Length `yaml:"size"`
		Leading    Length `yaml:"leading"`
		SpaceAfter Length `yaml:"space-after"`
	} `yaml:"title"`
	Code struct {
		Font       string `yaml:"font"`
		Size       Length `yaml:"size"`
		Leading    Length `yaml:"leading"`
		Color      Color  `yaml:"color"`
		Background Color  `yaml:"background"`
		SpaceAfter Length `yaml:"space-after"`
		Highlight  string `yaml:"highlight"`
		Edge       `yaml:",inline"`
	} `yaml:"code"`
	List struct {
		Indent Length `yaml:"indent"`
		Space  Length `yaml:"space"`
	} `yaml:"list"`
	Admonition struct {
		Padding    Length `yaml:"padding"`
		BarWidth   Length `yaml:"bar-width"`
		Background Color  `yaml:"background"`
		Note       Color  `yaml:"note"`
		Tip        Color  `yaml:"tip"`
		Important  Color  `yaml:"important"`
		Warning    Color  `yaml:"warning"`
		Caution    Color  `yaml:"caution"`
		Edge       `yaml:",inline"`
		// BarColor is the colour of the bar, the colour of the kind when
		// left out. BarInset is the room between the border and a rounded
		// admonition's bar; BarArc is how many degrees (0 to 45) the bar
		// wraps round each corner.
		BarColor *Color  `yaml:"bar-color"`
		BarInset Length  `yaml:"bar-inset"`
		BarArc   float64 `yaml:"bar-arc"`
	} `yaml:"admonition"`
	Example struct {
		Edge       `yaml:",inline"`
		Background *Color `yaml:"background"`
	} `yaml:"example"`
	Sidebar struct {
		Edge       `yaml:",inline"`
		Background *Color `yaml:"background"`
	} `yaml:"sidebar"`
	Quote struct {
		Edge       `yaml:",inline"`
		Background *Color `yaml:"background"`
	} `yaml:"quote"`
	Block struct {
		Padding           Length `yaml:"padding"`
		Radius            Length `yaml:"radius"`
		BorderColor       Color  `yaml:"border-color"`
		BorderWidth       Length `yaml:"border-width"`
		SidebarBackground Color  `yaml:"sidebar-background"`
		QuoteBar          Color  `yaml:"quote-bar"`
		QuoteBarWidth     Length `yaml:"quote-bar-width"`
	} `yaml:"block"`
	Image struct {
		Align       string  `yaml:"align"`
		Width       Percent `yaml:"width"`
		BorderWidth Length  `yaml:"border-width"`
		BorderColor Color   `yaml:"border-color"`
		WrapGap     Length  `yaml:"wrap-gap"`
	} `yaml:"image"`
	Table struct {
		BorderColor      Color  `yaml:"border-color"`
		BorderWidth      Length `yaml:"border-width"`
		Padding          Length `yaml:"padding"`
		HeaderBackground Color  `yaml:"header-background"`
		StripeBackground Color  `yaml:"stripe-background"`
		Stripes          string `yaml:"stripes"`
	} `yaml:"table"`
	Caption struct {
		Size    Length `yaml:"size"`
		Leading Length `yaml:"leading"`
		Color   Color  `yaml:"color"`
		Gap     Length `yaml:"gap"`
		// Align places the caption of a figure against the picture: left,
		// center or right.
		Align string `yaml:"align"`
	} `yaml:"caption"`
	Footnote struct {
		Size    Length `yaml:"size"`
		Leading Length `yaml:"leading"`
		// Indent is the distance of the second and later lines of a note,
		// and of the text after its number, from the left edge: 0 sets them
		// flush with the number.
		Indent Length `yaml:"indent"`
	} `yaml:"footnote"`
	Header    Running `yaml:"header"`
	Footer    Running `yaml:"footer"`
	TitlePage struct {
		Top         Length `yaml:"top"`
		TitleSize   Length `yaml:"title-size"`
		TitleLeadng Length `yaml:"title-leading"`
		DetailSize  Length `yaml:"detail-size"`
		Gap         Length `yaml:"gap"`
	} `yaml:"title-page"`
}

// Running is a running head or foot: three zones on a line, one set for pages
// on the right (recto, odd) and one for pages on the left (verso, even).
type Running struct {
	Font     string `yaml:"font"`
	Size     Length `yaml:"size"`
	Color    Color  `yaml:"color"`
	Distance Length `yaml:"distance"`
	Recto    Zones  `yaml:"recto"`
	Verso    Zones  `yaml:"verso"`
	// Left, Center and Right style the text of a zone: a key left out takes
	// the value of the line.
	Left   ZoneStyle `yaml:"left"`
	Center ZoneStyle `yaml:"center"`
	Right  ZoneStyle `yaml:"right"`
	// Rule separates the line from the text of the page: a thin line, or a
	// decorative picture instead of it.
	Rule struct {
		Width       Percent `yaml:"width"`
		Thickness   Length  `yaml:"thickness"`
		Color       Color   `yaml:"color"`
		Gap         Length  `yaml:"gap"`
		Image       string  `yaml:"image"`
		ImageHeight Length  `yaml:"image-height"`
	} `yaml:"rule"`
}

// ZoneStyle is the font, size and colour of one zone of a running line.
type ZoneStyle struct {
	Font  string  `yaml:"font"`
	Size  *Length `yaml:"size"`
	Color *Color  `yaml:"color"`
}

// Zones are the texts at the left, in the middle and at the right of a line.
// They may hold {page-number}, {page-count}, {doctitle}, {author} and
// {section-title}.
type Zones struct {
	Left   string `yaml:"left"`
	Center string `yaml:"center"`
	Right  string `yaml:"right"`
}

func (z Zones) empty() bool { return z.Left == "" && z.Center == "" && z.Right == "" }

// Level is the look of the headings of one level.
type Level struct {
	Size        Length `yaml:"size"`
	Leading     Length `yaml:"leading"`
	SpaceBefore Length `yaml:"space-before"`
	SpaceAfter  Length `yaml:"space-after"`
}

var pageSizes = map[string][2]string{
	"a3": {"297mm", "420mm"}, "a4": {"210mm", "297mm"}, "a5": {"148mm", "210mm"},
	"letter": {"8.5in", "11in"}, "legal": {"8.5in", "14in"},
}

// pageSize returns the width and height of the page.
func (t *Theme) pageSize() (w, h bag.ScaledPoint, err error) {
	if dims, ok := pageSizes[strings.ToLower(strings.TrimSpace(t.Page.Size))]; ok {
		w, _ = parseLength(dims[0])
		h, _ = parseLength(dims[1])
		return w, h, nil
	}
	ws, hs, ok := strings.Cut(strings.ToLower(t.Page.Size), "x")
	if !ok {
		return 0, 0, fmt.Errorf("%q is not a page size: use A3, A4, A5, Letter, Legal or a size like 210mm x 297mm", t.Page.Size)
	}
	if w, err = parseLength(ws); err == nil {
		h, err = parseLength(hs)
	}
	if err != nil || w < bag.MustSP("50mm") || h < bag.MustSP("50mm") {
		return 0, 0, fmt.Errorf("%q is not a page size: each side is 50mm or more", t.Page.Size)
	}
	return w, h, nil
}

// load reads a theme: the default one, changed by data (nil for none).
func load(data []byte) (*Theme, error) {
	t := &Theme{}
	if err := yaml.Unmarshal(defaultTheme, t); err != nil {
		return nil, fmt.Errorf("the default theme is broken: %w", err)
	}
	if len(data) == 0 {
		return t, nil
	}
	dec := yaml.NewDecoder(strings.NewReader(string(data)))
	dec.KnownFields(true)
	// the levels list is replaced as a whole by a theme that has one; keep the
	// default entries a short list does not reach
	defaults := append([]Level(nil), t.Heading.Levels...)
	t.Heading.Levels = nil
	if err := dec.Decode(t); err != nil && err.Error() != "EOF" {
		return nil, err
	}
	for i := len(t.Heading.Levels); i < len(defaults); i++ {
		t.Heading.Levels = append(t.Heading.Levels, defaults[i])
	}
	return t, t.validate()
}

func (t *Theme) validate() error {
	if _, _, err := t.pageSize(); err != nil {
		return err
	}
	for _, c := range []struct{ name, v string }{{"base.font", t.Base.Font}, {"heading.font", t.Heading.Font}, {"title.font", t.Title.Font}, {"code.font", t.Code.Font}} {
		if c.v != "serif" && c.v != "sans" && c.v != "mono" {
			return fmt.Errorf("%s is %q: use serif, sans or mono", c.name, c.v)
		}
	}
	if !slices.Contains(styles.Names(), t.Code.Highlight) {
		return fmt.Errorf("code.highlight is %q: the styles are %s", t.Code.Highlight, styleNames())
	}
	switch t.Table.Stripes {
	case "even", "odd", "all", "none":
	default:
		return fmt.Errorf("table.stripes is %q: use even, odd, all or none", t.Table.Stripes)
	}
	for _, c := range []struct{ name, v string }{{"fonts.serif", t.Fonts.Serif}, {"fonts.sans", t.Fonts.Sans}, {"fonts.mono", t.Fonts.Mono}} {
		if _, ok := fonts.Family(c.v); !ok {
			return fmt.Errorf("%s is %q: the families that ship with galley are %s", c.name, c.v, strings.Join(fonts.Names(), ", "))
		}
	}
	if t.Base.Align != "left" && t.Base.Align != "justify" {
		return fmt.Errorf("base.align is %q: use left or justify", t.Base.Align)
	}
	for _, r := range []struct {
		name string
		r    *Running
	}{{"header", &t.Header}, {"footer", &t.Footer}} {
		for _, z := range []struct {
			name, font string
		}{{"font", r.r.Font}, {"left.font", r.r.Left.Font}, {"center.font", r.r.Center.Font}, {"right.font", r.r.Right.Font}} {
			if z.font != "" && z.font != "serif" && z.font != "sans" && z.font != "mono" {
				return fmt.Errorf("%s.%s is %q: use serif, sans or mono", r.name, z.name, z.font)
			}
		}
		if r.r.Font == "" {
			return fmt.Errorf("%s.font is empty: use serif, sans or mono", r.name)
		}
	}
	if a := t.Image.Align; a != "left" && a != "center" && a != "right" {
		return fmt.Errorf("image.align is %q: use left, center or right", a)
	}
	if a := t.Caption.Align; a != "left" && a != "center" && a != "right" {
		return fmt.Errorf("caption.align is %q: use left, center or right", a)
	}
	if t.Footnote.Indent.SP < 0 {
		return fmt.Errorf("footnote.indent must be 0 or more")
	}
	if a := t.Admonition.BarArc; a < 0 || a > 45 {
		return fmt.Errorf("admonition.bar-arc is %g: use 0 to 45 degrees", a)
	}
	if len(t.Heading.Levels) > 6 {
		return fmt.Errorf("heading.levels has %d entries: levels 0 to 5 are six", len(t.Heading.Levels))
	}
	for _, c := range []struct {
		name string
		l    Length
	}{{"base.size", t.Base.Size}, {"base.leading", t.Base.Leading}, {"code.size", t.Code.Size}, {"code.leading", t.Code.Leading}, {"footer.size", t.Footer.Size}, {"header.size", t.Header.Size}, {"title.size", t.Title.Size}} {
		if c.l.SP <= 0 {
			return fmt.Errorf("%s must be more than 0", c.name)
		}
	}
	for i, l := range t.Heading.Levels {
		if l.Size.SP <= 0 || l.Leading.SP <= 0 {
			return fmt.Errorf("heading.levels[%d]: size and leading must be more than 0", i)
		}
	}
	return nil
}
