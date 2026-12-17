package railroad

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/langium"
)

// Kind is a node's kind in mermaid's railroad AST.
type Kind uint8

const (
	Terminal Kind = iota
	NonTerminal
	Special
	Sequence
	Choice
	Optional
	Repetition
)

// Node is an expression: Text is a terminal's value, a nonterminal's name
// or a special's text; Items a sequence's elements or a choice's
// alternatives; Item what an optional or a repetition holds, Min the
// repetition's least count.
type Node struct {
	Kind  Kind
	Text  string
	Items []*Node
	Item  *Node
	Min   int
}

// Rule is a named expression.
type Rule struct {
	Name string
	Def  *Node
}

// Grammar is a parsed diagram.
type Grammar struct {
	Title string
	Rules []Rule
}

// sequence and choice are mermaid's: a list of one is the item itself.
func sequence(items []*Node) *Node {
	if len(items) == 1 {
		return items[0]
	}
	return &Node{Kind: Sequence, Items: items}
}

func choice(items []*Node) *Node {
	if len(items) == 1 {
		return items[0]
	}
	return &Node{Kind: Choice, Items: items}
}

// parser reads tokens, and bounds the nesting of groups.
type parser struct {
	langium.Parser
	depth int
}

// maxDepth bounds the nesting of groups: parsing and layout recurse on it.
const maxDepth = 100

func (p *parser) enter() error {
	if p.depth++; p.depth > maxDepth {
		return fmt.Errorf("railroad: groups nested deeper than %d", maxDepth)
	}
	return nil
}

func (p *parser) leave() { p.depth-- }

// rules reads rule* up to the end: name, the definition operator, the
// definition, ';'.
func (p *parser) rules(name string, assign []string, def func() (*Node, error)) ([]Rule, error) {
	var out []Rule
	for !p.Is("EOF") {
		t, err := p.Expect(name)
		if err != nil {
			return nil, err
		}
		ok := false
		for _, a := range assign {
			ok = ok || p.Accept(a)
		}
		if !ok {
			return nil, p.Unexpected(strconv.Quote(assign[0]))
		}
		d, err := def()
		if err != nil {
			return nil, err
		}
		if _, err := p.Expect(";"); err != nil {
			return nil, err
		}
		out = append(out, Rule{t.Text, d})
	}
	return out, nil
}

// The grammars. Each parse function reads one diagram type.

var str = `"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`

var railroadLexer = langium.NewLexer("railroad", "railroad-beta",
	[]string{"sequence", "choice", "optional", "oneOrMore", "zeroOrMore", "terminal", "nonterminal", "special", "(", ")", ",", "=", ";"},
	langium.Terminal{Kind: "ID", Match: langium.Re(`[A-Z_a-z][\w-]*`)},
	langium.Terminal{Kind: "STRING", Match: langium.Re(str)},
	langium.Comment,
	langium.Terminal{Kind: "BLOCK", Match: langium.Re(`/\*[\s\S]*?\*/`), Hidden: true},
)

// parseRailroad reads railroad-beta: rules of function calls.
func parseRailroad(src string) (*Grammar, error) {
	toks, err := railroadLexer.Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{Parser: langium.Parser{Name: "railroad", Toks: toks}}
	g := &Grammar{}
	if g.Title, err = p.Header("railroad-beta", langium.DecodeEscaped); err != nil {
		return nil, err
	}
	var expr func() (*Node, error)
	call := func(arg func() (*Node, error), many bool) ([]*Node, error) {
		if _, err := p.Expect("("); err != nil {
			return nil, err
		}
		var out []*Node
		for {
			n, err := arg()
			if err != nil {
				return nil, err
			}
			out = append(out, n)
			if !many || !p.Accept(",") {
				break
			}
		}
		_, err := p.Expect(")")
		return out, err
	}
	leaf := func(k Kind) func() (*Node, error) {
		return func() (*Node, error) {
			t, err := p.Expect("STRING")
			if err != nil {
				return nil, err
			}
			return &Node{Kind: k, Text: langium.DecodeEscaped(t.Text)}, nil
		}
	}
	expr = func() (*Node, error) {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		t := p.Peek()
		if t.Kind != "" {
			return nil, p.Unexpected("an expression")
		}
		p.Pos++
		var items []*Node
		var err error
		switch t.Text {
		case "sequence", "choice":
			if items, err = call(expr, true); err != nil {
				return nil, err
			}
			if t.Text == "sequence" {
				return sequence(items), nil
			}
			return choice(items), nil
		case "optional", "oneOrMore", "zeroOrMore":
			if items, err = call(expr, false); err != nil {
				return nil, err
			}
			switch t.Text {
			case "optional":
				return &Node{Kind: Optional, Item: items[0]}, nil
			case "oneOrMore":
				return &Node{Kind: Repetition, Item: items[0], Min: 1}, nil
			}
			return &Node{Kind: Repetition, Item: items[0]}, nil
		case "terminal", "nonterminal", "special":
			k := map[string]Kind{"terminal": Terminal, "nonterminal": NonTerminal, "special": Special}[t.Text]
			if items, err = call(leaf(k), false); err != nil {
				return nil, err
			}
			return items[0], nil
		}
		p.Pos--
		return nil, p.Unexpected("an expression")
	}
	g.Rules, err = p.rules("ID", []string{"="}, expr)
	return g, err
}

var ebnfLexer = langium.NewLexer("railroad", "railroad-ebnf-beta",
	[]string{"=", "::=", ";", "|", ",", "(", ")", "[", "]", "{", "}", "?", "*", "+", "-"},
	langium.Terminal{Kind: "ID", Match: langium.Re(`[A-Z_a-z][\w-]*`)},
	langium.Terminal{Kind: "STRING", Match: langium.Re(str)},
	langium.Terminal{Kind: "SPECIAL", Match: special},
	langium.Comment,
	langium.Terminal{Kind: "BLOCK", Match: langium.Re(`/\*[\s\S]*?\*/`), Hidden: true},
	langium.Terminal{Kind: "ISO", Match: langium.Re(`\(\*[\s\S]*?\*\)`), Hidden: true},
)

// special is EBNF_SPECIAL_SEQUENCE: ? text ? with no ? or ; inside and
// something not blank.
func special(s string) int {
	if s[0] != '?' {
		return 0
	}
	end := strings.IndexAny(s[1:], "?;")
	if end < 0 || s[1+end] != '?' || strings.TrimSpace(s[1:1+end]) == "" {
		return 0
	}
	return end + 2
}

// parseEBNF reads railroad-ebnf-beta.
func parseEBNF(src string) (*Grammar, error) {
	toks, err := ebnfLexer.Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{Parser: langium.Parser{Name: "railroad", Toks: toks}}
	g := &Grammar{}
	if g.Title, err = p.Header("railroad-ebnf-beta", langium.DecodeEscaped); err != nil {
		return nil, err
	}
	var choiceOf, primary func() (*Node, error)
	termStart := func() bool {
		return p.Is("STRING") || p.Is("SPECIAL") || p.Is("ID") || p.Is("(") || p.Is("[") || p.Is("{")
	}
	primary = func() (*Node, error) {
		t := p.Next()
		switch {
		case t.Kind == "STRING":
			return &Node{Kind: Terminal, Text: langium.DecodeEscaped(t.Text)}, nil
		case t.Kind == "SPECIAL":
			return &Node{Kind: Special, Text: strings.TrimSpace(t.Text[1 : len(t.Text)-1])}, nil
		case t.Kind == "ID":
			return &Node{Kind: NonTerminal, Text: t.Text}, nil
		case t.Kind == "" && (t.Text == "(" || t.Text == "[" || t.Text == "{"):
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer p.leave()
			inner, err := choiceOf()
			if err != nil {
				return nil, err
			}
			if _, err := p.Expect(map[string]string{"(": ")", "[": "]", "{": "}"}[t.Text]); err != nil {
				return nil, err
			}
			switch t.Text {
			case "[":
				return &Node{Kind: Optional, Item: inner}, nil
			case "{":
				return &Node{Kind: Repetition, Item: inner}, nil
			}
			return inner, nil
		}
		p.Pos--
		return nil, p.Unexpected("a term")
	}
	term := func() (*Node, error) {
		n, err := primary()
		if err != nil {
			return nil, err
		}
		for {
			switch {
			case p.Accept("?"):
				n = &Node{Kind: Optional, Item: n}
			case p.Accept("*"):
				n = &Node{Kind: Repetition, Item: n}
			case p.Accept("+"):
				n = &Node{Kind: Repetition, Item: n, Min: 1}
			case p.Accept("-"):
				except, err := primary()
				if err != nil {
					return nil, err
				}
				n = &Node{Kind: Sequence, Items: []*Node{n, {Kind: Terminal, Text: "-"}, except}}
			default:
				return n, nil
			}
		}
	}
	choiceOf = func() (*Node, error) {
		var alts []*Node
		for {
			var items []*Node
			for {
				t, err := term()
				if err != nil {
					return nil, err
				}
				items = append(items, t)
				if p.Accept(",") {
					continue
				}
				if !termStart() {
					break
				}
			}
			alts = append(alts, sequence(items))
			if !p.Accept("|") {
				return choice(alts), nil
			}
		}
	}
	g.Rules, err = p.rules("ID", []string{"=", "::="}, choiceOf)
	return g, err
}

var abnfLexer = langium.NewLexer("railroad", "railroad-abnf-beta",
	[]string{"=", ";", "/", "(", ")", "[", "]"},
	langium.Terminal{Kind: "ID", Match: langium.Re(`[A-Za-z][A-Za-z0-9-]*`)},
	langium.Terminal{Kind: "STRING", Match: langium.Re(`"[^"]*"`)},
	langium.Terminal{Kind: "NUMVAL", Match: langium.Re(`%[xXdDbB][0-9A-Fa-f]+(?:-[0-9A-Fa-f]+|\.[0-9A-Fa-f]+)*`)},
	langium.Terminal{Kind: "REPEAT", Match: langium.Re(`[0-9]*\*[0-9]*`)},
	langium.Terminal{Kind: "EXACT", Match: langium.Re(`[0-9]+`)},
	langium.Comment,
	langium.Terminal{Kind: "COMMENT", Match: langium.Re(`;[^\n\r]*`), Hidden: true},
)

// parseABNF reads railroad-abnf-beta.
func parseABNF(src string) (*Grammar, error) {
	toks, err := abnfLexer.Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{Parser: langium.Parser{Name: "railroad", Toks: toks}}
	g := &Grammar{}
	if g.Title, err = p.Header("railroad-abnf-beta", langium.Unquote); err != nil {
		return nil, err
	}
	var alternation func() (*Node, error)
	primary := func() (*Node, error) {
		t := p.Next()
		switch {
		case t.Kind == "STRING":
			return &Node{Kind: Terminal, Text: langium.Unquote(t.Text)}, nil
		case t.Kind == "NUMVAL":
			return &Node{Kind: Terminal, Text: t.Text}, nil
		case t.Kind == "ID":
			return &Node{Kind: NonTerminal, Text: t.Text}, nil
		case t.Kind == "" && (t.Text == "(" || t.Text == "["):
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer p.leave()
			inner, err := alternation()
			if err != nil {
				return nil, err
			}
			if t.Text == "(" {
				_, err = p.Expect(")")
				return inner, err
			}
			_, err = p.Expect("]")
			return &Node{Kind: Optional, Item: inner}, err
		}
		p.Pos--
		return nil, p.Unexpected("an element")
	}
	element := func() (*Node, error) {
		repeat := ""
		if p.Is("REPEAT") || p.Is("EXACT") {
			repeat = p.Next().Text
		}
		n, err := primary()
		if err != nil || repeat == "" {
			return n, err
		}
		lo, hi := repeatRange(repeat)
		if lo == 0 && hi == 1 {
			return &Node{Kind: Optional, Item: n}, nil
		}
		return &Node{Kind: Repetition, Item: n, Min: lo}, nil
	}
	start := func() bool {
		return p.Is("REPEAT") || p.Is("EXACT") || p.Is("STRING") || p.Is("NUMVAL") || p.Is("ID") || p.Is("(") || p.Is("[")
	}
	alternation = func() (*Node, error) {
		var alts []*Node
		for {
			var items []*Node
			for len(items) == 0 || start() {
				e, err := element()
				if err != nil {
					return nil, err
				}
				items = append(items, e)
			}
			alts = append(alts, sequence(items))
			if !p.Accept("/") {
				return choice(alts), nil
			}
		}
	}
	g.Rules, err = p.rules("ID", []string{"="}, alternation)
	return g, err
}

// repeatRange is parseRepeat: n*m, *m, n*, * or an exact n; a count past
// an int's range is unbounded.
func repeatRange(s string) (lo, hi int) {
	num := func(s string, def int) int {
		if s == "" {
			return def
		}
		n, err := strconv.Atoi(s)
		if err != nil {
			return math.MaxInt
		}
		return n
	}
	if a, b, ok := strings.Cut(s, "*"); ok {
		return num(a, 0), num(b, math.MaxInt)
	}
	n := num(s, 0)
	return n, n
}

var pegLexer = langium.NewLexer("railroad", "railroad-peg-beta",
	[]string{"<-", "/", "&", "!", "?", "*", "+", "(", ")", ".", ";"},
	langium.Terminal{Kind: "ID", Match: langium.Re(`[A-Z_a-z][\w-]*`)},
	langium.Terminal{Kind: "STRING", Match: langium.Re(str)},
	langium.Comment,
	langium.Terminal{Kind: "LINE", Match: langium.Re(`#[^\n\r]*`), Hidden: true},
)

// parsePEG reads railroad-peg-beta.
func parsePEG(src string) (*Grammar, error) {
	toks, err := pegLexer.Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{Parser: langium.Parser{Name: "railroad", Toks: toks}}
	g := &Grammar{}
	if g.Title, err = p.Header("railroad-peg-beta", langium.DecodeEscaped); err != nil {
		return nil, err
	}
	var ordered func() (*Node, error)
	primary := func() (*Node, error) {
		t := p.Next()
		switch {
		case t.Kind == "STRING":
			return &Node{Kind: Terminal, Text: langium.DecodeEscaped(t.Text)}, nil
		case t.Kind == "ID":
			return &Node{Kind: NonTerminal, Text: t.Text}, nil
		case t.Kind == "" && t.Text == ".":
			return &Node{Kind: Special, Text: "."}, nil
		case t.Kind == "" && t.Text == "(":
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer p.leave()
			inner, err := ordered()
			if err != nil {
				return nil, err
			}
			_, err = p.Expect(")")
			return inner, err
		}
		p.Pos--
		return nil, p.Unexpected("an expression")
	}
	prefix := func() (*Node, error) {
		op := ""
		if p.Is("&") || p.Is("!") {
			op = p.Next().Text
		}
		n, err := primary()
		if err != nil {
			return nil, err
		}
		switch {
		case p.Accept("?"):
			n = &Node{Kind: Optional, Item: n}
		case p.Accept("*"):
			n = &Node{Kind: Repetition, Item: n}
		case p.Accept("+"):
			n = &Node{Kind: Repetition, Item: n, Min: 1}
		}
		if op == "" {
			return n, nil
		}
		label := "(...)"
		switch n.Kind {
		case Terminal:
			label = `"` + n.Text + `"`
		case NonTerminal, Special:
			label = n.Text
		}
		return &Node{Kind: Special, Text: op + label}, nil
	}
	start := func() bool {
		return p.Is("&") || p.Is("!") || p.Is("STRING") || p.Is("ID") || p.Is("(") || p.Is(".")
	}
	ordered = func() (*Node, error) {
		var alts []*Node
		for {
			var items []*Node
			for len(items) == 0 || start() {
				e, err := prefix()
				if err != nil {
					return nil, err
				}
				items = append(items, e)
			}
			alts = append(alts, sequence(items))
			if !p.Accept("/") {
				return choice(alts), nil
			}
		}
	}
	g.Rules, err = p.rules("ID", []string{"<-"}, ordered)
	return g, err
}

// parsers by the diagram's id.
var parsers = map[string]func(string) (*Grammar, error){
	"railroad": parseRailroad, "railroadEbnf": parseEBNF, "railroadAbnf": parseABNF, "railroadPeg": parsePEG,
}
