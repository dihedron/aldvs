package pdf

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/typeset/frontend"
)

func TestFormatOptionsAreChecked(t *testing.T) {
	for _, bad := range []map[string]string{{"pdfa": "1b"}, {"pdfua": "2"}} {
		if _, err := renderTry(t, sampleDoc(1), bad); err == nil {
			t.Errorf("options %v: no error", bad)
		}
	}
	for _, ok := range []map[string]string{{"pdfa": "off", "pdfua": "off"}, {"pdfa": "3b"}, {"pdfua": "1"}} {
		if _, err := renderTry(t, sampleDoc(1), ok); err != nil {
			t.Errorf("options %v: %v", ok, err)
		}
	}
}

func TestPDFAClaimsItsConformance(t *testing.T) {
	b := renderDoc(t, sampleDoc(2), map[string]string{"pdfa": "3b", "compress": "false"}, nil)
	for _, want := range []string{"<pdfaid:part>3</pdfaid:part>", "<pdfaid:conformance>B</pdfaid:conformance>", "/OutputIntents"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("PDF/A file lacks %s", want)
		}
	}
	plain := renderDoc(t, sampleDoc(2), map[string]string{"compress": "false"}, nil)
	if bytes.Contains(plain, []byte("pdfaid:part")) {
		t.Error("a plain file claims PDF/A")
	}
}

func TestPDFUAHasAStructureTree(t *testing.T) {
	assets(t)
	d := imageDoc(map[string]string{"alt": "a red square"}, "A picture")
	d.Title = txt("The title")
	d.Blocks = append(d.Blocks, &ast.Section{Level: 1, Title: txt("Part"), Blocks: ast.Blocks{para("under it")}})
	b := renderDoc(t, d, map[string]string{"pdfua": "1", "compress": "false"}, nil)
	for _, want := range []string{"/StructTreeRoot", "/S /Document", "/S /H1", "/S /H2", "/S /P", "/S /Figure", "a red square", "/Marked true", "pdfuaid:part"} {
		if !bytes.Contains(b, []byte(want)) && !bytes.Contains(b, []byte(want[0:0]+compact(want))) {
			t.Errorf("PDF/UA file lacks %q", want)
		}
	}
	if bytes.Contains(renderDoc(t, d, map[string]string{"compress": "false"}, nil), []byte("/StructTreeRoot")) {
		t.Error("a plain file has a structure tree")
	}
}

// compact is s without spaces: the library writes either form.
func compact(s string) string { return string(bytes.ReplaceAll([]byte(s), []byte(" "), nil)) }

func TestListsAndTablesHaveTheirStructure(t *testing.T) {
	item := func(s string) *ast.ListItem { return &ast.ListItem{Blocks: ast.Blocks{para(s)}} }
	d := &ast.Document{Blocks: ast.Blocks{
		&ast.List{Variant: "ordered", Items: []*ast.ListItem{item("one"), item("two")}},
		&ast.List{Variant: "unordered", Items: []*ast.ListItem{item("a")}},
		&ast.List{Variant: "description", Items: []*ast.ListItem{{Terms: []ast.Inlines{txt("term")}, Blocks: ast.Blocks{para("def")}}}},
		&ast.Table{Header: []*ast.Row{row("H1", "H2")}, Body: []*ast.Row{row("a", "b")}},
	}}
	b := renderDoc(t, d, map[string]string{"pdfua": "1", "compress": "false"}, nil)
	for _, want := range []string{"/S /L", "/S /LI", "/S /LBody", "/S /Lbl", "/S /Table", "/S /TR", "/S /TH", "/S /TD", "/Decimal", "/Disc", "/Scope /Column"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the structure tree lacks %s", want)
		}
	}
}

func TestChecklistMarkersAreDrawn(t *testing.T) {
	yes, no := true, false
	d := &ast.Document{Blocks: ast.Blocks{&ast.List{Variant: "unordered", Items: []*ast.ListItem{
		{Checked: &yes, Blocks: ast.Blocks{para("done")}},
		{Checked: &no, Blocks: ast.Blocks{para("open")}},
	}}}}
	b := renderDoc(t, d, map[string]string{"compress": "false"}, nil)
	text := pdftotext(t, b)
	if !strings.Contains(text, "done") || strings.Contains(text, "[x]") || strings.Contains(text, "[ ]") {
		t.Errorf("checklist text:\n%s", text)
	}
	plain := renderDoc(t, &ast.Document{Blocks: ast.Blocks{&ast.List{Variant: "unordered", Items: []*ast.ListItem{{Blocks: ast.Blocks{para("done")}}}}}}, map[string]string{"compress": "false"}, nil)
	if bytes.Count(b, []byte(" re\n"))+bytes.Count(b, []byte(" c\n")) <= bytes.Count(plain, []byte(" re\n"))+bytes.Count(plain, []byte(" c\n")) {
		t.Error("no drawing for the checkboxes")
	}
}

func TestAudioAndVideoAreLines(t *testing.T) {
	mac := func(name, target string, attrs map[string]string) *ast.Macro {
		m := &ast.Macro{Name: name, Target: target}
		m.Attributes = attrs
		return m
	}
	d := &ast.Document{Blocks: ast.Blocks{
		mac("audio", "sounds/a.mp3", nil),
		mac("video", "rN5g", map[string]string{"poster": "youtube"}),
		mac("video", "76979871", map[string]string{"poster": "vimeo"}),
		mac("video", "https://example.org/v.mp4", nil),
	}}
	b, diags := renderDiag(t, d)
	text := pdftotext(t, b)
	for _, want := range []string{"Audio: a.mp3", "Video: https://www.youtube.com/watch?v=rN5g", "Video: https://vimeo.com/76979871", "Video: https://example.org/v.mp4"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	for _, dg := range diags {
		if dg.Code == "pdf.unsupported" {
			t.Errorf("unsupported: %s", dg.Message)
		}
	}
	if n := regexp.MustCompile(`/Subtype ?/Link`).FindAllIndex(renderDoc(t, d, map[string]string{"compress": "false"}, nil), -1); len(n) != 3 {
		t.Errorf("%d links, want 3", n)
	}
}

func TestABookHasATitlePageAndChaptersOnPages(t *testing.T) {
	d := &ast.Document{Title: txt("A Book"), Attributes: map[string]string{"doctype": "book", "toc": ""}, Blocks: ast.Blocks{
		sec(1, "One", "", para("first")), sec(1, "Two", "", para("second")),
	}}
	text := pdftotext(t, renderDoc(t, d, nil, nil))
	pages := strings.Split(strings.TrimRight(text, "\f"), "\f")
	if len(pages) != 4 { // title, contents, two chapters
		t.Fatalf("%d pages:\n%s", len(pages), text)
	}
	if !strings.Contains(pages[0], "A Book") || strings.Contains(pages[0], "first") || !strings.Contains(pages[1], "Table of Contents") ||
		!strings.Contains(pages[2], "first") || strings.Contains(pages[2], "second") || !strings.Contains(pages[3], "second") {
		t.Errorf("pages:\n%s", text)
	}
	d.Attributes = map[string]string{}
	if n := strings.Count(pdftotext(t, renderDoc(t, d, nil, nil)), "\f"); n != 1 {
		t.Errorf("an article has %d pages, want 1", n)
	}
}

func TestSpansAreWrittenForTheCells(t *testing.T) {
	wide := &ast.Cell{ColSpan: 2, Blocks: ast.Blocks{para("wide")}}
	tall := &ast.Cell{RowSpan: 2, Blocks: ast.Blocks{para("tall")}}
	tb := &ast.Table{Body: []*ast.Row{
		{Cells: []*ast.Cell{wide, {Blocks: ast.Blocks{para("c")}}}},
		{Cells: []*ast.Cell{tall, {Blocks: ast.Blocks{para("b")}}, {Blocks: ast.Blocks{para("c")}}}},
		row("b", "c"),
	}}
	b := renderDoc(t, tableDoc(tb), map[string]string{"pdfua": "1", "compress": "false"}, nil)
	for _, want := range []string{"/ColSpan 2", "/RowSpan 2"} {
		if !bytes.Contains(b, []byte(want)) {
			t.Errorf("the structure tree lacks %s", want)
		}
	}
	if n := bytes.Count(b, []byte("/S /TD")); n != 7 {
		t.Errorf("%d cells in the tree, want 7", n)
	}
}

func TestMarkRolesChooseTheLines(t *testing.T) {
	if got := markSettings(nil); got[frontend.SettingBackgroundColor] == nil {
		t.Error("a mark without a role is not highlighted")
	}
	got := markSettings([]string{"underline", "line-through", "custom"})
	want := frontend.TextDecorationUnderline | frontend.TextDecorationLineThrough
	if got[frontend.SettingTextDecorationLine] != want || got[frontend.SettingBackgroundColor] != nil {
		t.Errorf("underline and line-through: %v", got)
	}
	if got := markSettings([]string{"overline"}); got[frontend.SettingTextDecorationLine] != frontend.TextDecorationOverline {
		t.Errorf("overline: %v", got)
	}
	if got := markSettings([]string{"lead"}); len(got) != 0 {
		t.Errorf("an unknown role changes %v", got)
	}
}
