// Package langium lexes and reads diagrams whose mermaid.js grammar is a
// Langium grammar (@mermaid-js/parser): a chevrotain lexer, as Langium
// builds it, and the token reader the hand-written parsers share.
package langium

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A Token is a keyword (Kind "") or a terminal named as the grammar names
// it (ID, STRING, ...).
type Token struct {
	Kind, Text string
	Line       int
}

func (t Token) String() string {
	switch {
	case t.Kind == "":
		return fmt.Sprintf("%q", t.Text)
	case t.Kind == "EOF":
		return "end of input"
	}
	return fmt.Sprintf("%s %q", t.Kind, t.Text)
}

// Terminal is a terminal rule: Match is the length it matches at the
// start of s, 0 if none.
type Terminal struct {
	Kind   string
	Match  func(s string) int
	Hidden bool
}

// Re matches a regular expression at the start of s.
func Re(pattern string) func(string) int {
	r := regexp.MustCompile(`^(?:` + pattern + `)`)
	return func(s string) int { return len(r.FindString(s)) }
}

// Lexer is a Langium lexer: whitespace first, then the keywords, longest
// first, each yielding to a terminal that matches more (LONGER_ALT), then
// the terminals in the grammar's order; chevrotain takes the first match.
type Lexer struct {
	name      string // the diagram type, in errors
	header    string // the diagram's keyword: whitespace or %% must follow it
	keywords  []string
	terminals []Terminal
	ordered   bool // whitespace is one of the terminals, not tried first
}

// NewLexer makes the lexer of the diagram type name, whose first keyword is
// header. The title and accessibility terminals come first, as mermaid's
// token builder puts them.
func NewLexer(name, header string, keywords []string, terminals ...Terminal) *Lexer {
	kw := append([]string{header}, keywords...)
	sort.SliceStable(kw, func(i, j int) bool { return len(kw[i]) > len(kw[j]) })
	common := []Terminal{
		{Kind: "TITLE", Match: lineRule("title", false)},
		{Kind: "ACC_TITLE", Match: lineRule("accTitle", true)},
		{Kind: "ACC_DESCR", Match: accDescr},
	}
	return &Lexer{name: name, header: header, keywords: kw, terminals: append(common, terminals...)}
}

// NewOrderedLexer makes the lexer of a grammar that declares its own
// title, accessibility and whitespace terminals: all are tried in the
// grammar's order, after the keywords.
func NewOrderedLexer(name, header string, keywords []string, terminals ...Terminal) *Lexer {
	lx := NewLexer(name, header, keywords)
	lx.terminals, lx.ordered = terminals, true
	return lx
}

// The title and accessibility terminals with their leading blanks
// ([\t ]*title...), for NewOrderedLexer.
var (
	TitleRule    = Terminal{Kind: "TITLE", Match: lead(lineRule("title", false))}
	AccTitleRule = Terminal{Kind: "ACC_TITLE", Match: lead(lineRule("accTitle", true))}
	AccDescrRule = Terminal{Kind: "ACC_DESCR", Match: lead(accDescr)}
	// Whitespace is JavaScript's \s+, hidden.
	Whitespace = Terminal{Kind: "WS", Match: Re(`[\s\v\p{Zs}\x{feff}\x{2028}\x{2029}]+`), Hidden: true}
)

func lead(m func(string) int) func(string) int {
	return func(s string) int {
		n := len(s) - len(strings.TrimLeft(s, " \t"))
		if k := m(s[n:]); k > 0 {
			return n + k
		}
		return 0
	}
}

// lineRule matches title (a blank and the rest of the line, or nothing) or
// accTitle (a colon and the rest of the line), up to a %% comment.
func lineRule(word string, colon bool) func(string) int {
	return func(s string) int {
		if !strings.HasPrefix(s, word) {
			return 0
		}
		n := len(word)
		rest := s[n:]
		if colon {
			i := len(rest) - len(strings.TrimLeft(rest, " \t"))
			if i >= len(rest) || rest[i] != ':' {
				return 0
			}
		} else if rest == "" || rest[0] != ' ' && rest[0] != '\t' {
			return n
		}
		end := strings.IndexAny(rest, "\r\n")
		if end < 0 {
			end = len(rest)
		}
		if c := strings.Index(rest[:end], "%%"); c >= 0 {
			end = c
		}
		return n + end
	}
}

var accBlock = regexp.MustCompile(`^accDescr\s*\{[^}]*\}`)

func accDescr(s string) int {
	if n := lineRule("accDescr", true)(s); n > 0 {
		return n
	}
	return len(accBlock.FindString(s))
}

func blank(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

// Lex splits src into tokens, the hidden ones left out, and an EOF token.
func (lx *Lexer) Lex(src string) ([]Token, error) {
	var out []Token
	line := 1
	for i := 0; i < len(src); {
		s := src[i:]
		kind, n := lx.next(s)
		if n == 0 {
			return nil, fmt.Errorf("%s: line %d: unexpected character %q", lx.name, line, s[:1])
		}
		if kind != "-" {
			out = append(out, Token{kind, s[:n], line})
		}
		line += strings.Count(s[:n], "\n")
		i += n
	}
	return append(out, Token{Kind: "EOF", Line: line}), nil
}

// next is the kind ("" for a keyword, "-" for a hidden terminal) and
// length of the token at the start of s.
func (lx *Lexer) next(s string) (string, int) {
	if !lx.ordered && blank(s[0]) {
		n := 1
		for n < len(s) && blank(s[n]) {
			n++
		}
		return "-", n
	}
	for _, k := range lx.keywords {
		if !strings.HasPrefix(s, k) {
			continue
		}
		if k == lx.header && len(s) > len(k) && !strings.HasPrefix(s[len(k):], "%%") &&
			strings.IndexByte(" \t\r\n\f\v", s[len(k)]) < 0 {
			continue
		}
		for _, t := range lx.terminals {
			if n := t.Match(s); n > len(k) {
				return kind(t), n
			}
		}
		return "", len(k)
	}
	for _, t := range lx.terminals {
		if n := t.Match(s); n > 0 {
			return kind(t), n
		}
	}
	return "", 0
}

func kind(t Terminal) string {
	if t.Hidden {
		return "-"
	}
	return t.Kind
}

// Comment is the hidden %% comment every grammar has (front matter and
// directives are gone by now).
var Comment = Terminal{Kind: "COMMENT", Match: Re(`[\t ]*%%[^\n\r]*`), Hidden: true}

// Parser reads tokens. Name is the diagram type, in errors.
type Parser struct {
	Name string
	Toks []Token
	Pos  int
}

// Peek is the next token.
func (p *Parser) Peek() Token { return p.Toks[p.Pos] }

// Next reads the next token; EOF stays.
func (p *Parser) Next() Token {
	t := p.Toks[p.Pos]
	if t.Kind != "EOF" {
		p.Pos++
	}
	return t
}

// Is tells whether the next token is the keyword k (kind "") or of kind k.
func (p *Parser) Is(k string) bool {
	t := p.Peek()
	return t.Kind == k || t.Kind == "" && t.Text == k
}

// Accept reads the next token if it is k.
func (p *Parser) Accept(k string) bool {
	if p.Is(k) {
		p.Pos++
		return true
	}
	return false
}

// Expect reads the next token, which must be k.
func (p *Parser) Expect(k string) (Token, error) {
	if !p.Is(k) {
		if !kindName.MatchString(k) { // a keyword
			k = strconv.Quote(k)
		}
		return Token{}, p.Unexpected(k)
	}
	return p.Next(), nil
}

// Unexpected is the error for the next token where want was due.
func (p *Parser) Unexpected(want string) error {
	t := p.Peek()
	return fmt.Errorf("%s: line %d: expecting %s, got %s", p.Name, t.Line, want, t)
}

// Header reads the diagram's keyword and its title and accessibility
// lines; the title is unquoted by decode.
func (p *Parser) Header(keyword string, decode func(string) string) (string, error) {
	if _, err := p.Expect(keyword); err != nil {
		return "", err
	}
	title := ""
	for {
		switch t := p.Peek(); t.Kind {
		case "TITLE":
			p.Pos++
			title = Title(t.Text, decode)
		case "ACC_TITLE", "ACC_DESCR":
			p.Pos++
		default:
			return title, nil
		}
	}
}

// Title is a TITLE token's title: blanks collapsed, a quoted one decoded.
func Title(tok string, decode func(string) string) string {
	title := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tok), "title"))
	title = spaces.ReplaceAllString(title, " ")
	if decode != nil && len(title) >= 2 && (title[0] == '"' && title[len(title)-1] == '"' || title[0] == '\'' && title[len(title)-1] == '\'') {
		title = decode(title)
	}
	return title
}

var (
	spaces   = regexp.MustCompile(`[\t ]{2,}`)
	kindName = regexp.MustCompile(`^[A-Z_]+$`)
)

// DecodeEscaped is the grammars' string converter: the quotes off, \n \r
// \t and any other escaped character decoded.
func DecodeEscaped(s string) string {
	var b strings.Builder
	content := s[1 : len(s)-1]
	for i := 0; i < len(content); i++ {
		c := content[i]
		if c == '\\' && i+1 < len(content) {
			i++
			switch content[i] {
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(content[i])
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Unquote takes a string's quotes off.
func Unquote(s string) string { return s[1 : len(s)-1] }
