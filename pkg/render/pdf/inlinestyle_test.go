package pdf

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

const roleRed = "0.75 0.22 0.17 rg"

func word() ast.Inlines { return ast.Inlines{&ast.Text{Value: "word"}} }

func TestRolesOnEveryQuote(t *testing.T) {
	for name, mk := range map[string]func(roles ...string) ast.Inline{
		"strong":      func(r ...string) ast.Inline { return &ast.Strong{Roles: r, Content: word()} },
		"emphasis":    func(r ...string) ast.Inline { return &ast.Emphasis{Roles: r, Content: word()} },
		"superscript": func(r ...string) ast.Inline { return &ast.Superscript{Roles: r, Content: word()} },
		"subscript":   func(r ...string) ast.Inline { return &ast.Subscript{Roles: r, Content: word()} },
		"monospace":   func(r ...string) ast.Inline { return &ast.Monospace{Roles: r, Content: word()} },
	} {
		if bytes.Contains(rawPDF(t, inlineDoc(mk()), ""), []byte(roleRed)) {
			t.Errorf("%s: red without a role", name)
		}
		if !bytes.Contains(rawPDF(t, inlineDoc(mk("red")), ""), []byte(roleRed)) {
			t.Errorf("%s: the role red set no colour", name)
		}
	}
}

func TestLinksAndIconsTakeAttributes(t *testing.T) {
	link := func(attrs map[string]string) *ast.Document {
		return inlineDoc(&ast.Link{Target: "https://x.org", Content: word(), Attributes: attrs})
	}
	if bytes.Contains(rawPDF(t, link(nil), ""), []byte(roleRed)) {
		t.Fatal("a plain link is red")
	}
	for name, attrs := range map[string]map[string]string{
		"role": {"role": "red"}, "colour": {"colour": "red"}, "color": {"color": "red"},
	} {
		if !bytes.Contains(rawPDF(t, link(attrs), ""), []byte(roleRed)) {
			t.Errorf("%s: the link is not red", name)
		}
	}
	if !bytes.Contains(rawPDF(t, link(map[string]string{"color": "#ff0000"}), ""), []byte("1 0 0 rg")) {
		t.Error("a colour in hex is not used")
	}
	x := inlineDoc(&ast.Xref{Target: "a", Ref: "a", Content: word(), Attributes: map[string]string{"color": "red"}})
	if !bytes.Contains(rawPDF(t, x, ""), []byte(roleRed)) {
		t.Error("the reference is not red")
	}
	ic := inlineDoc(&ast.Icon{Name: "heart", Attributes: map[string]string{"color": "red"}})
	if !bytes.Contains(rawPDF(t, ic, ""), []byte(roleRed)) {
		t.Error("the icon is not red")
	}
	_, diags := renderDiagTheme(t, link(map[string]string{"color": "crimson", "font": "comic"}), nil)
	n := 0
	for _, d := range diags {
		if d.Code == "pdf.override" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d warnings for a bad colour and a bad font, want 2: %v", n, diags)
	}
}

func TestBlockRolesGiveBoldAndItalic(t *testing.T) {
	th := "pdf:\n  roles:\n    shout: {bold: true, italic: true}\n"
	para := func(roles ...string) *ast.Document {
		return &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{BlockMeta: ast.BlockMeta{Roles: roles}, Content: word()}}}
	}
	if bytes.Contains(rawPDF(t, para(), th), []byte("BoldItalic")) {
		t.Fatal("bold italic without the role")
	}
	if !bytes.Contains(rawPDF(t, para("shout"), th), []byte("BoldItalic")) {
		t.Error("the role gave the paragraph no bold italic")
	}
	// the look ends with the block
	two := &ast.Document{Blocks: ast.Blocks{para("shout").Blocks[0], para().Blocks[0]}}
	if got := pdftotext(t, rawPDF(t, two, th)); !strings.Contains(got, "word") {
		t.Errorf("text lost: %q", got)
	}
}

func TestUnsetCaptionsDropLabelAndNumber(t *testing.T) {
	tb := tableWith(nil).Blocks[0].(*ast.Table)
	tb.Title = word()
	doc := func(unset ...string) *ast.Document {
		d := &ast.Document{Blocks: ast.Blocks{tb}, Unset: unset}
		return d
	}
	if got := pdftotext(t, renderDoc(t, doc(), nil, nil)); !strings.Contains(got, "Table 1. word") {
		t.Fatalf("the caption: %q", got)
	}
	got := pdftotext(t, renderDoc(t, doc("table-caption"), nil, nil))
	if strings.Contains(got, "Table 1") || !strings.Contains(got, "word") {
		t.Errorf("an unset table-caption: %q", got)
	}
}

func TestSectionAttributesOverrideTheHeadingOnly(t *testing.T) {
	sec := func(attrs map[string]string, roles ...string) *ast.Document {
		s := &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Attributes: attrs, Roles: roles, Title: word()},
			Blocks: ast.Blocks{para("body"), &ast.Section{Level: 2, BlockMeta: ast.BlockMeta{Title: word()}}}}
		return &ast.Document{Blocks: ast.Blocks{s}}
	}
	count := func(d *ast.Document) int { return bytes.Count(rawPDF(t, d, ""), []byte("1 0 0 rg")) }
	if count(sec(nil)) != 0 {
		t.Fatal("red without an override")
	}
	if count(sec(map[string]string{"color": "#ff0000"})) != 1 {
		t.Error("the colour of the section is not on its title alone")
	}
	if !bytes.Contains(rawPDF(t, sec(nil, "red"), ""), []byte(roleRed)) {
		t.Error("the role red does not colour the title")
	}
}

func TestBuiltInLineRolesOnBlocksAndQuotes(t *testing.T) {
	plain := rawPDF(t, &ast.Document{Blocks: ast.Blocks{para("word")}}, "")
	block := &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{BlockMeta: ast.BlockMeta{Roles: []string{"underline"}}, Content: word()}}}
	quote := inlineDoc(&ast.Strong{Roles: []string{"line-through"}, Content: word()})
	bold := rawPDF(t, inlineDoc(&ast.Strong{Content: word()}), "")
	for name, c := range map[string]struct {
		d    *ast.Document
		same []byte
	}{"block": {block, plain}, "strong": {quote, bold}} {
		if bytes.Equal(rawPDF(t, c.d, ""), c.same) {
			t.Errorf("%s: the line role changed nothing", name)
		}
	}
}

func TestTransformFollowsTheLanguage(t *testing.T) {
	for _, tc := range []struct{ in, how, tag, want string }{
		{"dikkat", "uppercase", "tr", "DİKKAT"},
		{"dikkat", "uppercase", "tr-TR", "DİKKAT"},
		{"dikkat", "uppercase", "az", "DİKKAT"},
		{"dikkat", "uppercase", "en", "DIKKAT"},
		{"dikkat", "uppercase", "", "DIKKAT"},
		{"DİKKAT ISIK", "lowercase", "tr", "dikkat ısık"},
		{"Dikkat", "none", "tr", "Dikkat"},
	} {
		if got := transform(tc.in, tc.how, tc.tag); got != tc.want {
			t.Errorf("transform(%q, %s, %q) = %q, want %q", tc.in, tc.how, tc.tag, got, tc.want)
		}
	}
}

func TestCoverFit(t *testing.T) {
	if coverFit("a.png", "") != "contain" || coverFit("image:a.png[]", "") != "contain" || coverFit("image:a.png[ fit = Cover ]", "") != "cover" || coverFit(`image:a.png[x=1,fit="contain"]`, "cover") != "contain" {
		t.Error("coverFit")
	}
	assets(t)
	doc := func(v string) *ast.Document {
		return &ast.Document{Title: txt("T"), Attributes: map[string]string{"imagesdir": "img", "front-cover-image": v}, Blocks: ast.Blocks{para("body")}}
	}
	clips := func(v string) (int, []string) {
		out, diags := renderDocDiag(t, doc(v))
		var codes []string
		for _, d := range diags {
			codes = append(codes, d.Code)
		}
		return bytes.Count(out, []byte("re W n")), codes
	}
	if n, codes := clips("image:a.png[]"); n != 0 || len(codes) != 0 {
		t.Errorf("a contained cover clips %d times: %v", n, codes)
	}
	if n, codes := clips("image:a.png[fit=cover]"); n != 1 || len(codes) != 0 {
		t.Errorf("a covering cover clips %d times, want 1: %v", n, codes)
	}
	if n, codes := clips("image:a.png[fit=zoom]"); n != 0 || len(codes) != 1 {
		t.Errorf("an unknown fit: %d clips, %v", n, codes)
	}
}

func TestCoverFitFromTheTheme(t *testing.T) {
	assets(t)
	d := &ast.Document{Title: txt("T"), Attributes: map[string]string{"imagesdir": "img", "front-cover-image": "image:a.png[]"}, Blocks: ast.Blocks{para("body")}}
	if n := bytes.Count(rawPDF(t, d, "pdf:\n  page: {cover-fit: cover}\n"), []byte("re W n")); n != 1 {
		t.Errorf("a theme with cover-fit: cover clips %d times, want 1", n)
	}
	if n := bytes.Count(rawPDF(t, d, "pdf:\n  page: {cover-fit: contain}\n"), []byte("re W n")); n != 0 {
		t.Errorf("a theme with cover-fit: contain clips %d times", n)
	}
	if _, err := renderTry(t, d, nil, []byte("pdf:\n  page: {cover-fit: zoom}\n")); err == nil || !strings.Contains(err.Error(), "cover-fit") {
		t.Errorf("an unknown cover-fit is accepted: %v", err)
	}
}

// renderDocDiag renders d with an uncompressed stream and returns the file and
// the diagnostics.
func renderDocDiag(t *testing.T, d *ast.Document) ([]byte, []render.Diagnostic) {
	t.Helper()
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assetDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: d, Options: map[string]string{"compress": "false"}}, h); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dest, "document.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	return b, h.Diagnostics()
}

func TestLineStylesInTheTheme(t *testing.T) {
	for _, st := range []string{"solid", "dashed", "dotted", "dash-dot", "dash-dot-dot", "double", "Dashed"} {
		if _, err := load([]byte("pdf:\n  block:\n    border-style: " + st + "\n")); err != nil {
			t.Errorf("%s: %v", st, err)
		}
	}
	for _, y := range []string{"pdf:\n  block:\n    border-style: wavy\n", "pdf:\n  block:\n    table:\n      border-style: none\n", "pdf:\n  block:\n    sidebar:\n      border-style: 3\n"} {
		if _, err := load([]byte(y)); err == nil {
			t.Errorf("accepted: %q", y)
		}
	}
}

func boxWith(name string, attrs map[string]string) *ast.Document {
	return &ast.Document{Blocks: ast.Blocks{&ast.BlockNode{Name: name, BlockMeta: ast.BlockMeta{Attributes: attrs}, Blocks: ast.Blocks{para("inside")}}}}
}

func TestLineStylesAreDrawn(t *testing.T) {
	dashed := []byte("[3.000 2.000] 0 d 0 J") // 1pt line: the default width of an example
	for name, tc := range map[string]struct {
		doc   *ast.Document
		theme string
		want  string // "" says no dash pattern at all
	}{
		"solid is the default":     {boxWith("example", nil), "", ""},
		"a square box dashed":      {boxWith("example", map[string]string{"border-style": "dashed"}), "", "] 0 d 0 J"},
		"by the theme":             {boxWith("sidebar", nil), "pdf:\n  block:\n    sidebar:\n      border-style: dotted\n      border-width: 2pt\n", "[0.000 4.000] 0 d 1 J"},
		"by the group":             {boxWith("example", nil), "pdf:\n  block:\n    border-style: dotted\n", "] 0 d 1 J"},
		"rounded and dash-dot":     {boxWith("example", map[string]string{"border-style": "dash-dot", "radius": "8pt"}), "", "] 0 d 0 J"},
		"a table":                  {tableWith(map[string]string{"border-style": "dashed"}), "", "] 0 d 0 J"},
		"a listing":                {&ast.Document{Blocks: ast.Blocks{&ast.BlockNode{Name: "listing", Lines: "x := 1", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"border-style": "dashed", "border-width": "1pt"}}}}}, "", "] 0 d 0 J"},
		"a table with the theme":   {tableWith(nil), "pdf:\n  block:\n    table:\n      border-style: dotted\n", "] 0 d 1 J"},
		"the group of the table":   {tableWith(nil), "pdf:\n  block:\n    border-style: dotted\n", ""},
		"a solid override is back": {boxWith("example", map[string]string{"border-style": "solid"}), "pdf:\n  block:\n    border-style: dotted\n", ""},
	} {
		got := rawPDF(t, tc.doc, tc.theme)
		has := bytes.Contains(got, []byte("] 0 d "))
		if tc.want == "" && has {
			t.Errorf("%s: a dash pattern is drawn", name)
		}
		if tc.want != "" && !bytes.Contains(got, []byte(tc.want)) {
			t.Errorf("%s: no %q", name, tc.want)
		}
	}
	_ = dashed
}

func TestLineStyleOfAnImageAndABadOne(t *testing.T) {
	assets(t)
	img := &ast.Document{Blocks: ast.Blocks{&ast.Macro{Name: "image", Target: "a.png", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"border-width": "2pt", "border-colour": "red", "border-style": "dotted"}}}}, Attributes: map[string]string{"imagesdir": "img"}}
	if got, _ := renderDocDiag(t, img); !bytes.Contains(got, []byte("[0.000 4.000] 0 d 1 J")) {
		t.Error("a dotted frame on an image")
	}
	_, diags := renderDiagTheme(t, boxWith("example", map[string]string{"border-style": "wavy"}), nil)
	n := 0
	for _, d := range diags {
		if d.Code == "pdf.override" && strings.Contains(d.Message, "border-style") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d warnings for a bad style, want 1: %v", n, diags)
	}
}

// An abstract, a paragraph or an open block, is set in italics.
func TestTheAbstractIsItalic(t *testing.T) {
	plain := &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{Content: word()}}}
	if bytes.Contains(rawPDF(t, plain, ""), []byte("NotoSerif-Italic")) {
		t.Fatal("italic without an abstract")
	}
	for _, blk := range []ast.Block{
		&ast.Paragraph{BlockMeta: ast.BlockMeta{Style: "abstract"}, Content: word()},
		&ast.BlockNode{Name: "open", BlockMeta: ast.BlockMeta{Style: "abstract"}, Blocks: ast.Blocks{&ast.Paragraph{Content: word()}}},
	} {
		if !bytes.Contains(rawPDF(t, &ast.Document{Blocks: ast.Blocks{blk}}, ""), []byte("NotoSerif-Italic")) {
			t.Errorf("%T: the abstract is not italic", blk)
		}
	}
}
