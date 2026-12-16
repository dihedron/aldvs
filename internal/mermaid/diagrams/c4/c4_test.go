package c4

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

func TestParseCorpus(t *testing.T) {
	src, err := os.ReadFile("../../testdata/corpus/c4/01.mmd")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Parse(string(src), false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Type != "C4Context" || d.ShapeInRow != 3 || d.BoundaryInRow != 1 ||
		d.Title != "System Context diagram for Internet Banking System" {
		t.Errorf("diagram %q %d %d %q", d.Type, d.ShapeInRow, d.BoundaryInRow, d.Title)
	}
	parents := map[string]string{}
	for _, b := range d.Boundaries {
		parents[b.Alias] = b.ParentBoundary
	}
	for k, v := range map[string]string{"global": "", "b0": "global", "b1": "b0", "b2": "b1", "b3": "b1"} {
		if parents[k] != v {
			t.Errorf("boundary %s in %q, want %q", k, parents[k], v)
		}
	}
	if got := find(d.Boundaries, "b0").Text("type"); got != "ENTERPRISE" {
		t.Errorf("b0 type %q", got)
	}
	a := find(d.Elements, "customerA")
	if v, _ := a.Value("bgColor"); v != "grey" || a.Text("descr") == "" || a.ParentBoundary != "b0" {
		t.Errorf("customerA %+v", a)
	}
	if len(d.Rels) != 4 || d.Rels[0].Kind != "birel" || d.Rels[2].Text("techn") != "SMTP" {
		t.Errorf("rels %d", len(d.Rels))
	}
	if v, _ := d.Rels[2].Value("offsetX"); v != "-50" {
		t.Errorf("offsetX %q", v)
	}
}

func TestParse(t *testing.T) {
	for _, c := range []struct {
		name, src, err string
		check          func(*Diagram) string
	}{
		{"empty", "C4Context\n", "unexpected", nil},
		{"no arguments", "C4Context\nPerson()\n", "unexpected", nil},
		{"space before the arguments", "C4Context\nPerson (a, \"A\")\n", "unrecognized", nil},
		{"direction", "C4Context\nPerson(a, \"direction TB\")\n", "unexpected", nil},
		{"empty boundary", "C4Context\nBoundary(b, \"B\") {\n}\n", "unexpected", nil},
		{"brace on its own line", "C4Context\nBoundary(b, \"B\")\n{\nPerson(a, \"A\")\n}\n", "", nil},
		{"title then element", "C4Context\ntitle T\nPerson(a, \"A\")\n", "", func(d *Diagram) string {
			if d.Title != "T" {
				return d.Title
			}
			return ""
		}},
		// An unquoted last argument would take the ")" and what follows, up to
		// a comma ([^,]+), as in mermaid.js.
		{"unquoted last argument", "C4Context\nEnterprise_Boundary(b) {\nPerson(a, \"A\")\n}\n", "unexpected", nil},
		{"splice past the end", "C4Context\nEnterprise_Boundary(\"b\") {\nPerson(a, \"A\")\n}\n", "", func(d *Diagram) string {
			// splice(2, 0, "ENTERPRISE") on [b] appends: the label.
			if b := find(d.Boundaries, "b"); b.Text("label") != "ENTERPRISE" || b.Text("type") != "system" {
				return b.Text("label") + "/" + b.Text("type")
			}
			return ""
		}},
		{"relation without a label", "C4Context\nPerson(a, \"A\")\nRel(a, a)\n", "", func(d *Diagram) string {
			if len(d.Rels) != 0 {
				return "kept"
			}
			return ""
		}},
		{"RelIndex", "C4Dynamic\nPerson(a, \"A\")\nPerson(b, \"B\")\nRelIndex(1, a, b, \"uses\")\n", "", func(d *Diagram) string {
			if len(d.Rels) != 1 || d.Rels[0].From != "a" || d.Rels[0].Text("label") != "uses" {
				return "rel"
			}
			return ""
		}},
		{"keyed arguments", "C4Container\nContainer(c, \"C\", $techn=\"Go\", $descr=\"D\", $tags=\"db\")\n", "", func(d *Diagram) string {
			c := d.Elements[0]
			if c.Text("techn") != "Go" || c.Text("descr") != "D" || nodeShape(c) != "cylinder" || stereotype(c) != "[Container: Go]" {
				return c.Text("techn") + "/" + c.Text("descr") + "/" + nodeShape(c)
			}
			return ""
		}},
		{"layout", "C4Context\nUpdateLayoutConfig($c4ShapeInRow=\"x\", $c4BoundaryInRow=\"0\")\n", "", func(d *Diagram) string {
			if d.ShapeInRow != 4 || d.BoundaryInRow != 2 {
				return "changed"
			}
			return ""
		}},
		{"deployment", "C4Deployment\nDeployment_Node(n, \"N\", \"T\", \"D\") {\nContainer(c, \"C\")\n}\n", "", func(d *Diagram) string {
			n := find(d.Boundaries, "n")
			if n.NodeType != "node" || n.Text("type") != "T" || n.Text("descr") != "D" {
				return "node"
			}
			return ""
		}},
	} {
		d, err := Parse(c.src, false)
		switch {
		case c.err != "":
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: error %v, want %q", c.name, err, c.err)
			}
		case err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.check != nil:
			if msg := c.check(d); msg != "" {
				t.Errorf("%s: %s", c.name, msg)
			}
		}
	}
}

func TestParseInt(t *testing.T) {
	for s, want := range map[string]int{" 12px": 12, "-5": -5, "+3": 3} {
		if n, ok := parseInt(s); !ok || n != want {
			t.Errorf("parseInt(%q) = %d %v", s, n, ok)
		}
	}
	if _, ok := parseInt("x1"); ok {
		t.Error("parseInt(x1) ok")
	}
}

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func context(t *testing.T) *diagram.Context {
	th, err := theme.Get("default", nil)
	if err != nil {
		t.Fatal(err)
	}
	return &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "classic"}
}

func TestRender(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/corpus/c4/*.mmd")
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	ctx := context(t)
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
	if _, err := Render("C4Context\nPerson(a, \"A\")\nRel(a, nobody, \"x\")\n", ctx); err == nil ||
		!strings.Contains(err.Error(), "no such element") {
		t.Errorf("unknown relation end: %v", err)
	}
	// The rows break at four shapes, and a boundary's relation meets its box.
	sc, err := Render("C4Context\nBoundary(b, \"B\", \"T\", \"descr\") {\nPerson(a, \"A\")\nPerson(c, \"C\")\n}\n"+
		"System(s, \"S\")\nRel(s, b, \"r\", \"t\")\nRel_Back(a, s, \"x\")\nUpdateElementStyle(b, $bgColor=\"red\", $borderColor=\"blue\")\n"+
		"UpdateRelStyle(s, b, $textColor=\"red\", $lineColor=\"red\", $offsetX=\"5\", $offsetY=\"oops\")\n", ctx)
	if err != nil || len(sc.Items) == 0 {
		t.Errorf("relations: %v", err)
	}
}

func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/corpus/c4/*.mmd")
	for _, file := range files {
		src, _ := os.ReadFile(file)
		f.Add(string(src))
	}
	f.Add("C4Context\nBoundary(b, \"B\") {\nPerson(a, \"A\", $x=\"1\")\n}\nRelIndex(1)\n")
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			return
		}
		_, _ = Parse(src, true)
	})
}
