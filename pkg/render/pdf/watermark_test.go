package pdf

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

func TestAWatermarkIsDrawnBehindThePage(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{para("one")}}
	opts := map[string]string{"compress": "false"}
	plain := renderDoc(t, d, opts, nil)
	marked := renderDoc(t, d, opts, []byte("pdf:\n  watermark:\n    text: DRAFT\n    colour: \"#4876fe\"\n    opacity: 0.2\n"))
	if len(marked) <= len(plain) {
		t.Fatalf("the watermark adds nothing: %d bytes against %d", len(marked), len(plain))
	}
	if !strings.Contains(string(marked), "/ca 0.2") {
		t.Error("the watermark has not the opacity of the theme")
	}
}

func TestAWatermarkNeedsText(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{para("one")}}
	opts := map[string]string{"compress": "false"}
	a := renderDoc(t, d, opts, nil)
	b := renderDoc(t, d, opts, []byte("pdf:\n  watermark:\n    size: 100pt\n"))
	if len(a) != len(b) {
		t.Errorf("a watermark with no text changed the page: %d against %d bytes", len(b), len(a))
	}
}

func TestTheHeaderRowsOfATableTakeTheirColour(t *testing.T) {
	tb := &ast.Table{
		Columns: []ast.Column{{Width: 1}, {Width: 1}},
		Header:  []*ast.Row{row("HEAD", "HEAD")},
		Body:    []*ast.Row{row("CELL", "CELL")},
	}
	opts := map[string]string{"compress": "false"}
	got := string(renderDoc(t, tableDoc(tb), opts, []byte("pdf:\n  block:\n    table:\n      header-background: \"#00208c\"\n      header-colour: \"#ffffff\"\n")))
	if !strings.Contains(got, "1 1 1 rg") {
		t.Error("the text of the header row is not white")
	}
	if strings.Contains(string(renderDoc(t, tableDoc(tb), opts, nil)), "1 1 1 rg") {
		t.Error("the default theme draws white text")
	}
}

func TestATableSizeOfTheThemeSetsTheCells(t *testing.T) {
	tb := &ast.Table{Columns: []ast.Column{{Width: 1}}, Body: []*ast.Row{row("CELL")}}
	opts := map[string]string{"compress": "false"}
	plain := biggestFont(renderDoc(t, tableDoc(tb), opts, nil))
	big := biggestFont(renderDoc(t, tableDoc(tb), opts, []byte("pdf:\n  block:\n    table:\n      size: 20pt\n      leading: 24pt\n")))
	if big < 20 || plain >= 20 {
		t.Errorf("the cells are set at %.1f, want 20 (the default sets %.1f)", big, plain)
	}
}

func TestTheLeadingOfACellIsSharedAboveAndBelowTheLine(t *testing.T) {
	tb := &ast.Table{Columns: []ast.Column{{Width: 1, VAlign: "middle"}}, Body: []*ast.Row{row("CELL")}}
	opts := map[string]string{"compress": "false"}
	// the drop of the baseline from the top line of the table
	drop := func(leading string) float64 {
		out := string(renderDoc(t, tableDoc(tb), opts, []byte("pdf:\n  block:\n    table:\n      size: 10pt\n      leading: "+leading+"\n")))
		base := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`).FindStringSubmatch(out)
		top := regexp.MustCompile(`1 0 0 1 [0-9.]+ ([0-9.]+) cm q`).FindStringSubmatch(out)
		if base == nil || top == nil {
			t.Fatalf("no text or border in %.200s", out)
		}
		b, _ := strconv.ParseFloat(base[1], 64)
		r, _ := strconv.ParseFloat(top[1], 64)
		return r - b
	}
	// 20pt more leading: half of it goes above the line, the rest below
	if got := drop("30pt") - drop("10pt"); got < 9 || got > 11 {
		t.Errorf("the text drops %.1fpt with 20pt more leading, want 10", got)
	}
}

func TestTheCapitalsOfACentredCellAreInTheMiddleOfIt(t *testing.T) {
	tb := &ast.Table{Columns: []ast.Column{{Width: 1, VAlign: "middle"}}, Body: []*ast.Row{row("CELL")}}
	out := string(renderDoc(t, tableDoc(tb), map[string]string{"compress": "false"}, []byte("pdf:\n  block:\n    table:\n      size: 10pt\n      leading: 16pt\n")))
	num := func(re string) float64 {
		m := regexp.MustCompile(re).FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("%s not found in %.300s", re, out)
		}
		v, _ := strconv.ParseFloat(m[1], 64)
		return v
	}
	base := num(`1 0 0 1 [0-9.]+ ([0-9.]+) Tm`)
	top := num(`1 0 0 1 [0-9.]+ ([0-9.]+) cm q`)
	height := num(`0 0 0\.5 ([0-9.]+) re`)
	above := top - 0.5 - (base + capHeight*10) // from the top line to the top of the capitals
	below := base - (top - 0.5 - height)       // from the baseline to the bottom line
	if d := above - below; d < -0.6 || d > 0.6 {
		t.Errorf("room over the capitals %.1fpt, under them %.1fpt", above, below)
	}
}

func TestTheTextColourOfATableComesFromTheTheme(t *testing.T) {
	tb := &ast.Table{Columns: []ast.Column{{Width: 1}}, Body: []*ast.Row{row("CELL")}}
	out := string(renderDoc(t, tableDoc(tb), map[string]string{"compress": "false"}, []byte("pdf:\n  block:\n    table:\n      colour: \"#002699\"\n")))
	if !strings.Contains(out, "0 0.15 0.6 rg") {
		t.Errorf("the cells are not drawn in the colour of the table: %.400s", out)
	}
}

func TestABackgroundImageIsDrawnBehindEveryPage(t *testing.T) {
	dir := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100" height="100"><circle cx="50" cy="50" r="40" fill="#4876fe"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "bg.svg"), []byte(svg), 0o600); err != nil {
		t.Fatal(err)
	}
	old := assetDir
	assetDir = dir
	t.Cleanup(func() { assetDir = old })
	doc := func(attrs map[string]string) *ast.Document {
		return &ast.Document{Attributes: attrs, Blocks: ast.Blocks{para("one")}}
	}
	plain, _ := renderDiag(t, doc(nil))
	for _, name := range []string{"background-image", "page-background-image"} {
		got, diags := renderDiag(t, doc(map[string]string{name: "image:bg.svg[]"}))
		if len(diags) != 0 {
			t.Errorf("%s: %v", name, diags)
		}
		if len(got) <= len(plain) {
			t.Errorf("%s adds nothing: %d bytes against %d", name, len(got), len(plain))
		}
	}
	_, diags := renderDiag(t, doc(map[string]string{"background-image": "image:missing.svg[]"}))
	if len(diags) != 1 || diags[0].Code != "pdf.image" {
		t.Errorf("a missing background image: %v", diags)
	}
}

func TestTheWatermarkIsSetInItsFont(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{para("one")}}
	opts := map[string]string{"compress": "false"}
	plain := string(renderDoc(t, d, opts, []byte("pdf:\n  watermark:\n    text: DRAFT\n")))
	mono := string(renderDoc(t, d, opts, []byte("pdf:\n  watermark:\n    text: DRAFT\n    font: default-mono-font\n")))
	if strings.Contains(plain, "NotoSansMono") || !strings.Contains(mono, "NotoSansMono") {
		t.Errorf("the font of the watermark is not the one of the theme: %v, %v", strings.Contains(plain, "NotoSansMono"), strings.Contains(mono, "NotoSansMono"))
	}
}

func TestTheLeadingUnderTheLastLineOfABoxIsTrimmed(t *testing.T) {
	line := node.NewHList()
	line.Height, line.Depth = 8*bag.Factor, 2*bag.Factor
	skip := node.NewGlue()
	skip.Width = 5 * bag.Factor
	skip.Attributes = node.H{"origin": "last lineskip"}
	inner := node.Vpack(node.InsertAfter(line, line, skip))
	outer := node.Vpack(inner)
	if got := outer.Height + outer.Depth; got != 15*bag.Factor {
		t.Fatalf("the box is %v high before, want 15pt", got)
	}
	trimLastLeading(outer)
	if got := outer.Height + outer.Depth; got != 10*bag.Factor {
		t.Errorf("the box is %v high after, want 10pt", got)
	}
}

func TestAListInACellIsNotLost(t *testing.T) {
	li := func(s string) *ast.ListItem { return &ast.ListItem{Blocks: ast.Blocks{para(s)}} }
	cellList := &ast.List{Variant: "unordered", Items: []*ast.ListItem{li("FIRSTITEM"), li("SECONDITEM")}}
	tb := &ast.Table{Columns: []ast.Column{{Width: 1}}, Body: []*ast.Row{{Cells: []*ast.Cell{{Blocks: ast.Blocks{cellList}}}}}}
	out := pdftotext(t, renderDoc(t, tableDoc(tb), nil, nil))
	if !strings.Contains(out, "FIRSTITEM") || !strings.Contains(out, "SECONDITEM") {
		t.Errorf("the items of the list are not in the cell: %q", out)
	}
}

func TestFootnotesAreAlignedLikeTheText(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	long := strings.Repeat("words of a footnote that is long enough to take several lines and show how they are set ", 6)
	d := &ast.Document{Blocks: ast.Blocks{&ast.Paragraph{Content: ast.Inlines{&ast.Text{Value: "body"}, &ast.Footnote{Number: 1, Content: txt(long)}}}}}
	// the spread of the right edges of the lines of the note, but its last
	spread := func(align string) float64 {
		f := filepath.Join(t.TempDir(), "x.pdf")
		if err := os.WriteFile(f, renderDoc(t, d, nil, []byte("pdf:\n  text:\n    align: "+align+"\n")), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command("pdftotext", "-bbox-layout", f, "-").Output()
		if err != nil {
			t.Skipf("this pdftotext has no -bbox-layout: %v", err)
		}
		var ends []float64
		for _, m := range regexp.MustCompile(`<line xMin="[0-9.]+" yMin="([0-9.]+)" xMax="([0-9.]+)"`).FindAllStringSubmatch(string(out), -1) {
			if y, _ := strconv.ParseFloat(m[1], 64); y > 300 { // the lines of the note, at the foot of the page
				x, _ := strconv.ParseFloat(m[2], 64)
				ends = append(ends, x)
			}
		}
		// the full lines are the ones that reach the right edge; the last is short
		lo, hi, n := 1e9, 0.0, 0
		for _, e := range ends {
			if e > 500 {
				lo, hi, n = min(lo, e), max(hi, e), n+1
			}
		}
		if n < 3 {
			t.Fatalf("%s: %d lines reach the right edge: %v", align, n, ends)
		}
		return hi - lo
	}
	if l, j := spread("left"), spread("justify"); j > 0.5 || l < 1.5 {
		t.Errorf("the lines of the note end %.1fpt apart when justified, %.1fpt when not", j, l)
	}
}

// TestABackgroundIsHeldOnce: the drawing of a background SVG and of the
// watermark is in the file once, as a form every page shows.
func TestABackgroundIsHeldOnce(t *testing.T) {
	dir := t.TempDir()
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100" height="100"><path d="M 10 10 L 90 10 L 50 77 Z" fill="#4876fe"/></svg>`
	if err := os.WriteFile(filepath.Join(dir, "bg.svg"), []byte(svg), 0o600); err != nil {
		t.Fatal(err)
	}
	old := assetDir
	assetDir = dir
	t.Cleanup(func() { assetDir = old })
	blocks := ast.Blocks{para("one")}
	for range 4 {
		blocks = append(blocks, &ast.Break{Variant: "page"}, para("more"))
	}
	d := &ast.Document{Attributes: map[string]string{"background-image": "image:bg.svg[]"}, Blocks: blocks}
	got := string(renderDoc(t, d, map[string]string{"compress": "false"},
		[]byte("pdf:\n  watermark:\n    text: DRAFT\n")))
	if n := strings.Count(got, "50 77 l"); n != 1 {
		t.Errorf("the background is drawn %d times, want once", n)
	}
	if forms := regexp.MustCompile(`/FmSVG\d+ Do`).FindAllString(got, -1); len(forms) != 10 {
		t.Errorf("%d forms shown, want a background and a watermark on 5 pages", len(forms))
	}
}

func TestAnOutlinedWatermark(t *testing.T) {
	d := &ast.Document{Blocks: ast.Blocks{para("one")}}
	got := string(renderDoc(t, d, map[string]string{"compress": "false"},
		[]byte("pdf:\n  watermark:\n    text: DRAFT\n    colour: \"#d0d0d0\"\n    opacity: 1\n    outline: 1.5pt\n")))
	for _, want := range []string{"1 Tr", "1.5 w"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q: the letters are not outlined", want)
		}
	}
}
