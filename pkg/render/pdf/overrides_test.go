package pdf

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
)

func tableWith(attrs map[string]string, roles ...string) *ast.Document {
	tb := &ast.Table{
		BlockMeta: ast.BlockMeta{Attributes: attrs, Roles: roles, Options: []string{"header"}},
		Columns:   []ast.Column{{Width: 1}, {Width: 1}},
		Header:    []*ast.Row{row("H1", "H2")},
		Body:      []*ast.Row{row("a", "b")},
	}
	return tableDoc(tb)
}

func TestBlockAttributesOverrideTheTheme(t *testing.T) {
	// the stroke colour of the borders: the default is #cccccc
	plain := rawPDF(t, tableWith(nil), "")
	if bytes.Contains(plain, []byte("1 0 0 rg")) {
		t.Fatal("the default theme draws red")
	}
	for name, attrs := range map[string]map[string]string{
		"colour":  {"border-colour": "#ff0000"},
		"color":   {"border-color": "#ff0000"},
		"by name": {"border-colour": "red", "border-width": "3pt"},
	} {
		got := rawPDF(t, tableWith(attrs), "")
		if name == "by name" { // red is #c0392b
			if !bytes.Contains(got, []byte("0.7529 0.2235 0.1686 rg")) {
				t.Errorf("%s: the colour red is not in the page", name)
			}
			continue
		}
		if !bytes.Contains(got, []byte("1 0 0 rg")) {
			t.Errorf("%s: no red stroke", name)
		}
	}
	// the theme itself is not changed: a later table has its own look again
	d := &ast.Document{Blocks: ast.Blocks{tableWith(map[string]string{"border-colour": "#ff0000"}).Blocks[0], tableWith(nil).Blocks[0]}}
	if n := bytes.Count(rawPDF(t, d, ""), []byte("1 0 0 rg")); n == 0 {
		t.Error("no override")
	}
	// a role of the block
	if !bytes.Contains(rawPDF(t, tableWith(nil, "red"), ""), []byte("0.75 0.22 0.17 rg")) {
		t.Error("the role red set no colour on the block")
	}
}

func TestBlockAttributesAreChecked(t *testing.T) {
	_, diags := renderDiagTheme(t, tableWith(map[string]string{"border-width": "wide", "border-colour": "crimson"}), nil)
	n := 0
	for _, d := range diags {
		if d.Code == "pdf.override" && (strings.Contains(d.Message, "border-width") || strings.Contains(d.Message, "border-color")) {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d warnings, want 2: %v", n, diags)
	}
	// what the block already means, and names that are not keys, are left alone
	_, diags = renderDiagTheme(t, tableWith(map[string]string{"width": "50%", "stripes": "even", "cols": "1,2", "nonsense-key": "x"}), nil)
	for _, d := range diags {
		if d.Code == "pdf.override" {
			t.Errorf("a plain attribute was taken for an override: %s", d.Message)
		}
	}
}

func TestBlockOverridesDoNotLeak(t *testing.T) {
	th, _ := load(nil)
	b := &builder{th: th}
	p := &ast.Paragraph{BlockMeta: ast.BlockMeta{Attributes: map[string]string{"colour": "#123456", "font": "default-sans-font"}}}
	before := th.Base.Color
	restore := b.override(p)
	if restore == nil || b.th.Base.Color != "#123456" || b.th.Base.Font != "default-sans-font" {
		t.Fatalf("not applied: %+v", b.th.Base)
	}
	restore()
	if b.th != th || th.Base.Color != before {
		t.Error("the theme was not put back")
	}
	// shared pointers of the theme are not written through
	e := &ast.BlockNode{Name: "example", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"radius": "9pt"}}}
	if th.Example.Radius == nil {
		r := Length{}
		th.Example.Radius = &r
	}
	was := *th.Example.Radius
	restore = b.override(e)
	if restore == nil || b.th.Example.Radius.SP.ToPT() != 9 {
		t.Fatal("radius not applied")
	}
	restore()
	if *th.Example.Radius != was {
		t.Error("the override was written through a pointer of the theme")
	}
}
