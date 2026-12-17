package railroad

import (
	"math"
	"strconv"
	"strings"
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

// rules reads rule* up to the end: name, the definition operator, the
// definition, ';'.
func (p *parser) rules(name string, assign []string, def func() (*Node, error)) ([]Rule, error) {
	var out []Rule
	for !p.is("EOF") {
		t, err := p.expect(name)
		if err != nil {
			return nil, err
		}
		ok := false
		for _, a := range assign {
			ok = ok || p.accept(a)
		}
		if !ok {
			return nil, p.unexpected(strconv.Quote(assign[0]))
		}
		d, err := def()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(";"); err != nil {
			return nil, err
		}
		out = append(out, Rule{t.text, d})
	}
	return out, nil
}

// The grammars. Each parse function reads one diagram type.

var str = `"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`

var railroadLexer = newLexer("railroad-beta",
	[]string{"sequence", "choice", "optional", "oneOrMore", "zeroOrMore", "terminal", "nonterminal", "special", "(", ")", ",", "=", ";"},
	terminal{kind: "ID", match: re(`[A-Z_a-z][\w-]*`)},
	terminal{kind: "STRING", match: re(str)},
	comment,
	terminal{kind: "BLOCK", match: re(`/\*[\s\S]*?\*/`), hidden: true},
)

// parseRailroad reads railroad-beta: rules of function calls.
func parseRailroad(src string) (*Grammar, error) {
	toks, err := railroadLexer.lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	g := &Grammar{}
	if g.Title, err = p.header("railroad-beta", decodeEscaped); err != nil {
		return nil, err
	}
	var expr func() (*Node, error)
	call := func(arg func() (*Node, error), many bool) ([]*Node, error) {
		if _, err := p.expect("("); err != nil {
			return nil, err
		}
		var out []*Node
		for {
			n, err := arg()
			if err != nil {
				return nil, err
			}
			out = append(out, n)
			if !many || !p.accept(",") {
				break
			}
		}
		_, err := p.expect(")")
		return out, err
	}
	leaf := func(k Kind) func() (*Node, error) {
		return func() (*Node, error) {
			t, err := p.expect("STRING")
			if err != nil {
				return nil, err
			}
			return &Node{Kind: k, Text: decodeEscaped(t.text)}, nil
		}
	}
	expr = func() (*Node, error) {
		if err := p.enter(); err != nil {
			return nil, err
		}
		defer p.leave()
		t := p.peek()
		if t.kind != "" {
			return nil, p.unexpected("an expression")
		}
		p.pos++
		var items []*Node
		var err error
		switch t.text {
		case "sequence", "choice":
			if items, err = call(expr, true); err != nil {
				return nil, err
			}
			if t.text == "sequence" {
				return sequence(items), nil
			}
			return choice(items), nil
		case "optional", "oneOrMore", "zeroOrMore":
			if items, err = call(expr, false); err != nil {
				return nil, err
			}
			switch t.text {
			case "optional":
				return &Node{Kind: Optional, Item: items[0]}, nil
			case "oneOrMore":
				return &Node{Kind: Repetition, Item: items[0], Min: 1}, nil
			}
			return &Node{Kind: Repetition, Item: items[0]}, nil
		case "terminal", "nonterminal", "special":
			k := map[string]Kind{"terminal": Terminal, "nonterminal": NonTerminal, "special": Special}[t.text]
			if items, err = call(leaf(k), false); err != nil {
				return nil, err
			}
			return items[0], nil
		}
		p.pos--
		return nil, p.unexpected("an expression")
	}
	g.Rules, err = p.rules("ID", []string{"="}, expr)
	return g, err
}

var ebnfLexer = newLexer("railroad-ebnf-beta",
	[]string{"=", "::=", ";", "|", ",", "(", ")", "[", "]", "{", "}", "?", "*", "+", "-"},
	terminal{kind: "ID", match: re(`[A-Z_a-z][\w-]*`)},
	terminal{kind: "STRING", match: re(str)},
	terminal{kind: "SPECIAL", match: special},
	comment,
	terminal{kind: "BLOCK", match: re(`/\*[\s\S]*?\*/`), hidden: true},
	terminal{kind: "ISO", match: re(`\(\*[\s\S]*?\*\)`), hidden: true},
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
	toks, err := ebnfLexer.lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	g := &Grammar{}
	if g.Title, err = p.header("railroad-ebnf-beta", decodeEscaped); err != nil {
		return nil, err
	}
	var choiceOf, primary func() (*Node, error)
	termStart := func() bool {
		return p.is("STRING") || p.is("SPECIAL") || p.is("ID") || p.is("(") || p.is("[") || p.is("{")
	}
	primary = func() (*Node, error) {
		t := p.next()
		switch {
		case t.kind == "STRING":
			return &Node{Kind: Terminal, Text: decodeEscaped(t.text)}, nil
		case t.kind == "SPECIAL":
			return &Node{Kind: Special, Text: strings.TrimSpace(t.text[1 : len(t.text)-1])}, nil
		case t.kind == "ID":
			return &Node{Kind: NonTerminal, Text: t.text}, nil
		case t.kind == "" && (t.text == "(" || t.text == "[" || t.text == "{"):
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer p.leave()
			inner, err := choiceOf()
			if err != nil {
				return nil, err
			}
			if _, err := p.expect(map[string]string{"(": ")", "[": "]", "{": "}"}[t.text]); err != nil {
				return nil, err
			}
			switch t.text {
			case "[":
				return &Node{Kind: Optional, Item: inner}, nil
			case "{":
				return &Node{Kind: Repetition, Item: inner}, nil
			}
			return inner, nil
		}
		p.pos--
		return nil, p.unexpected("a term")
	}
	term := func() (*Node, error) {
		n, err := primary()
		if err != nil {
			return nil, err
		}
		for {
			switch {
			case p.accept("?"):
				n = &Node{Kind: Optional, Item: n}
			case p.accept("*"):
				n = &Node{Kind: Repetition, Item: n}
			case p.accept("+"):
				n = &Node{Kind: Repetition, Item: n, Min: 1}
			case p.accept("-"):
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
				if p.accept(",") {
					continue
				}
				if !termStart() {
					break
				}
			}
			alts = append(alts, sequence(items))
			if !p.accept("|") {
				return choice(alts), nil
			}
		}
	}
	g.Rules, err = p.rules("ID", []string{"=", "::="}, choiceOf)
	return g, err
}

var abnfLexer = newLexer("railroad-abnf-beta",
	[]string{"=", ";", "/", "(", ")", "[", "]"},
	terminal{kind: "ID", match: re(`[A-Za-z][A-Za-z0-9-]*`)},
	terminal{kind: "STRING", match: re(`"[^"]*"`)},
	terminal{kind: "NUMVAL", match: re(`%[xXdDbB][0-9A-Fa-f]+(?:-[0-9A-Fa-f]+|\.[0-9A-Fa-f]+)*`)},
	terminal{kind: "REPEAT", match: re(`[0-9]*\*[0-9]*`)},
	terminal{kind: "EXACT", match: re(`[0-9]+`)},
	comment,
	terminal{kind: "COMMENT", match: re(`;[^\n\r]*`), hidden: true},
)

// parseABNF reads railroad-abnf-beta.
func parseABNF(src string) (*Grammar, error) {
	toks, err := abnfLexer.lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	g := &Grammar{}
	if g.Title, err = p.header("railroad-abnf-beta", unquote); err != nil {
		return nil, err
	}
	var alternation func() (*Node, error)
	primary := func() (*Node, error) {
		t := p.next()
		switch {
		case t.kind == "STRING":
			return &Node{Kind: Terminal, Text: unquote(t.text)}, nil
		case t.kind == "NUMVAL":
			return &Node{Kind: Terminal, Text: t.text}, nil
		case t.kind == "ID":
			return &Node{Kind: NonTerminal, Text: t.text}, nil
		case t.kind == "" && (t.text == "(" || t.text == "["):
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer p.leave()
			inner, err := alternation()
			if err != nil {
				return nil, err
			}
			if t.text == "(" {
				_, err = p.expect(")")
				return inner, err
			}
			_, err = p.expect("]")
			return &Node{Kind: Optional, Item: inner}, err
		}
		p.pos--
		return nil, p.unexpected("an element")
	}
	element := func() (*Node, error) {
		repeat := ""
		if p.is("REPEAT") || p.is("EXACT") {
			repeat = p.next().text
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
		return p.is("REPEAT") || p.is("EXACT") || p.is("STRING") || p.is("NUMVAL") || p.is("ID") || p.is("(") || p.is("[")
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
			if !p.accept("/") {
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

var pegLexer = newLexer("railroad-peg-beta",
	[]string{"<-", "/", "&", "!", "?", "*", "+", "(", ")", ".", ";"},
	terminal{kind: "ID", match: re(`[A-Z_a-z][\w-]*`)},
	terminal{kind: "STRING", match: re(str)},
	comment,
	terminal{kind: "LINE", match: re(`#[^\n\r]*`), hidden: true},
)

// parsePEG reads railroad-peg-beta.
func parsePEG(src string) (*Grammar, error) {
	toks, err := pegLexer.lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	g := &Grammar{}
	if g.Title, err = p.header("railroad-peg-beta", decodeEscaped); err != nil {
		return nil, err
	}
	var ordered func() (*Node, error)
	primary := func() (*Node, error) {
		t := p.next()
		switch {
		case t.kind == "STRING":
			return &Node{Kind: Terminal, Text: decodeEscaped(t.text)}, nil
		case t.kind == "ID":
			return &Node{Kind: NonTerminal, Text: t.text}, nil
		case t.kind == "" && t.text == ".":
			return &Node{Kind: Special, Text: "."}, nil
		case t.kind == "" && t.text == "(":
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer p.leave()
			inner, err := ordered()
			if err != nil {
				return nil, err
			}
			_, err = p.expect(")")
			return inner, err
		}
		p.pos--
		return nil, p.unexpected("an expression")
	}
	prefix := func() (*Node, error) {
		op := ""
		if p.is("&") || p.is("!") {
			op = p.next().text
		}
		n, err := primary()
		if err != nil {
			return nil, err
		}
		switch {
		case p.accept("?"):
			n = &Node{Kind: Optional, Item: n}
		case p.accept("*"):
			n = &Node{Kind: Repetition, Item: n}
		case p.accept("+"):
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
		return p.is("&") || p.is("!") || p.is("STRING") || p.is("ID") || p.is("(") || p.is(".")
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
			if !p.accept("/") {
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
