package block

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

// ids are the ids of blocks, the spaces as "_".
func ids(bs []*Block) string {
	var out []string
	for _, b := range bs {
		id := b.ID
		if b.Type == "space" {
			id = "_"
		}
		if len(b.Children) > 0 {
			id += "(" + ids(b.Children) + ")"
		}
		out = append(out, id)
	}
	return strings.Join(out, " ")
}

func TestParse(t *testing.T) {
	for _, c := range []struct {
		name, src, err string
		check          func(*Diagram) string
	}{
		{"empty", "block\n", "unexpected end of input", nil},
		{"no header", "a b\n", "unexpected", nil},
		{"empty block", "block\n  block\n  end\n", "unexpected end", nil},
		{"end at the top", "block\n  a\nend\n", "unexpected end", nil},
		{"unclosed block", "block\n  block\n  a\n", "unexpected end of input", nil},
		{"markdown", "block\n  a[\"`md`\"]\n", "unsupported", nil},
		{"accTitle", "block\n  accTitle: x\n  a\n", "unsupported", nil},
		{"arrow without direction", "block\n  a<[\"L\"]>()\n", "unexpected", nil},
		{"size after a link", "block\n  a --> b:2\n", "unexpected size", nil},
		{"chained links", "block\n  a --> b --> c\n", "chained", nil},
		{"link naming a block", "block\n  block:g --> b\n  a\n  end\n", "a link cannot name a block", nil},
		{"style for nobody", "block\n  style X fill:#f00\n", "unknown block", nil},
		{"too wide", "block\n  a:1001\n", "wider than", nil},
		{"wide space", "block\n  space:1001\n", "wider than", nil},
		{"columns overflow", "block\n  columns 99999999999999999999\n  a\n", "columns", nil},
		{"grid", "block\n  columns 3\n  a[\"A\"] b:2 space:2 c\n", "", func(d *Diagram) string {
			if got := ids(d.Root.Children); got != "a b _ _ c" {
				return got
			}
			if d.Root.columns() != 3 || d.Blocks["a"].Label != "A" || d.Blocks["a"].Type != "square" ||
				d.Blocks["b"].span() != 2 || d.Blocks["c"].Label != "c" {
				return "blocks"
			}
			return ""
		}},
		{"nested", "block\n  block:g:2\n    columns auto\n    a\n    block\n      b\n    end\n  end\n", "", func(d *Diagram) string {
			if got := ids(d.Root.Children); got != "g(a block-1(b))" {
				return got
			}
			g := d.Blocks["g"]
			if g.Type != "composite" || g.span() != 2 || g.columns() != -1 || *g.ColorIndex != 0 || g.Label != "" {
				return "g"
			}
			return ""
		}},
		{"links", "block\n  A space B\n  A-- \"X\" -->B\n  A ==> B\n  B -.- A\n  A <--> B\n  A --x B\n", "", func(d *Diagram) string {
			if len(d.Edges) != 5 || ids(d.Root.Children) != "A _ B" {
				return ids(d.Edges)
			}
			e := d.Edges[0]
			if e.ID != "1-A-B" || e.Label != "X" || e.ArrowEnd != "arrow_point" || e.ArrowStart != "arrow_open" {
				return "first"
			}
			if d.Edges[1].ID != "2-A-B" || d.Edges[1].Thickness != "thick" || d.Edges[2].Pattern != "dotted" ||
				d.Edges[2].ArrowEnd != "" || d.Edges[3].ArrowStart != "arrow_point" ||
				d.Edges[4].ArrowEnd != "arrow_cross" {
				return "others"
			}
			return ""
		}},
		{"link declares", "block\n  a(\"Start\") --> b\n", "", func(d *Diagram) string {
			if ids(d.Root.Children) != "a b" || d.Blocks["a"].Type != "round" || d.Blocks["a"].span() != 1 {
				return ids(d.Root.Children)
			}
			return ""
		}},
		{"named again", "block\n  a b\n  a((\"A\")) --> b\n", "", func(d *Diagram) string {
			if ids(d.Root.Children) != "a b" || d.Blocks["a"].Type != "circle" || d.Blocks["a"].Label != "A" {
				return ids(d.Root.Children)
			}
			return ""
		}},
		{"shapes", "block\n  a[[\"x\"]] b[(\"x\")] c(((\"x\"))) d[/\"x\"/] e[\\\"x\"\\] f[/\"x\"\\] g[\\\"x\"/]\n" +
			"  h{\"x\"} i{{\"x\"}} j([\"x\"]) k>\"x\"] l<[\"x\"]>(x, down)\n", "", func(d *Diagram) string {
			want := map[string]string{
				"a": "subroutine", "b": "cylinder", "c": "doublecircle", "d": "lean_right", "e": "lean_left",
				"f": "trapezoid", "g": "inv_trapezoid", "h": "diamond", "i": "hexagon", "j": "stadium",
				"k": "rect_left_inv_arrow", "l": "block_arrow",
			}
			for id, typ := range want {
				if got := d.Blocks[id].Type; got != typ {
					return id + " " + got
				}
			}
			if strings.Join(d.Blocks["l"].Directions, ",") != "x,down" {
				return "directions"
			}
			return ""
		}},
		{"classes and styles", "block\n  A B\n  classDef blue fill:#00f;,stroke:#333\n  class A,B blue\n" +
			"  class C blue\n  style B fill:#bbf,stroke:#f66\n  accDescr {\n  }\n", "", func(d *Diagram) string {
			if strings.Join(d.Classes["blue"], "|") != "fill:#00f|stroke:#333" {
				return strings.Join(d.Classes["blue"], "|")
			}
			if len(d.Blocks["A"].Classes) != 1 || d.Blocks["C"].Type != "na" ||
				strings.Join(d.Blocks["B"].Styles, "|") != "fill:#bbf|stroke:#f66" {
				return "applied"
			}
			return ""
		}},
		{"a class before its block hides it", "block\n  class A foo\n  A\n", "", func(d *Diagram) string {
			return ids(d.Root.Children)
		}},
		{"invisible link is a block", "block\n  a ~~~ b\n", "", func(d *Diagram) string {
			if got := ids(d.Root.Children); got != "a ~~~ b" {
				return got
			}
			return ""
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d, err := Parse(c.src)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("error %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if msg := c.check(d); msg != "" {
				t.Error(msg)
			}
		})
	}
}

func TestLayout(t *testing.T) {
	// Three columns of 40 by 20 blocks, padding 8: b spans two, the space
	// and c wrap to the second row; the rows centre on the root.
	d, err := Parse("block\n  columns 3\n  a b:2 space c\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range d.Root.Children {
		b.size = &size{w: 40 * float64(b.span()), h: 20}
	}
	setSizes(d.Root, 0, 0, 8)
	if err := layoutBlocks(d.Root, 8); err != nil {
		t.Fatal(err)
	}
	if s := d.Root.size; s.w != 3*48+8 || s.h != 2*28+8 {
		t.Errorf("root %+v", *s)
	}
	for id, want := range map[string]size{"a": {40, 20, 20, -14}, "b": {88, 20, 92, -14}, "c": {40, 20, 68, 14}} {
		if got := *d.Blocks[id].size; got != want {
			t.Errorf("%s %+v, want %+v", id, got, want)
		}
	}
	d, _ = Parse("block\n  columns 0\n  a\n")
	d.Root.Children[0].size = &size{w: 1, h: 1}
	if err := layoutBlocks(d.Root, 8); err == nil || !strings.Contains(err.Error(), "Columns") {
		t.Errorf("columns 0: %v", err)
	}
}

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func context(t *testing.T, name string) *diagram.Context {
	th, err := theme.Get(name, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "classic"}
}

func TestRender(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/corpus/block/*.mmd")
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	ctx := context(t, "default")
	for _, f := range files {
		src, _ := os.ReadFile(f)
		doc, err := config.Preprocess(string(src))
		if err != nil {
			t.Fatal(err)
		}
		sc, err := Render(doc.Code, ctx)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if sc.ViewBox.W <= 0 || sc.ViewBox.H <= 0 || len(sc.Items) == 0 {
			t.Errorf("%s: empty drawing %+v", f, sc.ViewBox)
		}
	}
	// Color themes paint each composite with its palette slot.
	if _, err := Render("block\n  block:g\n    a\n  end\n", context(t, "neo")); err != nil {
		t.Error(err)
	}
	if _, err := Render("block\n  columns 0\n  a\n", ctx); err == nil {
		t.Error("columns 0 drawn")
	}
	if _, err := Render("block\n", ctx); err == nil {
		t.Error("empty diagram drawn")
	}
}

func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/corpus/block/*.mmd")
	for _, file := range files {
		src, _ := os.ReadFile(file)
		f.Add(string(src))
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			return
		}
		_, _ = Parse(src)
	})
}
