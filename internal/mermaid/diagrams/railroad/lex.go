package railroad

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A token is a keyword (kind "") or a terminal named as the grammar names
// it (ID, STRING, ...).
type token struct {
	kind, text string
	line       int
}

func (t token) String() string {
	switch {
	case t.kind == "":
		return fmt.Sprintf("%q", t.text)
	case t.kind == "EOF":
		return "end of input"
	}
	return fmt.Sprintf("%s %q", t.kind, t.text)
}

// terminal is a terminal rule: match is the length it matches at the
// start of s, 0 if none.
type terminal struct {
	kind   string
	match  func(s string) int
	hidden bool
}

func re(pattern string) func(string) int {
	r := regexp.MustCompile(`^(?:` + pattern + `)`)
	return func(s string) int { return len(r.FindString(s)) }
}

// lexer is a Langium lexer: whitespace first, then the keywords, longest
// first, each yielding to a terminal that matches more (LONGER_ALT), then
// the terminals in the grammar's order; chevrotain takes the first match.
type lexer struct {
	header    string // the diagram's keyword: whitespace or %% must follow it
	keywords  []string
	terminals []terminal
}

func newLexer(header string, keywords []string, terminals ...terminal) *lexer {
	kw := append([]string{header}, keywords...)
	sort.SliceStable(kw, func(i, j int) bool { return len(kw[i]) > len(kw[j]) })
	common := []terminal{
		{kind: "TITLE", match: lineRule("title", false)},
		{kind: "ACC_TITLE", match: lineRule("accTitle", true)},
		{kind: "ACC_DESCR", match: accDescr},
	}
	return &lexer{header: header, keywords: kw, terminals: append(common, terminals...)}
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

func (lx *lexer) lex(src string) ([]token, error) {
	var out []token
	line := 1
	for i := 0; i < len(src); {
		s := src[i:]
		kind, n := lx.next(s)
		if n == 0 {
			return nil, fmt.Errorf("railroad: line %d: unexpected character %q", line, s[:1])
		}
		if kind != "-" {
			out = append(out, token{kind, s[:n], line})
		}
		line += strings.Count(s[:n], "\n")
		i += n
	}
	return append(out, token{kind: "EOF", line: line}), nil
}

// next is the kind ("" for a keyword, "-" for a hidden terminal) and
// length of the token at the start of s.
func (lx *lexer) next(s string) (string, int) {
	if blank(s[0]) {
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
			if n := t.match(s); n > len(k) {
				return lx.kind(t), n
			}
		}
		return "", len(k)
	}
	for _, t := range lx.terminals {
		if n := t.match(s); n > 0 {
			return lx.kind(t), n
		}
	}
	return "", 0
}

func (lx *lexer) kind(t terminal) string {
	if t.hidden {
		return "-"
	}
	return t.kind
}

// The hidden terminals every grammar has (front matter and directives
// are gone by now).
var comment = terminal{kind: "COMMENT", match: re(`[\t ]*%%[^\n\r]*`), hidden: true}

// parser reads tokens.
type parser struct {
	toks  []token
	pos   int
	depth int
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != "EOF" {
		p.pos++
	}
	return t
}

// is tells whether the next token is the keyword k (kind "") or of kind k.
func (p *parser) is(k string) bool {
	t := p.peek()
	return t.kind == k || t.kind == "" && t.text == k
}

func (p *parser) accept(k string) bool {
	if p.is(k) {
		p.pos++
		return true
	}
	return false
}

func (p *parser) expect(k string) (token, error) {
	if !p.is(k) {
		if !kindName.MatchString(k) { // a keyword
			k = strconv.Quote(k)
		}
		return token{}, p.unexpected(k)
	}
	return p.next(), nil
}

func (p *parser) unexpected(want string) error {
	t := p.peek()
	return fmt.Errorf("railroad: line %d: expecting %s, got %s", t.line, want, t)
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

// header reads the diagram's keyword and its title and accessibility
// lines; the title is unquoted by decode.
func (p *parser) header(keyword string, decode func(string) string) (string, error) {
	if _, err := p.expect(keyword); err != nil {
		return "", err
	}
	title := ""
	for {
		t := p.peek()
		switch t.kind {
		case "TITLE":
			p.pos++
			title = strings.TrimSpace(strings.TrimPrefix(t.text, "title"))
			title = spaces.ReplaceAllString(title, " ")
			if len(title) >= 2 && (title[0] == '"' && title[len(title)-1] == '"' || title[0] == '\'' && title[len(title)-1] == '\'') {
				title = decode(title)
			}
		case "ACC_TITLE", "ACC_DESCR":
			p.pos++
		default:
			return title, nil
		}
	}
}

var (
	spaces   = regexp.MustCompile(`[\t ]{2,}`)
	kindName = regexp.MustCompile(`^[A-Z_]+$`)
)

// decodeEscaped is the grammars' string converter: the quotes off, \n \r
// \t and any other escaped character decoded.
func decodeEscaped(s string) string {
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

func unquote(s string) string { return s[1 : len(s)-1] }
