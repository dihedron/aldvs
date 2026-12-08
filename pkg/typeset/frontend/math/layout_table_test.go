package math

import (
	"testing"

	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/node"
)

func TestPhantomKeepsRoomDrawsNothing(t *testing.T) {
	fnt := loadMathFont(t)
	x := Ord(glyphFor(t, fnt, 'x'))
	plain, err := InlineMath(fnt, x)
	if err != nil {
		t.Fatal(err)
	}
	ph, err := InlineMath(fnt, &Phantom{Items: []MathItem{Ord(glyphFor(t, fnt, 'x'))}})
	if err != nil {
		t.Fatal(err)
	}
	if ph.Width != plain.Width || ph.Height != plain.Height || ph.Depth != plain.Depth {
		t.Errorf("phantom box %v/%v/%v, want %v/%v/%v", ph.Width, ph.Height, ph.Depth, plain.Width, plain.Height, plain.Depth)
	}
	if firstGlyph(ph) != nil {
		t.Error("a phantom drew a glyph")
	}
}

func TestEncloseBox(t *testing.T) {
	fnt := loadMathFont(t)
	body, err := InlineMath(fnt, Ord(glyphFor(t, fnt, 'x')))
	if err != nil {
		t.Fatal(err)
	}
	box, err := InlineMath(fnt, &Enclose{Notation: NotationBox, Items: []MathItem{Ord(glyphFor(t, fnt, 'x'))}})
	if err != nil {
		t.Fatal(err)
	}
	if box.Width <= body.Width || box.Height <= body.Height || box.Depth <= body.Depth {
		t.Errorf("box %v/%v/%v not bigger than body %v/%v/%v", box.Width, box.Height, box.Depth, body.Width, body.Height, body.Depth)
	}
	if firstGlyph(box) == nil {
		t.Error("the body is missing from the box")
	}
	// Each side grows by the same amount.
	grow := box.Width - body.Width
	if box.Height-body.Height != grow/2 || box.Depth-body.Depth != grow/2 {
		t.Errorf("box grows %v wide but %v high and %v deep", grow, box.Height-body.Height, box.Depth-body.Depth)
	}
}

func TestEncloseNothingToDraw(t *testing.T) {
	fnt := loadMathFont(t)
	body, _ := InlineMath(fnt, Ord(glyphFor(t, fnt, 'x')))
	same, err := InlineMath(fnt, &Enclose{Items: []MathItem{Ord(glyphFor(t, fnt, 'x'))}})
	if err != nil {
		t.Fatal(err)
	}
	if same.Width != body.Width {
		t.Errorf("width %v, want %v", same.Width, body.Width)
	}
}

func TestEncloseUnderlineAndStrike(t *testing.T) {
	fnt := loadMathFont(t)
	body, _ := InlineMath(fnt, Ord(glyphFor(t, fnt, 'x')))
	under, err := InlineMath(fnt, &Enclose{Notation: NotationBottom, Items: []MathItem{Ord(glyphFor(t, fnt, 'x'))}})
	if err != nil {
		t.Fatal(err)
	}
	if under.Width != body.Width || under.Depth <= body.Depth || under.Height != body.Height {
		t.Errorf("underline box %v/%v/%v, body %v/%v/%v", under.Width, under.Height, under.Depth, body.Width, body.Height, body.Depth)
	}
	strike, err := InlineMath(fnt, &Enclose{Notation: NotationHorizontalStrike, Items: []MathItem{Ord(glyphFor(t, fnt, 'x'))}})
	if err != nil {
		t.Fatal(err)
	}
	if strike.Width != body.Width {
		t.Errorf("strike width %v, want %v", strike.Width, body.Width)
	}
}

func TestTableMatrix(t *testing.T) {
	fnt := loadMathFont(t)
	cell := func(r rune) []MathItem { return []MathItem{Ord(glyphFor(t, fnt, r))} }
	tab := &Table{Rows: [][][]MathItem{{cell('a'), cell('b')}, {cell('c'), cell('d')}}}
	hl, err := InlineMath(fnt, tab)
	if err != nil {
		t.Fatal(err)
	}
	wa, _ := InlineMath(fnt, Ord(glyphFor(t, fnt, 'a')))
	wb, _ := InlineMath(fnt, Ord(glyphFor(t, fnt, 'b')))
	wc, _ := InlineMath(fnt, Ord(glyphFor(t, fnt, 'c')))
	wd, _ := InlineMath(fnt, Ord(glyphFor(t, fnt, 'd')))
	col1, col2 := max(wa.Width, wc.Width), max(wb.Width, wd.Width)
	want := col1 + col2 + fnt.Size // one em between the columns
	if hl.Width != want {
		t.Errorf("width %v, want %v", hl.Width, want)
	}
	// Two rows of a strut each, with the gap between, centred on the axis.
	if hl.Height+hl.Depth < 2*fnt.Size*9/10 {
		t.Errorf("height+depth %v is less than two lines", hl.Height+hl.Depth)
	}
	if hl.Height <= hl.Depth {
		t.Errorf("the table is not centred above the baseline: %v over %v", hl.Height, hl.Depth)
	}
}

func TestTableAlignAndShortRow(t *testing.T) {
	fnt := loadMathFont(t)
	one := []MathItem{Ord(glyphFor(t, fnt, 'i'))}
	wide := []MathItem{Ord(glyphFor(t, fnt, 'W')), Ord(glyphFor(t, fnt, 'W'))}
	for _, a := range []Align{AlignLeft, AlignRight, AlignCenter} {
		tab := &Table{Align: []Align{a}, Rows: [][][]MathItem{{wide}, {one}, {}}}
		hl, err := InlineMath(fnt, tab)
		if err != nil {
			t.Fatal(err)
		}
		ww, _ := InlineMath(fnt, wide...)
		if hl.Width != ww.Width {
			t.Errorf("align %v: width %v, want %v", a, hl.Width, ww.Width)
		}
	}
	var empty bag.ScaledPoint
	hl, err := InlineMath(fnt, &Table{})
	if err != nil || hl.Width != empty {
		t.Errorf("empty table: %v, %v", hl.Width, err)
	}
}

func TestDiagonalStrikeIsDrawnAndKeepsTheBox(t *testing.T) {
	fnt := loadMathFont(t)
	g := glyphFor(t, fnt, 'x')
	plain, err := InlineMath(fnt, Ord(g))
	if err != nil {
		t.Fatal(err)
	}
	cut, err := InlineMath(fnt, &Enclose{Notation: NotationUpDiagonalStrike | NotationDownDiagonalStrike, Items: []MathItem{Ord(g)}})
	if err != nil {
		t.Fatal(err)
	}
	if cut.Width != plain.Width {
		t.Errorf("width %v, want %v", cut.Width, plain.Width)
	}
	n := 0
	walkAll(cut.List, func(x node.Node) {
		if r, ok := x.(*node.Rule); ok && r.Hide && r.Pre != "" {
			n++
		}
	})
	if n != 2 {
		t.Errorf("%d drawn lines, want 2", n)
	}
}
