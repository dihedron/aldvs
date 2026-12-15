package pdf

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

func lines(heights ...int) []flow.Block {
	var bs []flow.Block
	for _, h := range heights {
		vl := node.NewVList()
		vl.Height = bag.ScaledPoint(h)
		bs = append(bs, flow.Block{Content: vl})
	}
	return bs
}

func TestPackColumnsFillsInReadingOrderAndNeverLosesABlock(t *testing.T) {
	items := lines(10, 10, 10, 10, 10, 10, 10)
	pages := packColumns(items, 2, 30, 40)
	// first page: columns of 3; then 4 left: a page of columns of 4 (all in one column)
	var got []int
	for _, p := range pages {
		for _, c := range p {
			got = append(got, len(c))
		}
	}
	if fmt.Sprint(got) != "[3 3 1]" {
		t.Errorf("columns: %v", got)
	}
	// every item is placed once, whatever the heights
	for _, hs := range [][]int{{50, 5, 5}, {1}, {}, {5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}} {
		n := 0
		for _, p := range packColumns(lines(hs...), 3, 20, 20) {
			for _, c := range p {
				n += len(c)
			}
		}
		if n != len(hs) {
			t.Errorf("%v: %d blocks placed", hs, n)
		}
	}
}

func TestBalanceEvensTheLastPage(t *testing.T) {
	pages := packColumns(lines(10, 10, 10, 10, 10, 10), 2, 100, 100)
	if len(pages[0][0]) != 6 {
		t.Fatalf("before: %v", pages)
	}
	balance(pages, 2, 100, 100)
	if len(pages[0]) != 2 || len(pages[0][0]) != 3 || len(pages[0][1]) != 3 {
		t.Errorf("after: %d columns, %d and %d", len(pages[0]), len(pages[0][0]), len(pages[0][1]))
	}
	balance(nil, 2, 1, 1)
}

func TestAHeadLetterIsNotLeftAtTheFootOfAColumn(t *testing.T) {
	items := lines(10, 10, 10, 10)
	items[1].KeepWithNext = true
	pages := packColumns(items, 2, 20, 20)
	if len(pages[0][0]) != 1 {
		t.Errorf("first column has %d blocks: the head went with the next one", len(pages[0][0]))
	}
}

func indexDoc(n int) *ast.Document {
	d := &ast.Document{}
	for i := 0; i < n; i++ {
		d.Blocks = append(d.Blocks, &ast.Paragraph{Content: ast.Inlines{
			&ast.Text{Value: fmt.Sprintf("Paragraph %03d. ", i)},
			&ast.IndexTerm{Terms: []string{fmt.Sprintf("entry%03d", i)}},
		}})
	}
	d.Blocks = append(d.Blocks, &ast.Section{Level: 1, BlockMeta: ast.BlockMeta{Title: txt("Index"), Style: "index"}})
	return d
}

func TestTheIndexInTwoColumns(t *testing.T) {
	d := indexDoc(150)
	one := pdftotext(t, renderDoc(t, d, nil, nil))
	two := pdftotext(t, renderDoc(t, d, nil, []byte("pdf:\n  index:\n    columns: 2\n")))
	for i := 0; i < 150; i++ {
		if c := strings.Count(two, fmt.Sprintf("entry%03d,", i)); c != 1 {
			t.Fatalf("entry%03d appears %d times", i, c)
		}
	}
	if len(strings.Split(two, "\f")) >= len(strings.Split(one, "\f")) {
		t.Errorf("two columns take no fewer pages than one")
	}
	// side by side: some line of the index text has two entries
	both := false
	for _, l := range strings.Split(two, "\n") {
		if strings.Count(l, "entry") == 2 {
			both = true
		}
	}
	if !both {
		t.Error("no line has two entries: no columns")
	}
	// the same document with columns: 1 is what it was
	if again := pdftotext(t, renderDoc(t, d, nil, []byte("pdf:\n  index:\n    columns: 1\n"))); again != one {
		t.Error("columns: 1 changes the index")
	}
}

func TestIndexColumnsAreChecked(t *testing.T) {
	for _, bad := range []string{"columns: 0", "columns: 5", "column-gap: 100mm"} {
		if _, err := load([]byte("pdf:\n  index:\n    " + bad + "\n")); err == nil || !strings.Contains(err.Error(), "pdf.index") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// four columns on a narrow page are too narrow: one column and a warning
	d := indexDoc(5)
	b, err := renderTry(t, d, nil, []byte("pdf:\n  page:\n    size: 100mm x 150mm\n  index:\n    columns: 4\n    column-gap: 6mm\n"))
	if err != nil || len(b) == 0 {
		t.Fatalf("narrow: %v", err)
	}
}

func FuzzPackColumns(f *testing.F) {
	f.Add([]byte{10, 20, 30}, uint8(2), uint8(40))
	f.Fuzz(func(t *testing.T, hs []byte, n, h uint8) {
		cols := int(n%4) + 1
		items := make([]flow.Block, len(hs))
		for i, v := range hs {
			vl := node.NewVList()
			vl.Height = bag.ScaledPoint(v)
			items[i] = flow.Block{Content: vl, KeepWithNext: v%3 == 0}
		}
		first, full := bag.ScaledPoint(h)+1, bag.ScaledPoint(h)+1
		pages := packColumns(items, cols, first, full)
		balance(pages, cols, first, full)
		placed := 0
		for _, p := range pages {
			if len(p) > cols {
				t.Fatalf("%d columns on a page of %d", len(p), cols)
			}
			for _, c := range p {
				placed += len(c)
			}
		}
		if placed != len(items) {
			t.Fatalf("%d blocks placed of %d", placed, len(items))
		}
	})
}

func TestIndexColumnRuleRightToLeftAndMacro(t *testing.T) {
	d := indexDoc(60)
	ruled := rawPDF(t, d, "pdf:\n  index:\n    columns: 2\n    column-rule:\n      width: 1pt\n      color: \"#ff0000\"\n")
	plain := rawPDF(t, d, "pdf:\n  index:\n    columns: 2\n")
	if !bytes.Contains(ruled, []byte("1.0000 0.0000 0.0000 rg")) || bytes.Contains(plain, []byte("1.0000 0.0000 0.0000 rg")) {
		t.Error("the column rule is drawn only when asked for")
	}
	// the first entry is at the left in a left to right document, at the right in a right to left one
	side := func(attrs map[string]string) float64 {
		doc := indexDoc(60)
		doc.Attributes = attrs
		for _, w := range words(t, renderDoc(t, doc, nil, []byte("pdf:\n  index:\n    columns: 2\n"))) {
			if w.text == "entry000," {
				return w.x
			}
		}
		t.Fatal("no first entry")
		return 0
	}
	ltr, rtl := side(nil), side(map[string]string{"dir": "rtl"})
	if !(ltr < 200 && rtl > 200) { // the page is 595pt wide: the middle is 297
		t.Errorf("first entry at %.0f (ltr) and %.0f (rtl)", ltr, rtl)
	}
	// the macro is set in columns too
	m := &ast.Document{}
	m.Blocks = indexDoc(60).Blocks[:60]
	m.Blocks = append(m.Blocks, &ast.Macro{Name: "index"})
	text := pdftotext(t, renderDoc(t, m, nil, []byte("pdf:\n  index:\n    columns: 2\n")))
	both := false
	for _, l := range strings.Split(text, "\n") {
		if strings.Count(l, "entry") == 2 {
			both = true
		}
	}
	if !both {
		t.Error("the index macro is not in columns")
	}
}
