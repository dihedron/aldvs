package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func TestTextAlignmentOfTheThemeAndOfRoles(t *testing.T) {
	line := func(roles []string, theme string, sectionRoles ...string) int {
		p := &ast.Paragraph{BlockMeta: ast.BlockMeta{Roles: roles}, Content: txt("SHORT")}
		blocks := ast.Blocks{para("REFERENCE LINE TO SET THE LEFT MARGIN AND ENOUGH WORDS TO FILL IT UP FOR A WIDTH"), p}
		if len(sectionRoles) > 0 {
			blocks = ast.Blocks{blocks[0], &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Roles: sectionRoles, Title: txt("T")}, Blocks: ast.Blocks{p}}}
		}
		out := pdftotext(t, renderDoc(t, &ast.Document{Blocks: blocks}, nil, []byte(theme)))
		return indentOf(out, "SHORT") - indentOf(out, "REFERENCE")
	}
	left, center, right := line(nil, "pdf:\n  text:\n    align: left\n"), line([]string{"text-center"}, ""), line([]string{"text-right"}, "")
	if left < 0 || left >= center || center >= right {
		t.Errorf("indents: left %d, center %d, right %d", left, center, right)
	}
	if got := line(nil, "pdf:\n  text:\n    align: center\n"); got != center {
		t.Errorf("a centered theme: %d, want %d", got, center)
	}
	if got := line([]string{"text-left"}, "pdf:\n  text:\n    align: right\n"); got != left {
		t.Errorf("text-left over a right-aligned theme: %d, want %d", got, left)
	}
	if got := line(nil, "", "text-right"); got != right {
		t.Errorf("a role on the section: %d, want %d", got, right)
	}
	if got := line([]string{"red", "text-center", "text-right"}, ""); got != right {
		t.Errorf("the last alignment role wins: %d, want %d", got, right)
	}
	if _, err := load([]byte("pdf:\n  text:\n    align: middle\n")); err == nil || !strings.Contains(err.Error(), "left, right, center or justify") {
		t.Errorf("a bad alignment: %v", err)
	}
}

func TestAPartOfTheThemeHasItsOwnFont(t *testing.T) {
	box := func(name string) *ast.Document {
		return &ast.Document{Blocks: ast.Blocks{&ast.BlockNode{Name: name, BlockMeta: ast.BlockMeta{Style: "NOTE"}, Blocks: ast.Blocks{para("text in a box")}}}}
	}
	titled := tableWith(nil).Blocks[0].(*ast.Table)
	titled.Title = txt("a caption")
	sans := "      font: default-sans-font\n"
	for name, c := range map[string]struct {
		doc   *ast.Document
		theme string
	}{
		"admonition": {box("admonition"), "    admonition:\n" + sans},
		"sidebar":    {box("sidebar"), "    sidebar:\n" + sans},
		"example":    {box("example"), "    example:\n" + sans},
		"quote":      {box("quote"), "    quote:\n" + sans},
		"table":      {tableWith(nil), "    table:\n" + sans},
		"caption":    {&ast.Document{Blocks: ast.Blocks{titled}}, "    image:\n      caption:\n  " + sans},
	} {
		if plain := string(rawPDF(t, c.doc, "")); strings.Contains(plain, "NotoSans") {
			t.Fatalf("%s: a sans font without the theme asking for it", name)
		}
		if got := string(rawPDF(t, c.doc, "pdf:\n  block:\n"+c.theme)); !strings.Contains(got, "NotoSans") {
			t.Errorf("%s: the font of the part is not used", name)
		}
	}
	if _, err := load([]byte("pdf:\n  block:\n    quote:\n      font: comic\n")); err == nil {
		t.Error("an unknown font is accepted")
	}
}
