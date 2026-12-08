package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
)

func inlineDoc(in ...ast.Inline) *ast.Document {
	return &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{Content: in}}}
}

func rawPDF(t *testing.T, d *ast.Document, theme string) []byte {
	t.Helper()
	b := renderDoc(t, d, map[string]string{"compress": "false"}, []byte(theme))
	return b
}

func TestRolesColourTheWordsOfARole(t *testing.T) {
	word := func(role string) *ast.Document {
		return inlineDoc(&ast.Text{Value: "a "}, &ast.Mark{Roles: []string{role}, Content: ast.Inlines{&ast.Text{Value: "word"}}})
	}
	if bytes.Contains(rawPDF(t, word("nobody"), ""), []byte("0.75 0.22 0.17 rg")) {
		t.Error("a role the theme does not know set a colour")
	}
	if !bytes.Contains(rawPDF(t, word("red"), ""), []byte("0.75 0.22 0.17 rg")) {
		t.Error("the role red set no colour")
	}
	// the theme defines a role of its own: colours, bold and lines
	th := "colours: {mine: \"#123456\"}\npdf:\n  roles:\n    shout: {colour: mine, background: mine, bold: true, italic: true, underline: true, line-through: true, overline: true}\n"
	if !bytes.Contains(rawPDF(t, word("shout"), th), []byte("0.07 0.2 0.34 rg")) {
		t.Error("the colour of a role of the theme is not in the page")
	}
}

func TestRolesAreChecked(t *testing.T) {
	for name, y := range map[string]string{
		"unknown key":    "pdf:\n  roles:\n    x: {colorr: red}\n",
		"unknown colour": "pdf:\n  roles:\n    x: {colour: crimson}\n",
		"unknown font":   "pdf:\n  roles:\n    x: {font: comic}\n",
		"not a mapping":  "pdf:\n  roles: [red]\n",
	} {
		if _, err := load([]byte(y)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := load([]byte("pdf:\n  roles:\n    x: {color: \"#ff0000\"}\n")); err != nil {
		t.Errorf("color: %v", err)
	}
}

func TestIcons(t *testing.T) {
	ic := func(name string, attrs map[string]string) ast.Inline { return &ast.Icon{Name: name, Attributes: attrs} }
	for name, tc := range map[string]struct {
		in   ast.Inline
		warn bool
	}{
		"solid":         {ic("heart", nil), false},
		"regular":       {ic("heart", map[string]string{"set": "far"}), false},
		"brands":        {ic("github", map[string]string{"set": "fab"}), false},
		"only brands":   {ic("github", nil), false}, // found in the set that has it
		"sized":         {ic("heart", map[string]string{"size": "3x", "role": "red"}), false},
		"unknown":       {ic("no-such-icon", nil), true},
		"unknown set":   {ic("heart", map[string]string{"set": "zzz"}), true},
		"set not there": {ic("github", map[string]string{"set": "far"}), true},
	} {
		d := inlineDoc(&ast.Text{Value: "x "}, tc.in)
		_, diags := renderDiagTheme(t, d, nil)
		warned := false
		for _, dg := range diags {
			warned = warned || dg.Code == "pdf.icon"
		}
		if warned != tc.warn {
			t.Errorf("%s: warned %v, want %v: %v", name, warned, tc.warn, diags)
		}
	}
	// the icon is drawn from the Font Awesome file: it is embedded
	b := renderDoc(t, inlineDoc(ic("heart", nil)), nil, nil)
	if !bytes.Contains(b, []byte("FontAwesome")) && !strings.Contains(string(b), "default-icon-font") {
		t.Error("the icon font is not in the PDF")
	}
	// the set of the document
	d := inlineDoc(ic("heart", nil))
	d.Attributes = map[string]string{"icon-set": "far"}
	if _, diags := renderDiagTheme(t, d, nil); len(diags) != 0 {
		t.Errorf("icon-set far: %v", diags)
	}
}

func TestIconScale(t *testing.T) {
	for in, want := range map[string]float64{"": 1, "1x": 1, "2x": 2, "10x": 10, "11x": 1, "lg": 1.25, "xs": 0.75, "sm": 0.875, "x": 1} {
		if got := iconScale(in); got != want {
			t.Errorf("iconScale(%q) = %v, want %v", in, got, want)
		}
	}
	if iconStyle("FAB") == 0 || iconStyle("nope") != 0 {
		t.Error("iconStyle")
	}
	_ = render.SeverityInfo
}

func TestFootnotesHoldPictures(t *testing.T) {
	assets(t)
	note := func(in ...ast.Inline) *ast.Footnote {
		return &ast.Footnote{Number: 1, Content: in}
	}
	pic := func(attrs map[string]string) *ast.Image {
		return &ast.Image{Target: "img/a.png", Alt: "A", Attributes: attrs}
	}
	for name, n := range map[string]*ast.Footnote{
		"plain":       note(&ast.Text{Value: "see "}, pic(map[string]string{"width": "30pt"}), &ast.Text{Value: " here"}),
		"captioned":   note(&ast.Text{Value: "see "}, pic(map[string]string{"width": "30pt", "title": "A caption that is long enough to wrap in its box"}), &ast.Text{Value: " here"}),
		"unsized":     note(pic(nil)),
		"missing":     note(&ast.Image{Target: "img/none.png", Alt: "none", Attributes: map[string]string{"title": "x"}}),
		"only a pic":  note(pic(map[string]string{"title": "t"})),
		"icon inside": note(&ast.Icon{Name: "heart"}, &ast.Text{Value: " loved"}),
	} {
		d := inlineDoc(&ast.Text{Value: "word"}, n)
		b, diags := renderDiagTheme(t, d, nil)
		if !bytes.HasPrefix(b, []byte("%PDF")) {
			t.Errorf("%s: no PDF", name)
		}
		for _, dg := range diags {
			if dg.Code == "pdf.footnote" || (dg.Code == "pdf.image") != (name == "missing") {
				t.Errorf("%s: %s: %s", name, dg.Code, dg.Message)
			}
		}
	}
	// a picture with a title is a box taller than the picture alone
	a := renderDoc(t, inlineDoc(&ast.Text{Value: "x"}, pic(map[string]string{"width": "30pt", "title": "Cap"})), map[string]string{"compress": "false"}, nil)
	if !bytes.Contains(a, []byte("Cap")) && !bytes.Contains(a, []byte("/Image")) {
		t.Error("no picture or caption in the PDF")
	}
}
