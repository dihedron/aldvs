package pdf

import (
	"fmt"
	"github.com/dihedron/aldvs/pkg/theme/builtin/default/fonts"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2/styles"
	"go.yaml.in/yaml/v3"

	"github.com/dihedron/aldvs/pkg/theme"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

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

// LineStyle is the style of the line round a box or a table: solid (the
// default), dashed, dotted, dash-dot, dash-dot-dot or double.
type LineStyle string

// UnmarshalYAML implements yaml.Unmarshaler.
func (l *LineStyle) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	st, ok := frontend.ParseBorderStyle(s)
	if !ok || st == frontend.BorderStyleNone {
		return fmt.Errorf("line %d, column %d: %q is not a line style: use %s", n.Line, n.Column, s, strings.Join(frontend.BorderStyleNames()[:6], ", "))
	}
	*l = LineStyle(strings.ToLower(strings.TrimSpace(s)))
	return nil
}

// Style is the style as the typesetter has it; solid when none is set.
func (l LineStyle) Style() frontend.BorderStyle {
	st, ok := frontend.ParseBorderStyle(string(l))
	if !ok || st == frontend.BorderStyleNone {
		return frontend.BorderStyleSolid
	}
	return st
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
	// BorderStyle is the line: solid, dashed, dotted, dash-dot, dash-dot-dot
	// or double.
	BorderStyle *LineStyle `yaml:"border-style"`
}

// Role is the look of the words that have a role. A value that is not given
// leaves the text as it is.
type Role struct {
	Font        string `yaml:"font"`
	Color       Color  `yaml:"color"`
	Background  Color  `yaml:"background"`
	Bold        *bool  `yaml:"bold"`
	Italic      *bool  `yaml:"italic"`
	Underline   bool   `yaml:"underline"`
	Overline    bool   `yaml:"overline"`
	LineThrough bool   `yaml:"line-through"`
}

// Theme is the look of the PDF output.
type Theme struct {
	// Resolved is the theme with what it extends: the fonts and colours by
	// name, and the files of the fonts.
	Resolved *theme.Resolved `yaml:"-"`

	Page struct {
		Size   string `yaml:"size"`
		Margin struct {
			Top, Right, Bottom, Left Length
			// Inner and Outer, both or neither, mirror the side margins: the
			// inner one is next to the binding (left on a right hand page,
			// right on a left hand one). They replace Left and Right.
			Inner, Outer *Length
		} `yaml:"margin"`
		// Numbering gives the folios of the pages before the first chapter:
		// arabic (the count goes on; the default), roman (i, ii, then the
		// first chapter starts at 1) or none (no number on those pages).
		Numbering struct {
			Front string `yaml:"front"`
		} `yaml:"numbering"`
		// CoverFit is what a cover picture does when its shape is not the
		// page's and its attribute has no fit: contain (all of it, centred,
		// with white bars; the default) or cover (the page is filled, what
		// overflows is cut).
		CoverFit string `yaml:"cover-fit"`
	} `yaml:"page"`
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
		// Chapter is the opening of a chapter of a book (a level 1 section
		// that is not front matter).
		Chapter struct {
			// Label is a line above the title: "CHAPTER {n}" ({n} is the
			// number of the chapter, {title} its title); none when empty.
			Label      string `yaml:"label"`
			LabelFont  string `yaml:"label-font"`  // the heading font when left out
			LabelSize  Length `yaml:"label-size"`  // the size of the text when left out
			LabelColor Color  `yaml:"label-color"` // the heading colour when left out
			LabelGap   Length `yaml:"label-gap"`   // between the label and the title
			// Drop is the room left empty at the top of the page.
			Drop Length `yaml:"drop"`
			// Start is any (the next page) or recto (the next right hand
			// page, leaving a left hand one empty).
			Start string `yaml:"start"`
		} `yaml:"chapter"`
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
		// Padding is the room between the box and the code: 6pt when left out.
		Padding *Length `yaml:"padding"`
		Edge    `yaml:",inline"`
	} `yaml:"code"`
	List struct {
		Indent Length `yaml:"indent"`
		Space  Length `yaml:"space"`
	} `yaml:"list"`
	Admonition struct {
		Font       string `yaml:"font"` // the font of the text in the box; the base font when left out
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
		// LabelTransform is the case of the label: uppercase, lowercase or none.
		LabelTransform string `yaml:"label-transform"`
		// NoteIcon and the others name a Font Awesome icon (lightbulb) that
		// is set before the label of the kind; none when left out.
		NoteIcon      string `yaml:"note-icon"`
		TipIcon       string `yaml:"tip-icon"`
		ImportantIcon string `yaml:"important-icon"`
		WarningIcon   string `yaml:"warning-icon"`
		CautionIcon   string `yaml:"caution-icon"`
	} `yaml:"admonition"`
	Example struct {
		Font       string `yaml:"font"` // the font of the text in the box; the base font when left out
		Edge       `yaml:",inline"`
		Background *Color `yaml:"background"`
	} `yaml:"example"`
	Sidebar struct {
		Font string `yaml:"font"` // the font of the text in the box; the base font when left out
		// Padding is the room inside the box: pdf.block.padding when left out.
		Padding    *Length `yaml:"padding"`
		Edge       `yaml:",inline"`
		Background *Color `yaml:"background"`
	} `yaml:"sidebar"`
	Quote struct {
		Font       string `yaml:"font"` // the font of the text in the box; the base font when left out
		Edge       `yaml:",inline"`
		Background *Color `yaml:"background"`
	} `yaml:"quote"`
	Block struct {
		Padding           Length    `yaml:"padding"`
		Radius            Length    `yaml:"radius"`
		BorderColor       Color     `yaml:"border-color"`
		BorderWidth       Length    `yaml:"border-width"`
		BorderStyle       LineStyle `yaml:"border-style"`
		SidebarBackground Color     `yaml:"sidebar-background"`
		QuoteBar          Color     `yaml:"quote-bar"`
		QuoteBarWidth     Length    `yaml:"quote-bar-width"`
	} `yaml:"block"`
	Image struct {
		Align       string    `yaml:"align"`
		Width       Percent   `yaml:"width"`
		BorderWidth Length    `yaml:"border-width"`
		BorderColor Color     `yaml:"border-color"`
		BorderStyle LineStyle `yaml:"border-style"`
		WrapGap     Length    `yaml:"wrap-gap"`
	} `yaml:"image"`
	Signature struct {
		Height          Length    `yaml:"height"`
		Gap             Length    `yaml:"gap"`
		Padding         Length    `yaml:"padding"`
		Background      Color     `yaml:"background"`
		AreaBorderColor Color     `yaml:"area-border-color"`
		AreaBorderWidth Length    `yaml:"area-border-width"`
		AreaBorderStyle LineStyle `yaml:"area-border-style"`
		LabelFont       string    `yaml:"label-font"`
		LabelSize       Length    `yaml:"label-size"`
		LabelColor      Color     `yaml:"label-color"`
		MetaSize        Length    `yaml:"meta-size"`
		MetaColor       Color     `yaml:"meta-color"`
		RuleColor       Color     `yaml:"rule-color"`
		RuleWidth       Length    `yaml:"rule-width"`
		Edge            `yaml:",inline"`
	} `yaml:"signature"`
	// DropCap is the first letter of a paragraph with the role dropcap, set
	// big beside its first lines.
	DropCap struct {
		Lines int    `yaml:"lines"` // how many lines it is as tall as, 3 when left out
		Font  string `yaml:"font"`  // the base font when left out
		Color Color  `yaml:"color"` // the base colour when left out
		Gap   Length `yaml:"gap"`   // the room between the letter and the text, the picture gap when left out
	} `yaml:"drop-cap"`
	Table struct {
		Font             string    `yaml:"font"`    // the font of the cells; the base font when left out
		Color            Color     `yaml:"color"`   // the text of the cells; the text colour when left out
		Size             Length    `yaml:"size"`    // of the cells; nine tenths of the text when left out
		Leading          Length    `yaml:"leading"` // of the cells; nine tenths of the text's when left out
		BorderColor      Color     `yaml:"border-color"`
		BorderWidth      Length    `yaml:"border-width"`
		BorderStyle      LineStyle `yaml:"border-style"`
		Padding          Length    `yaml:"padding"`
		HeaderBackground Color     `yaml:"header-background"`
		HeaderColor      Color     `yaml:"header-color"` // the text of the header rows; the text colour when left out
		StripeBackground Color     `yaml:"stripe-background"`
		Stripes          string    `yaml:"stripes"`
		// Frame and Grid are the lines of a table with no frame or grid
		// attribute: Frame is all, ends (top and bottom), sides or none;
		// Grid is all, rows (between rows), cols or none.
		Frame string `yaml:"frame"`
		Grid  string `yaml:"grid"`
		// HeaderAlign aligns the text of the header cells that name no
		// alignment of their own: column (the alignment of their column;
		// the default), left, center or right.
		HeaderAlign string `yaml:"header-align"`
		// Caption is the title above the table: its align (left, center or
		// right) and style (italic, bold or normal).
		Caption struct {
			Align string `yaml:"align"`
			Style string `yaml:"style"`
			// Position is above (the default) or below the table.
			Position string `yaml:"position"`
		} `yaml:"caption"`
		// Align puts a table narrower than the text against the left edge
		// (the default), in the middle or against the right edge.
		Align string `yaml:"align"`
	} `yaml:"table"`
	Caption struct {
		Font    string `yaml:"font"` // the font of captions; the base font when left out
		Size    Length `yaml:"size"`
		Leading Length `yaml:"leading"`
		Color   Color  `yaml:"color"`
		Gap     Length `yaml:"gap"`
		// Align places the caption of a figure against the picture: left,
		// center or right.
		Align string `yaml:"align"`
		// Numbering counts figures, tables and examples through the whole
		// document (document) or again in each chapter of a book (chapter,
		// which writes Figure 2-1); Separator sits between the numbers.
		Numbering string `yaml:"numbering"`
		Separator string `yaml:"separator"`
		// Position is below (the default) or above the figure.
		Position string `yaml:"position"`
	} `yaml:"caption"`
	Footnote struct {
		Size    Length `yaml:"size"`
		Leading Length `yaml:"leading"`
		// Indent is the distance of the second and later lines of a note,
		// and of the text after its number, from the left edge: 0 sets them
		// flush with the number.
		Indent Length `yaml:"indent"`
		// BlockIndent is the room the number of a footnote of blocks
		// ([footnote#id]) takes in the margin of the note, and the distance
		// of its blocks from the left edge: 0 means one and a half times
		// the size of the text. BlockGap is the space between the blocks of
		// such a note and after it.
		BlockIndent Length `yaml:"block-indent"`
		BlockGap    Length `yaml:"block-gap"`
	} `yaml:"footnote"`
	// Index is the index section of a book.
	Index struct {
		Columns   int    `yaml:"columns"`    // 1 (the default) to 4
		ColumnGap Length `yaml:"column-gap"` // the room between columns
		// ColumnRule is a line in the middle of the gap: no width, no line.
		ColumnRule struct {
			Width Length `yaml:"width"`
			Color Color  `yaml:"color"`
		} `yaml:"column-rule"`
	} `yaml:"index"`
	Header Running `yaml:"header"`
	Footer Running `yaml:"footer"`
	// Watermark is a word across every page, behind the text: DRAFT. No text,
	// no watermark. Pages with no head or foot (covers) have none.
	Watermark struct {
		Text    string  `yaml:"text"`
		Font    string  `yaml:"font"`    // the heading font when left out
		Size    Length  `yaml:"size"`    // 180pt when left out
		Angle   float64 `yaml:"angle"`   // degrees against the base line, counter-clockwise; 55 when left out
		Color   Color   `yaml:"color"`   // the heading colour when left out
		Opacity float64 `yaml:"opacity"` // from 0 (gone) to 1 (solid); 0.12 when left out
		Outline Length  `yaml:"outline"` // the width of the line round the letters, which are then left empty; 0: solid letters
	} `yaml:"watermark"`
	// Roles are the looks of the words of a role: [.red]#text#.
	Roles     map[string]Role `yaml:"roles"`
	TitlePage struct {
		Top         Length `yaml:"top"`
		TitleSize   Length `yaml:"title-size"`
		TitleLeadng Length `yaml:"title-leading"`
		DetailSize  Length `yaml:"detail-size"`
		Gap         Length `yaml:"gap"`
		LogoWidth   Length `yaml:"logo-width"` // the logo of :title-logo-image: when the attribute gives no width
		LogoGap     Length `yaml:"logo-gap"`   // between the logo and the title
	} `yaml:"title-page"`
}

// Running is a running head or foot: three zones on a line, one set for pages
// on the right (recto, odd) and one for pages on the left (verso, even).
type Running struct {
	Font     string `yaml:"font"`
	Size     Length `yaml:"size"`
	Color    Color  `yaml:"color"`
	Distance Length `yaml:"distance"`
	// FirstPage is show (the default) or hide: hide leaves the line empty on
	// the page where a chapter (a level 1 section) begins.
	FirstPage string `yaml:"first-page"`
	Recto     Zones  `yaml:"recto"`
	Verso     Zones  `yaml:"verso"`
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

// sideMargins are the left and right margins of a right hand (odd) page.
func (t *Theme) sideMargins() (left, right bag.ScaledPoint) {
	m := t.Page.Margin
	if m.Inner != nil && m.Outer != nil {
		return m.Inner.SP, m.Outer.SP
	}
	return m.Left.SP, m.Right.SP
}

// codePadding is the room round the text of a code block.
func (t *Theme) codePadding() bag.ScaledPoint {
	if t.Code.Padding != nil {
		return t.Code.Padding.SP
	}
	return bag.MustSP("6pt")
}

// sidebarPadding is the room inside a sidebar.
func (t *Theme) sidebarPadding() bag.ScaledPoint {
	if t.Sidebar.Padding != nil {
		return t.Sidebar.Padding.SP
	}
	return t.Block.Padding.SP
}

func (t *Theme) validate() error {
	w, h, err := t.pageSize()
	if err != nil {
		return err
	}
	if f := t.Page.CoverFit; f != "" && f != "contain" && f != "cover" {
		return fmt.Errorf("pdf.page.cover-fit is %q: use contain or cover", f)
	}
	for _, kind := range kinds {
		if name := t.admonitionIcon(kind); name != "" {
			if _, _, ok := fonts.Icon(name); !ok {
				return fmt.Errorf("pdf.block.admonition.%s-icon is %q: there is no such icon in Font Awesome Free", kind, name)
			}
		}
	}
	if n := t.Index.Columns; n < 1 || n > 4 {
		return fmt.Errorf("pdf.index.columns is %d: use 1 to 4", n)
	}
	if g := t.Index.ColumnGap.SP; g < 0 || g > w/4 {
		return fmt.Errorf("pdf.index.column-gap must be 0 or more and at most a quarter of the page")
	}
	c := t.Heading.Chapter
	if c.Start != "any" && c.Start != "recto" {
		return fmt.Errorf("pdf.block.heading.chapter.start is %q: use any or recto", c.Start)
	}
	if c.Drop.SP < 0 || c.Drop.SP >= h/2 {
		return fmt.Errorf("pdf.block.heading.chapter.drop must be 0 or more and less than half the page")
	}
	for _, tok := range regexp.MustCompile(`\{[^}]*\}`).FindAllString(c.Label, -1) {
		if tok != "{n}" && tok != "{title}" {
			return fmt.Errorf("pdf.block.heading.chapter.label has %s: use {n} and {title}", tok)
		}
	}
	if f := t.Page.Numbering.Front; f != "arabic" && f != "roman" && f != "none" {
		return fmt.Errorf("pdf.page.numbering.front is %q: use arabic, roman or none", f)
	}
	if (t.Page.Margin.Inner == nil) != (t.Page.Margin.Outer == nil) {
		return fmt.Errorf("pdf.page.margin.inner and pdf.page.margin.outer go together: set both")
	}
	for _, p := range []struct {
		name string
		l    *Length
	}{{"pdf.block.code.padding", t.Code.Padding}, {"pdf.block.sidebar.padding", t.Sidebar.Padding}} {
		if p.l != nil && (p.l.SP < 0 || p.l.SP >= min(w, h)/2) {
			return fmt.Errorf("%s must be 0 or more and less than half the page", p.name)
		}
	}
	if !slices.Contains(styles.Names(), t.Code.Highlight) {
		return fmt.Errorf("pdf.block.code.highlight is %q: the styles are %s", t.Code.Highlight, styleNames())
	}
	switch t.Table.Stripes {
	case "even", "odd", "all", "none":
	default:
		return fmt.Errorf("pdf.block.table.stripes is %q: use even, odd, all or none", t.Table.Stripes)
	}
	for _, c := range []struct {
		key, val string
		ok       []string
	}{{"frame", t.Table.Frame, []string{"all", "ends", "topbot", "sides", "none"}}, {"grid", t.Table.Grid, []string{"all", "rows", "cols", "none"}},
		{"caption.align", t.Table.Caption.Align, []string{"left", "center", "right"}}, {"caption.style", t.Table.Caption.Style, []string{"italic", "bold", "normal"}}} {
		if !slices.Contains(c.ok, c.val) {
			return fmt.Errorf("pdf.block.table.%s is %q: use %s", c.key, c.val, strings.Join(c.ok, ", "))
		}
	}
	if !slices.Contains([]string{"left", "right", "center", "justify"}, t.Base.Align) {
		return fmt.Errorf("pdf.text.align is %q: use left, right, center or justify", t.Base.Align)
	}
	for _, r := range []struct {
		name string
		r    *Running
	}{{"header", &t.Header}, {"footer", &t.Footer}} {
		if r.r.Font == "" {
			return fmt.Errorf("pdf.%s.font is empty: name a font", r.name)
		}
		if f := r.r.FirstPage; f != "show" && f != "hide" {
			return fmt.Errorf("pdf.%s.first-page is %q: use show or hide", r.name, f)
		}
	}
	if a := t.Image.Align; a != "left" && a != "center" && a != "right" {
		return fmt.Errorf("pdf.block.image.align is %q: use left, center or right", a)
	}
	if a := t.Caption.Align; a != "left" && a != "center" && a != "right" {
		return fmt.Errorf("pdf.block.image.caption.align is %q: use left, center or right", a)
	}
	if a := t.Table.HeaderAlign; !slices.Contains([]string{"column", "left", "center", "right"}, a) {
		return fmt.Errorf("pdf.block.table.header-align is %q: use column, left, center or right", a)
	}
	if p := t.Table.Caption.Position; p != "above" && p != "below" {
		return fmt.Errorf("pdf.block.table.caption.position is %q: use above or below", p)
	}
	if p := t.Caption.Position; p != "above" && p != "below" {
		return fmt.Errorf("pdf.block.image.caption.position is %q: use above or below", p)
	}
	if n := t.Caption.Numbering; n != "document" && n != "chapter" {
		return fmt.Errorf("pdf.block.image.caption.numbering is %q: use document or chapter", n)
	}
	if t.Footnote.Indent.SP < 0 {
		return fmt.Errorf("pdf.footnote.indent must be 0 or more")
	}
	if t.Footnote.BlockIndent.SP < 0 || t.Footnote.BlockGap.SP < 0 {
		return fmt.Errorf("pdf.footnote.block-indent and pdf.footnote.block-gap must be 0 or more")
	}
	switch t.Admonition.LabelTransform {
	case "uppercase", "lowercase", "none":
	default:
		return fmt.Errorf("pdf.block.admonition.label.text-transform is %q: use uppercase, lowercase or none", t.Admonition.LabelTransform)
	}
	if a := t.Admonition.BarArc; a < 0 || a > 45 {
		return fmt.Errorf("pdf.block.admonition.bar-arc is %g: use 0 to 45 degrees", a)
	}
	if len(t.Heading.Levels) > 6 {
		return fmt.Errorf("pdf.block.heading.levels has %d entries: levels 0 to 5 are six", len(t.Heading.Levels))
	}
	for _, c := range []struct {
		name string
		l    Length
	}{{"pdf.text.size", t.Base.Size}, {"pdf.text.leading", t.Base.Leading}, {"pdf.block.code.size", t.Code.Size}, {"pdf.block.code.leading", t.Code.Leading}, {"pdf.footer.size", t.Footer.Size}, {"pdf.header.size", t.Header.Size}, {"pdf.title.size", t.Title.Size}} {
		if c.l.SP <= 0 {
			return fmt.Errorf("%s must be more than 0", c.name)
		}
	}
	for i, l := range t.Heading.Levels {
		if l.Size.SP <= 0 || l.Leading.SP <= 0 {
			return fmt.Errorf("pdf.block.heading.levels[%d]: size and leading must be more than 0", i)
		}
	}
	return nil
}

// iconOf is the icon of a kind of admonition, "" for none.
func (t *Theme) admonitionIcon(kind string) string {
	a := t.Admonition
	return map[string]string{"note": a.NoteIcon, "tip": a.TipIcon, "important": a.ImportantIcon, "warning": a.WarningIcon, "caution": a.CautionIcon}[kind]
}
