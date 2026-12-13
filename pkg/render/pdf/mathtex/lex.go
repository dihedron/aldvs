package mathtex

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The limits of .specs/aldvs-texmath.md, section 7.
const (
	maxInput      = 64 << 10 // T-1: bytes of TeX
	maxDepth      = 64       // T-2: groups and arguments inside each other
	maxExpanded   = 100_000  // T-3: tokens that macros may produce in one formula
	maxExpansions = 10_000   // T-3: macros expanded in one formula
	maxOutput     = 1 << 20  // T-4: bytes of MathML
	maxMacroArgs  = 9
)

var errExpansion = errors.New("macros expand too much")

type kind int

const (
	tEOF    kind = iota
	tCS          // a control sequence: \name, or \ and one character
	tChar        // any other character
	tBegin       // {
	tEnd         // }
	tShift       // $
	tAlign       // &
	tSup         // ^
	tSub         // _
	tParam       // #
	tSpace       // one or more spaces, tabs or line ends
	tActive      // ~
)

type token struct {
	kind kind
	s    string // the name of a control sequence, the character otherwise
}

func (t token) is(k kind, s string) bool { return t.kind == k && t.s == s }

// tokenize reads TeX into tokens; a comment runs from % to the end of the
// line, a control word swallows the spaces after it, as TeX's reader does.
func tokenize(src string) []token {
	var out []token
	for i := 0; i < len(src); {
		r, n := utf8.DecodeRuneInString(src[i:])
		switch {
		case r == '\\':
			j := i + 1
			if j >= len(src) {
				out = append(out, token{tChar, "\\"})
				i = j
				continue
			}
			r2, n2 := utf8.DecodeRuneInString(src[j:])
			if isLetter(r2) {
				k := j
				for k < len(src) {
					r3, n3 := utf8.DecodeRuneInString(src[k:])
					if !isLetter(r3) {
						break
					}
					k += n3
				}
				out = append(out, token{tCS, src[j:k]})
				for k < len(src) && isSpace(rune(src[k])) {
					k++
				}
				i = k
			} else {
				out = append(out, token{tCS, string(r2)})
				i = j + n2
			}
			continue
		case r == '%':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			continue
		case isSpace(r):
			for i < len(src) && isSpace(rune(src[i])) {
				i++
			}
			out = append(out, token{tSpace, " "})
			continue
		}
		k := tChar
		switch r {
		case '{':
			k = tBegin
		case '}':
			k = tEnd
		case '$':
			k = tShift
		case '&':
			k = tAlign
		case '^':
			k = tSup
		case '_':
			k = tSub
		case '#':
			k = tParam
		case '~':
			k = tActive
		}
		out = append(out, token{k, string(r)})
		i += n
	}
	return out
}

func isLetter(r rune) bool { return r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') }
func isSpace(r rune) bool  { return r == ' ' || r == '\t' || r == '\n' || r == '\r' }

// macro is a command the document or the formula defines.
type macro struct {
	args   int
	opt    []token // the default of an optional first argument (\newcommand{\x}[2][d]), nil for none
	hasOpt bool
	body   []token
}

// stream gives the tokens of a formula one by one and expands the macros in
// them.
type stream struct {
	toks     []token // still to read, the next last
	macros   map[string]*macro
	produced int
	expanded int
	err      error // the first limit hit
}

func newStream(toks []token, macros map[string]*macro) *stream {
	s := &stream{macros: macros}
	s.push(toks)
	return s
}

// push puts tokens back, to be read next, in order.
func (s *stream) push(toks []token) {
	for i := len(toks) - 1; i >= 0; i-- {
		s.toks = append(s.toks, toks[i])
	}
}

// raw takes the next token without expanding it.
func (s *stream) raw() token {
	if len(s.toks) == 0 {
		return token{kind: tEOF}
	}
	t := s.toks[len(s.toks)-1]
	s.toks = s.toks[:len(s.toks)-1]
	return t
}

// next takes the next token, after expanding the macros that come first.
func (s *stream) next() token {
	for {
		t := s.raw()
		if t.kind != tCS {
			return t
		}
		m, ok := s.macros[t.s]
		if !ok {
			return t
		}
		if s.expanded++; s.expanded > maxExpansions {
			s.fail()
			return token{kind: tEOF}
		}
		var args [][]token
		first := 0
		if m.hasOpt {
			if o, ok := s.optional(); ok {
				args = append(args, o)
			} else {
				args = append(args, m.opt)
			}
			first = 1
		}
		for i := first; i < m.args; i++ {
			args = append(args, s.argument())
		}
		body, ok := substitute(m.body, args, maxExpanded-s.produced)
		if !ok {
			s.fail()
			return token{kind: tEOF}
		}
		s.produced += len(body)
		s.push(body)
	}
}

func (s *stream) fail() {
	if s.err == nil {
		s.err = errExpansion
	}
	s.toks = nil
}

// peek gives the next token, expanded, without taking it.
func (s *stream) peek() token {
	t := s.next()
	if t.kind != tEOF {
		s.toks = append(s.toks, t)
	}
	return t
}

// skipSpaces drops the spaces that come next.
func (s *stream) skipSpaces() {
	for s.peek().kind == tSpace {
		s.raw()
	}
}

// argument reads an undelimited argument: a group without its braces, or
// one token. Spaces before it are skipped.
func (s *stream) argument() []token {
	for {
		t := s.raw()
		switch t.kind {
		case tSpace:
			continue
		case tBegin:
			return s.group()
		case tEOF:
			return nil
		}
		return []token{t}
	}
}

// group reads up to the } that closes a { already read, and gives what is
// inside, braces of inner groups kept.
func (s *stream) group() []token {
	var out []token
	depth := 0
	for {
		t := s.raw()
		switch t.kind {
		case tEOF:
			return out
		case tBegin:
			depth++
		case tEnd:
			if depth == 0 {
				return out
			}
			depth--
		}
		out = append(out, t)
	}
}

// optional reads [...] when it comes next, with brackets in braces kept.
func (s *stream) optional() ([]token, bool) {
	var skipped []token
	for {
		t := s.raw()
		if t.kind == tSpace {
			skipped = append(skipped, t)
			continue
		}
		if !t.is(tChar, "[") {
			if t.kind != tEOF {
				s.toks = append(s.toks, t)
			}
			for i := len(skipped) - 1; i >= 0; i-- {
				s.toks = append(s.toks, skipped[i])
			}
			return nil, false
		}
		break
	}
	var out []token
	depth := 0
	for {
		t := s.raw()
		switch {
		case t.kind == tEOF:
			return out, true
		case t.kind == tBegin:
			depth++
		case t.kind == tEnd:
			depth--
		case t.is(tChar, "]") && depth == 0:
			return out, true
		}
		out = append(out, t)
	}
}

// substitute puts the arguments in the places #1...#9 of a body; ## is #.
// It stops and reports false as soon as the expanded token count exceeds limit.
func substitute(body []token, args [][]token, limit int) ([]token, bool) {
	if limit < 0 {
		return nil, false
	}
	out := make([]token, 0, min(len(body), limit))
	for i := 0; i < len(body); i++ {
		t := body[i]
		if t.kind == tParam && i+1 < len(body) {
			n := body[i+1]
			if n.kind == tParam {
				if len(out)+1 > limit {
					return nil, false
				}
				out = append(out, n)
				i++
				continue
			}
			if n.kind == tChar && len(n.s) == 1 && n.s[0] >= '1' && n.s[0] <= '9' {
				if k := int(n.s[0] - '1'); k < len(args) {
					if len(out)+len(args[k]) > limit {
						return nil, false
					}
					out = append(out, args[k]...)
				}
				i++
				continue
			}
		}
		if len(out)+1 > limit {
			return nil, false
		}
		out = append(out, t)
	}
	return out, true
}

// argCount is the highest #n of a body.
func argCount(body []token) int {
	n := 0
	for i := 0; i+1 < len(body); i++ {
		if body[i].kind == tParam && body[i+1].kind == tChar && len(body[i+1].s) == 1 {
			if c := body[i+1].s[0]; c >= '1' && c <= '9' && int(c-'0') > n {
				n = int(c - '0')
			}
		}
	}
	return n
}

// define reads the rest of \newcommand, \renewcommand, \providecommand or
// \def, whose name has been read, and adds the macro.
func (s *stream) define(cmd string) {
	s.skipSpaces()
	var name string
	if cmd == "def" {
		t := s.raw()
		if t.kind != tCS {
			return
		}
		name = t.s
		var params []token
		for {
			t := s.raw()
			if t.kind == tBegin || t.kind == tEOF {
				break
			}
			params = append(params, t)
		}
		body := s.group()
		s.macros[name] = &macro{args: min(argCount(params), maxMacroArgs), body: body}
		return
	}
	if s.peek().is(tChar, "*") {
		s.raw()
	}
	arg := s.argument()
	if len(arg) != 1 || arg[0].kind != tCS {
		return
	}
	name = arg[0].s
	m := &macro{}
	if n, ok := s.optional(); ok {
		m.args = countOf(n)
		if d, ok := s.optional(); ok {
			m.hasOpt, m.opt = true, d
		}
	}
	m.body = s.argument()
	if m.args == 0 {
		m.args = argCount(m.body)
	}
	m.args = min(m.args, maxMacroArgs)
	if _, exists := s.macros[name]; exists && cmd == "providecommand" {
		return
	}
	s.macros[name] = m
}

func countOf(toks []token) int {
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.s)
	}
	n := 0
	for _, r := range strings.TrimSpace(b.String()) {
		if !unicode.IsDigit(r) {
			return 0
		}
		n = n*10 + int(r-'0')
		if n > maxMacroArgs {
			return maxMacroArgs
		}
	}
	return n
}
