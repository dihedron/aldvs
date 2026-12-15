package pdf

import (
	"reflect"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestDefaultThemeLoads(t *testing.T) {
	th, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if th.Base.Size.SP.ToPT() != 11 || th.Base.Font != "default-serif-font" || th.Base.Color != "#222222" {
		t.Errorf("text: %+v", th.Base)
	}
	if th.Heading.Font != "default-sans-font" || th.Heading.Color != "#111111" || len(th.Heading.Levels) != 6 {
		t.Errorf("heading: %+v", th.Heading)
	}
	if th.Code.Font != "default-mono-font" || th.Code.Background != "#f3f3f3" {
		t.Errorf("code: %+v", th.Code)
	}
	if th.Code.Color != "#222222" {
		t.Errorf("the colour of code is that of the text it is in: %q", th.Code.Color)
	}
	if th.Admonition.Note != "#2b7bb9" || th.Admonition.Caution != "#8e44ad" {
		t.Errorf("admonition kinds: %+v", th.Admonition)
	}
	if th.Block.QuoteBar != "#bbbbbb" || th.Sidebar.Background == nil || *th.Sidebar.Background != "#f0f0f0" {
		t.Errorf("block: %+v, sidebar %+v", th.Block, th.Sidebar)
	}
	if th.Caption.Align != "center" || th.Image.Align != "center" || th.Image.Width != 100 {
		t.Errorf("image: %+v, caption %+v", th.Image, th.Caption)
	}
	if th.Footer.Recto.Center != "{page-number}" || th.Footer.Rule.Color != "#999999" {
		t.Errorf("footer: %+v", th.Footer)
	}
	if th.Resolved == nil || len(th.Resolved.Fonts) != 6 {
		t.Errorf("fonts: %+v", th.Resolved)
	}
}

func TestThemeOverridesAreKeyByKey(t *testing.T) {
	th, err := load([]byte(`
pdf:
  text:
    size: 12pt
  block:
    code:
      background: "#eeeeee"
    heading:
      levels:
        - { size: 30pt, leading: 36pt, space-before: 0pt, space-after: 10pt }
`))
	if err != nil {
		t.Fatal(err)
	}
	if th.Base.Size.SP.ToPT() != 12 || th.Base.Leading.SP.ToPT() != 15 {
		t.Errorf("the size is changed, the leading is not: %+v", th.Base)
	}
	if th.Code.Background != "#eeeeee" || th.Code.Size.SP.ToPT() != 9 {
		t.Errorf("code: %+v", th.Code)
	}
	if len(th.Heading.Levels) != 6 || th.Heading.Levels[0].Size.SP.ToPT() != 30 || th.Heading.Levels[5].Size.SP.ToPT() != 11 {
		t.Errorf("a short list of levels keeps the default ones it does not reach: %+v", th.Heading.Levels)
	}
}

func TestThemeInheritsByContainment(t *testing.T) {
	th, err := load([]byte("pdf:\n  text:\n    colour: \"#ff0000\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if th.Base.Color != "#ff0000" || th.Code.Color != "#ff0000" {
		t.Errorf("code takes the colour of the text: base %q, code %q", th.Base.Color, th.Code.Color)
	}
	if th.Heading.Color != "#111111" {
		t.Errorf("the heading sets its own colour: %q", th.Heading.Color)
	}
	th, err = load([]byte("pdf:\n  text:\n    font: default-sans-font\n  block:\n    code:\n      colour: \"#00ff00\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if th.Code.Color != "#00ff00" || th.Code.Font != "default-mono-font" {
		t.Errorf("an element's own values win: %+v", th.Code)
	}
}

func TestThemeNamedColoursAndFonts(t *testing.T) {
	th, err := load([]byte(`
colours:
  brand: "#00796b"
  default-text-colour: "#101010"
pdf:
  block:
    admonition:
      kinds:
        note: { colour: brand }
    quote:
      bar-colour: brand
  header:
    left: { font: default-sans-font, colour: brand }
`))
	if err != nil {
		t.Fatal(err)
	}
	if th.Admonition.Note != "#00796b" || th.Block.QuoteBar != "#00796b" {
		t.Errorf("a colour by name: note %q, quote %q", th.Admonition.Note, th.Block.QuoteBar)
	}
	if th.Base.Color != "#101010" {
		t.Errorf("a default colour changed by the theme changes what uses it: %q", th.Base.Color)
	}
	if th.Header.Left.Font != "default-sans-font" || th.Header.Left.Color == nil || *th.Header.Left.Color != "#00796b" {
		t.Errorf("zone: %+v", th.Header.Left)
	}
}

func TestThemeBritishAndAmericanSpelling(t *testing.T) {
	for _, key := range []string{"colour", "color"} {
		th, err := load([]byte("pdf:\n  block:\n    code:\n      " + key + ": \"#123456\"\n"))
		if err != nil {
			t.Fatalf("%s: %v", key, err)
		}
		if th.Code.Color != "#123456" {
			t.Errorf("%s: %q", key, th.Code.Color)
		}
	}
	_, err := load([]byte("pdf:\n  block:\n    code:\n      colour: \"#123456\"\n      color: \"#654321\"\n"))
	if err == nil || !strings.Contains(err.Error(), "colour") || !strings.Contains(err.Error(), "color") {
		t.Errorf("both spellings in one place: %v", err)
	}
}

func TestThemeErrors(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"old layout":        {"page:\n  size: A4\n", "old layout"},
		"old fonts":         {"fonts:\n  serif: Noto Serif\n", "old layout"},
		"unknown pdf key":   {"pdf:\n  paragraph: {}\n", "pdf.paragraph"},
		"unknown block key": {"pdf:\n  block:\n    boxes: {}\n", "pdf.block.boxes"},
		"unknown leaf":      {"pdf:\n  text:\n    sise: 12pt\n", "sise"},
		"unknown colour":    {"pdf:\n  block:\n    code:\n      background: nowhere\n", "nowhere"},
		"unknown font":      {"pdf:\n  text:\n    font: comic\n", "comic"},
		"bad colour value":  {"pdf:\n  text:\n    colour: \"#12\"\n", "colour"},
		"bad length":        {"pdf:\n  text:\n    size: big\n", "length"},
		"not a mapping":     {"pdf:\n  text: 3\n", "pdf.text"},
		"extends missing":   {"extends: ghost\n", "ghost"},
		"font zone unknown": {"pdf:\n  footer:\n    left: { font: comic }\n", "comic"},
	}
	for name, c := range cases {
		_, err := load([]byte(c.in))
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q does not mention %q", name, err, c.want)
		}
	}
}

func TestThemeErrorsHaveLines(t *testing.T) {
	_, err := load([]byte("pdf:\n  text:\n    size: 11pt\n  block:\n    code:\n      background: nowhere\n"))
	if err == nil || !strings.Contains(err.Error(), "line 6") {
		t.Errorf("want the line of the colour: %v", err)
	}
}

func TestThemeNamesItsMissingFont(t *testing.T) {
	// a theme file by path has no pack: its fonts have no files, and the
	// theme says which
	_, err := load([]byte("fonts:\n  mine: Mine.ttf\n"))
	if err != nil {
		t.Fatal(err) // loading the theme is fine; the font is missing at render time
	}
}

func TestThemeFontWithoutFileFallsBackToTheTextFont(t *testing.T) {
	theme := []byte("fonts:\n  mine: Mine.ttf\npdf:\n  block:\n    heading:\n      font: mine\n")
	d := &ast.Document{Blocks: ast.Blocks{&ast.Section{Level: 1, Title: txt("Heading"), Blocks: ast.Blocks{para("body")}}}}
	out, diags := renderDiagTheme(t, d, theme)
	if len(out) == 0 {
		t.Fatal("no output")
	}
	var got []string
	for _, dg := range diags {
		if dg.Code == "pdf.font" {
			got = append(got, dg.Message)
		}
	}
	if len(got) != 2 || !strings.Contains(got[0], "Mine.ttf") || !strings.Contains(got[1], "default-serif-font") {
		t.Errorf("want the missing file and the replacement named, got %q", got)
	}
}

func TestDefaultThemeFileRendersAsTheDefault(t *testing.T) {
	file := defaultThemeFile()
	if strings.Contains(string(file), "NotoSerif-Regular.ttf") {
		t.Error("the file to copy names font files it has no directory for")
	}
	a, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := load(file)
	if err != nil {
		t.Fatal(err)
	}
	a.Resolved, b.Resolved = nil, nil
	if !reflect.DeepEqual(a, b) {
		t.Error("the theme file to copy does not give the default theme")
	}
	if _, err := load([]byte("name: default\n")); err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Errorf("a theme cannot take the name of the built-in one: %v", err)
	}
}

func TestThemeSectionsOfElementsAreChecked(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"block not a mapping":   {"pdf:\n  block: 3\n", "pdf.block"},
		"element not a mapping": {"pdf:\n  block:\n    code: 3\n", "pdf.block.code"},
		"caption not a mapping": {"pdf:\n  block:\n    image:\n      caption: 3\n", "caption"},
		"kinds not a mapping":   {"pdf:\n  block:\n    admonition:\n      kinds: 3\n", "kinds"},
		"unknown kind":          {"pdf:\n  block:\n    admonition:\n      kinds:\n        danger: {colour: \"#ff0000\"}\n", "danger"},
		"kind without a colour": {"pdf:\n  block:\n    admonition:\n      kinds:\n        note: {size: 3pt}\n", "note"},
		"pdf unknown":           {"pdf:\n  chapter: {}\n", "chapter"},
	}
	for name, c := range cases {
		if _, err := load([]byte(c.in)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	th, err := load([]byte("pdf:\n  block:\n    quote:\n      bar-width: 4pt\n      border-width: 1pt\n    sidebar:\n      background: \"#abcdef\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if th.Block.QuoteBarWidth.SP.ToPT() != 4 || th.Quote.BorderWidth == nil || th.Block.SidebarBackground != "#abcdef" {
		t.Errorf("quote and sidebar: %+v %+v", th.Block, th.Quote)
	}
}

func TestCodeAndSidebarPadding(t *testing.T) {
	th, err := load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if th.codePadding().ToPT() != 6 || th.sidebarPadding() != th.Block.Padding.SP {
		t.Errorf("defaults: code %v, sidebar %v", th.codePadding(), th.sidebarPadding())
	}
	th, err = load([]byte("pdf:\n  block:\n    code:\n      padding: 2pt\n    sidebar:\n      padding: 12pt\n"))
	if err != nil {
		t.Fatal(err)
	}
	if th.codePadding().ToPT() != 2 || th.sidebarPadding().ToPT() != 12 {
		t.Errorf("set: code %v, sidebar %v", th.codePadding(), th.sidebarPadding())
	}
	for in, want := range map[string]string{"code:\n      padding: -1pt\n": "not a length", "sidebar:\n      padding: 400mm\n": "padding"} {
		if _, err := load([]byte("pdf:\n  block:\n    " + in)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
}
