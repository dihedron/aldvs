package railroad

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

// dump writes an expression as kind(…): t"x" n x s"x" seq() alt() opt() rep<min>().
func dump(n *Node) string {
	list := func(ns []*Node) string {
		var out []string
		for _, c := range ns {
			out = append(out, dump(c))
		}
		return strings.Join(out, " ")
	}
	switch n.Kind {
	case Terminal:
		return "t" + strconv.Quote(n.Text)
	case NonTerminal:
		return n.Text
	case Special:
		return "s" + strconv.Quote(n.Text)
	case Sequence:
		return "seq(" + list(n.Items) + ")"
	case Choice:
		return "alt(" + list(n.Items) + ")"
	case Optional:
		return "opt(" + dump(n.Item) + ")"
	}
	return "rep" + strconv.Itoa(n.Min) + "(" + dump(n.Item) + ")"
}

func dumpGrammar(g *Grammar) string {
	var out []string
	for _, r := range g.Rules {
		out = append(out, r.Name+"="+dump(r.Def))
	}
	return g.Title + "|" + strings.Join(out, "; ")
}

// The outcomes mermaid.js 12.2.0 gives (probed in Chrome).
func TestParse(t *testing.T) {
	for _, c := range []struct{ id, src, want, err string }{
		{"railroad", "railroad-beta", "|", ""},
		{"railroad", "railroad-beta %% c\na = terminal('x') ;", "|a=t\"x\"", ""},
		{"railroad", "railroad-beta\nchoice = terminal(\"a\") ;", "", `expecting ID, got "choice"`},
		{"railroad", "railroad-beta\ntitle \"A \\\"B\\\"\"\naccTitle: t\naccDescr {\n d\n}\n/* c */\na = sequence(terminal(\"x\")) ;\nb = optional(special('s\\tq')) ;\n" +
			"c = choice(nonterminal(\"n\"), zeroOrMore(terminal(\"z\")), oneOrMore(terminal(\"o\"))) ;",
			"A \"B\"|a=t\"x\"; b=opt(s\"s\\tq\"); c=alt(n rep0(t\"z\") rep1(t\"o\"))", ""},
		{"railroad", "railroad-beta\na = terminal(x) ;", "", "expecting STRING"},
		{"railroad", "railroad-beta\na = foo(\"x\") ;", "", "expecting an expression"},
		{"railroadEbnf", "railroad-ebnf-beta\na ::= \"x\" , b | c ;", "|a=alt(seq(t\"x\" b) c)", ""},
		{"railroadEbnf", "railroad-ebnf-beta\na = ? letters ? ;\nb = x - y ;", "|a=s\"letters\"; b=seq(x t\"-\" y)", ""},
		{"railroadEbnf", "railroad-ebnf-beta\n(* c *) a = { b } [ c ] (d)+ e* ;", "|a=seq(rep0(b) opt(c) rep1(d) rep0(e))", ""},
		{"railroadEbnf", "railroad-ebnf-beta\na = sign? digit? ;", "|a=seq(sign s\"digit\")", ""},
		{"railroadEbnf", "railroad-ebnf-beta\na = b? ;", "|a=opt(b)", ""},
		{"railroadEbnf", "railroad-ebnf-beta\na = b,, c ;", "", "expecting a term"},
		{"railroadEbnf", "railroad-ebnf-beta\na = (b ;", "", `expecting ")"`},
		{"railroadAbnf", "railroad-abnf-beta\na = b ; comment\n", "", `expecting ";"`},
		{"railroadAbnf", "railroad-abnf-beta\ntitle 'Q'\na = *1 b 3c %x41-5A 2*3d *e [f] (g / \"h\") ;",
			"Q|a=seq(opt(b) rep3(c) t\"%x41-5A\" rep2(d) rep0(e) opt(f) alt(g t\"h\"))", ""},
		{"railroadAbnf", "railroad-abnf-beta\na = 99999999999999999999*b ;", "|a=rep9223372036854775807(b)", ""},
		{"railroadAbnf", "railroad-abnf-beta\na = ) ;", "", "expecting an element"},
		{"railroadPeg", "railroad-peg-beta\na <- &b c / . ;", "|a=alt(seq(s\"&b\" c) s\".\")", ""},
		{"railroadPeg", "railroad-peg-beta\n# c\na <- !(b c) !\"x\" !. d? e* f+ ;", "|a=seq(s\"!(...)\" s\"!\\\"x\\\"\" s\"!.\" opt(d) rep0(e) rep1(f))", ""},
		{"railroadPeg", "railroad-peg-betaX\na <- b ;", "", `expecting "railroad-peg-beta"`},
		{"railroadPeg", "railroad-peg-beta\na <- ;", "", "expecting an expression"},
		{"railroadPeg", "railroad-peg-beta\na b ;", "", `expecting "<-"`},
		{"railroadPeg", "railroad-peg-beta\na <- b @ ;", "", "unexpected character"},
	} {
		g, err := parsers[c.id](c.src)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%q: error %v, want %q", c.src, err, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: %v", c.src, err)
			continue
		}
		if got := dumpGrammar(g); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.src, got, c.want)
		}
	}
}

func TestDepth(t *testing.T) {
	deep := func(open, close string) string {
		return strings.Repeat(open, maxDepth+1) + "b" + strings.Repeat(close, maxDepth+1)
	}
	for id, src := range map[string]string{
		"railroad":     "railroad-beta\na = " + strings.Repeat("optional(", maxDepth+1) + "terminal(\"x\")" + strings.Repeat(")", maxDepth+1) + " ;",
		"railroadEbnf": "railroad-ebnf-beta\na = " + deep("(", ")") + " ;",
		"railroadAbnf": "railroad-abnf-beta\na = " + deep("[", "]") + " ;",
		"railroadPeg":  "railroad-peg-beta\na <- " + deep("(", ")") + " ;",
	} {
		if _, err := parsers[id](src); err == nil || !strings.Contains(err.Error(), "nested deeper") {
			t.Errorf("%s: %v", id, err)
		}
	}
}

type vars struct{ v *theme.Variables }

func (t vars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }

func TestRender(t *testing.T) {
	th, err := theme.Get("default", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := &diagram.Context{Config: config.Defaults(), Theme: vars{th}, Fonts: datatest.Fonts(t), Look: "classic"}
	files, _ := filepath.Glob("../../testdata/corpus/railroad/*.mmd")
	if len(files) == 0 {
		t.Fatal("no corpus")
	}
	ids := map[string]string{"railroad-beta": "railroad", "railroad-ebnf-beta": "railroadEbnf", "railroad-abnf-beta": "railroadAbnf", "railroad-peg-beta": "railroadPeg"}
	for _, f := range files {
		src, _ := os.ReadFile(f)
		head, _, _ := strings.Cut(string(src), "\n")
		g, err := parsers[ids[strings.TrimSpace(head)]](string(src))
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		if sc := draw(g, ctx); sc.ViewBox.W <= 0 || len(sc.Items) == 0 {
			t.Errorf("%s: empty drawing", f)
		}
	}
	// Mermaid's box for no rules; blank terminals measure nothing; the
	// railroad configuration overrides the theme, and a bad color is ignored.
	g, _ := parseRailroad("railroad-beta")
	if sc := draw(g, ctx); sc.ViewBox.W != 200 || sc.ViewBox.H != 100 || len(sc.Items) != 0 {
		t.Errorf("no rules: %+v", sc)
	}
	ctx.Config = config.Defaults().With(map[string]any{"railroad": map[string]any{"padding": 5.0, "terminalFill": "url(x)", "lineColor": "red", "fontFamily": "monospace"}})
	g, _ = parseEBNF("railroad-ebnf-beta\na = \" \" \"\" ;")
	sc := draw(g, ctx)
	if want := 2*5.0 + 2 + 20 + 20 + 10 + 10 + 10 + 5; sc.ViewBox.W < want {
		t.Errorf("blank terminals: %v", sc.ViewBox)
	}
}

func FuzzParse(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/corpus/railroad/*.mmd")
	for _, file := range files {
		src, _ := os.ReadFile(file)
		f.Add(string(src))
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 4096 {
			return
		}
		for _, parse := range parsers {
			_, _ = parse(src)
		}
	})
}
