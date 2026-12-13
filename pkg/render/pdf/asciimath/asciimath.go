// Package asciimath turns AsciiMath, the default notation of AsciiDoc's stem,
// into MathML, which the math engine reads (package mathml). It follows the
// grammar of the AsciiMath reference:
//
//	expr  = iexpr+
//	iexpr = simple [ "/" simple ] | simple "_" simple [ "^" simple ] | simple "^" simple
//	simple = symbol | number | "text" | unary simple | binary simple simple
//	       | left expr right
//
// The symbol table is in symbols.go. A formula the converter cannot read is an
// error that says where.
package asciimath

import (
	"fmt"
	"strings"
	"unicode"
)

// Limits on what is read: a formula is a line or two, and the parser recurses
// on groups.
const (
	maxLen   = 1 << 16
	maxDepth = 64
)

// ToMathML converts AsciiMath, the content of a formula without its
// delimiters, to a MathML <math> element. display sets display="block".
func ToMathML(src string, display bool) (string, error) {
	if strings.TrimSpace(src) == "" {
		return "", fmt.Errorf("asciimath: empty formula")
	}
	if len(src) > maxLen {
		return "", fmt.Errorf("asciimath: the formula is longer than %d bytes", maxLen)
	}
	p := &parser{src: []rune(src), display: display}
	items, err := p.expr(0, nil)
	if err != nil {
		return "", fmt.Errorf("asciimath: %w, at position %d of %q", err, p.pos, src)
	}
	if p.pos < len(p.src) {
		return "", fmt.Errorf("asciimath: unmatched closing bracket at position %d of %q", p.pos, src)
	}
	mode := "inline"
	if display {
		mode = "block"
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, `<math xmlns="http://www.w3.org/1998/Math/MathML" display="%s"><mrow>`, mode)
	for _, n := range items {
		n.write(&sb)
	}
	sb.WriteString(`</mrow></math>`)
	return sb.String(), nil
}

// node is an element of the MathML being built.
type node struct {
	tag   string
	attr  [][2]string
	text  string
	items []*node
}

func el(tag string, items ...*node) *node { return &node{tag: tag, items: items} }
func leaf(tag, text string) *node         { return &node{tag: tag, text: text} }
func (n *node) with(k, v string) *node {
	for i := range n.attr {
		if n.attr[i][0] == k {
			n.attr[i][1] = v
			return n
		}
	}
	n.attr = append(n.attr, [2]string{k, v})
	return n
}
func row(items ...*node) *node { return el("mrow", items...) }
func (n *node) isGroup() bool  { return n.tag == "mrow" && len(n.items) > 0 }

func (n *node) write(sb *strings.Builder) {
	sb.WriteByte('<')
	sb.WriteString(n.tag)
	for _, a := range n.attr {
		sb.WriteString(` ` + a[0] + `="` + escape(a[1]) + `"`)
	}
	sb.WriteByte('>')
	sb.WriteString(escape(n.text))
	for _, c := range n.items {
		c.write(sb)
	}
	sb.WriteString("</" + n.tag + ">")
}

func escape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

type parser struct {
	src     []rune
	pos     int
	display bool
}

func (p *parser) skip() {
	for p.pos < len(p.src) && unicode.IsSpace(p.src[p.pos]) {
		p.pos++
	}
}

// symbolAt is the longest name of the table that starts at the current
// position, and its length.
func (p *parser) symbolAt() (string, symbol, bool) {
	rest := string(p.src[p.pos:min(p.pos+12, len(p.src))])
	for n := len(rest); n > 0; n-- {
		if !strings.HasPrefix(rest, rest[:n]) {
			continue
		}
		if s, ok := table[rest[:n]]; ok {
			// a word of letters is a symbol only if it ends the word: "sinx" is s i n x
			// in the reference, but "sin x" and "sin(x)" are the function; the table
			// is tried longest first, which gives the reference's reading.
			return rest[:n], s, true
		}
	}
	return "", symbol{}, false
}

// peekOp tells whether the next token is the operator s.
func (p *parser) peekOp(s string) bool {
	p.skip()
	return strings.HasPrefix(string(p.src[p.pos:min(p.pos+len(s), len(p.src))]), s)
}

// expr reads simple expressions until a closing bracket or the end. A
// fraction is a "/" between two of them.
func (p *parser) expr(depth int, _ *node) ([]*node, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("brackets nested more than %d deep", maxDepth)
	}
	var out []*node
	for {
		p.skip()
		if p.pos >= len(p.src) {
			return out, nil
		}
		if name, s, ok := p.symbolAt(); ok && s.k == kRight {
			_ = name
			return out, nil
		}
		n, err := p.iexpr(depth)
		if err != nil {
			return nil, err
		}
		for p.peekOp("/") && !p.peekOp("//") {
			p.pos++
			d, err := p.iexpr(depth)
			if err != nil {
				return nil, err
			}
			n = el("mfrac", unwrap(n), unwrap(d))
		}
		out = append(out, n)
		// A function name is set off from its argument by a thin space, but
		// not from a bracket: sin x, sin(x).
		if n.tag == "mi" && len([]rune(n.text)) > 1 && p.operandFollows() {
			out = append(out, el("mspace").with("width", "0.1667em"))
		}
	}
}

// operandFollows tells whether the next token is an operand that is not a
// bracket or an operator.
func (p *parser) operandFollows() bool {
	p.skip()
	if p.pos >= len(p.src) {
		return false
	}
	if _, s, ok := p.symbolAt(); ok {
		return s.k == kIdent || s.k == kFunc || s.k == kUnary || s.k == kBinary || s.k == kBigOp
	}
	r := p.src[p.pos]
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// unwrap drops the outer brackets of a group that is the operand of a
// fraction: (a+b)/c is a fraction of a+b, not of (a+b).
func unwrap(n *node) *node {
	if n.isGroup() && n.tag == "mrow" && len(n.items) >= 2 {
		f, l := n.items[0], n.items[len(n.items)-1]
		if f.tag == "mo" && l.tag == "mo" && (f.text == "(" && l.text == ")" || f.text == "[" && l.text == "]" || f.text == "{" && l.text == "}") {
			return row(n.items[1 : len(n.items)-1]...)
		}
	}
	return n
}

// iexpr is a simple expression with its subscript and superscript.
func (p *parser) iexpr(depth int) (*node, error) {
	base, big, err := p.simple(depth)
	if err != nil {
		return nil, err
	}
	var sub, sup *node
	for {
		switch {
		case sub == nil && p.peekOp("_") && !p.peekOp("_|_"):
			p.pos++
			if sub, err = p.script(depth); err != nil {
				return nil, err
			}
		case sup == nil && p.peekOp("^") && !p.peekOp("^^"):
			p.pos++
			if sup, err = p.script(depth); err != nil {
				return nil, err
			}
		default:
			return scripts(base, sub, sup, big && p.display), nil
		}
	}
}

func (p *parser) script(depth int) (*node, error) {
	n, _, err := p.simple(depth)
	if err != nil {
		return nil, err
	}
	return unwrap(n), nil
}

func scripts(base, sub, sup *node, limits bool) *node {
	switch {
	case sub == nil && sup == nil:
		return base
	case limits && sub != nil && sup != nil:
		return el("munderover", base, sub, sup)
	case limits && sub != nil:
		return el("munder", base, sub)
	case limits:
		return el("mover", base, sup)
	case sub != nil && sup != nil:
		return el("msubsup", base, sub, sup)
	case sub != nil:
		return el("msub", base, sub)
	}
	return el("msup", base, sup)
}

// simple reads one operand. The second result says it takes limits.
func (p *parser) simple(depth int) (*node, bool, error) {
	if depth > maxDepth {
		return nil, false, fmt.Errorf("formula nested more than %d deep", maxDepth)
	}
	p.skip()
	if p.pos >= len(p.src) {
		return nil, false, fmt.Errorf("the formula ends where an operand is expected")
	}
	r := p.src[p.pos]
	switch {
	case r == '"':
		end := p.pos + 1
		for end < len(p.src) && p.src[end] != '"' {
			end++
		}
		if end >= len(p.src) {
			return nil, false, fmt.Errorf(`a " that is not closed`)
		}
		s := string(p.src[p.pos+1 : end])
		p.pos = end + 1
		return leaf("mtext", s), false, nil
	case unicode.IsDigit(r):
		start := p.pos
		for p.pos < len(p.src) && unicode.IsDigit(p.src[p.pos]) {
			p.pos++
		}
		if p.pos+1 < len(p.src) && p.src[p.pos] == '.' && unicode.IsDigit(p.src[p.pos+1]) {
			p.pos++
			for p.pos < len(p.src) && unicode.IsDigit(p.src[p.pos]) {
				p.pos++
			}
		}
		return leaf("mn", string(p.src[start:p.pos])), false, nil
	}
	name, s, ok := p.symbolAt()
	if !ok {
		// a letter is a variable; any other character is itself
		p.pos++
		if unicode.IsLetter(r) {
			return leaf("mi", string(r)), false, nil
		}
		return leaf("mo", string(r)), false, nil
	}
	p.pos += len([]rune(name))
	switch s.k {
	case kOp:
		return leaf("mo", s.out), false, nil
	case kIdent:
		return leaf("mi", s.out), false, nil
	case kFunc:
		n := leaf("mi", s.out)
		if strings.HasPrefix(s.out, "lim") || strings.HasPrefix(s.out, "Lim") {
			return n, true, nil
		}
		return n, false, nil
	case kBigOp:
		n := leaf("mo", s.out).with("largeop", "true")
		return n, s.attr != "side", nil
	case kSpace:
		return el("mspace").with("width", s.attr+"em"), false, nil
	case kLeft:
		return p.group(s.out, depth)
	case kRight:
		return nil, false, fmt.Errorf("unexpected closing bracket")
	case kUnary:
		n, err := p.unary(s, depth+1)
		return n, false, err
	case kBinary:
		n, err := p.binary(s, depth+1)
		return n, false, err
	}
	return nil, false, fmt.Errorf("unknown symbol %q", name)
}

// group reads what is between a left bracket and its right one. A group of
// bracketed rows separated by commas is a matrix.
func (p *parser) group(open string, depth int) (*node, bool, error) {
	items, err := p.expr(depth+1, nil)
	if err != nil {
		return nil, false, err
	}
	closeText := ""
	if p.pos < len(p.src) {
		name, s, _ := p.symbolAt()
		closeText = s.out
		p.pos += len([]rune(name))
	}
	if m := matrix(items, open, closeText); m != nil {
		return m, false, nil
	}
	out := []*node{}
	if open != "" {
		out = append(out, leaf("mo", open).with("stretchy", "true").with("fence", "true"))
	}
	out = append(out, items...)
	if closeText != "" {
		out = append(out, leaf("mo", closeText).with("stretchy", "true").with("fence", "true"))
	}
	return row(out...), false, nil
}

// matrix recognises [[a,b],[c,d]]: a bracket round bracketed rows that are
// separated by commas and have the same number of cells.
func matrix(items []*node, open, closeText string) *node {
	var rows [][]*node
	for i, it := range items {
		if i%2 == 1 {
			if it.tag != "mo" || it.text != "," {
				return nil
			}
			continue
		}
		cells, ok := bracketRow(it)
		if !ok {
			return nil
		}
		rows = append(rows, cells)
	}
	if len(rows) == 0 || len(items)%2 == 0 || len(rows) < 2 && (len(rows) != 1 || len(items) != 1) {
		return nil
	}
	table := el("mtable")
	for _, r := range rows {
		if len(r) != len(rows[0]) {
			return nil
		}
		tr := el("mtr")
		for _, c := range r {
			tr.items = append(tr.items, el("mtd", c))
		}
		table.items = append(table.items, tr)
	}
	out := []*node{}
	if open != "" {
		out = append(out, leaf("mo", open).with("stretchy", "true").with("fence", "true"))
	}
	out = append(out, table)
	if closeText != "" {
		out = append(out, leaf("mo", closeText).with("stretchy", "true").with("fence", "true"))
	}
	return row(out...)
}

// bracketRow splits a [a, b, c] group into its cells.
func bracketRow(n *node) ([]*node, bool) {
	if n.tag != "mrow" || len(n.items) < 3 {
		return nil, false
	}
	f, l := n.items[0], n.items[len(n.items)-1]
	if f.tag != "mo" || l.tag != "mo" || f.text != "[" || l.text != "]" {
		return nil, false
	}
	var cells []*node
	cur := []*node{}
	for _, it := range n.items[1 : len(n.items)-1] {
		if it.tag == "mo" && it.text == "," {
			cells = append(cells, row(cur...))
			cur = nil
			continue
		}
		cur = append(cur, it)
	}
	return append(cells, row(cur...)), true
}

func (p *parser) operand(depth int) (*node, error) {
	n, _, err := p.simple(depth + 1)
	if err != nil {
		return nil, err
	}
	return unwrap(n), nil
}

// accents are the marks over or under an operand: the glyph, and whether it
// goes under.
var accents = map[string]struct {
	glyph string
	under bool
}{
	"hat": {"ˆ", false}, "bar": {"¯", false}, "vec": {"\u20D7", false}, "dot": {"˙", false},
	"ddot": {"¨", false}, "tilde": {"˜", false}, "ul": {"̲", true},
}

var variants = map[string]string{
	"bb": "bold", "bbb": "double-struck", "cc": "script", "tt": "monospace", "fr": "fraktur", "sf": "sans-serif",
}

func (p *parser) unary(s symbol, depth int) (*node, error) {
	if s.out == "text" || s.out == "mbox" {
		p.skip()
		if p.pos < len(p.src) && p.src[p.pos] == '(' {
			end := p.pos + 1
			for end < len(p.src) && p.src[end] != ')' {
				end++
			}
			if end >= len(p.src) {
				return nil, fmt.Errorf("text( that is not closed")
			}
			t := string(p.src[p.pos+1 : end])
			p.pos = end + 1
			return leaf("mtext", t), nil
		}
	}
	a, err := p.operand(depth)
	if err != nil {
		return nil, err
	}
	switch s.out {
	case "sqrt":
		return el("msqrt", a), nil
	case "abs", "norm", "floor", "ceil":
		l, r := "|", "|"
		switch s.out {
		case "norm":
			l, r = "‖", "‖"
		case "floor":
			l, r = "⌊", "⌋"
		case "ceil":
			l, r = "⌈", "⌉"
		}
		return row(leaf("mo", l).with("stretchy", "true").with("fence", "true"), a, leaf("mo", r).with("stretchy", "true").with("fence", "true")), nil
	case "text", "mbox":
		return leaf("mtext", plain(a)), nil
	case "cancel":
		return el("menclose", a).with("notation", "updiagonalstrike"), nil
	}
	if v, ok := variants[s.out]; ok {
		a.variant(v)
		return a, nil
	}
	if ac, ok := accents[s.out]; ok {
		tag := "mover"
		if ac.under {
			tag = "munder"
		}
		return el(tag, a, leaf("mo", ac.glyph)).with("accent", "true"), nil
	}
	return nil, fmt.Errorf("unknown function %q", s.out)
}

// variant sets mathvariant on the identifiers under n: the reader applies it
// to <mi> only, so a variant on <mstyle> would be lost.
func (n *node) variant(v string) {
	if n.tag == "mi" {
		n.with("mathvariant", v)
	}
	for _, c := range n.items {
		c.variant(v)
	}
}

// plain is the text of a node, for the argument of text.
func plain(n *node) string {
	s := n.text
	for _, c := range n.items {
		s += plain(c)
	}
	return s
}

func (p *parser) binary(s symbol, depth int) (*node, error) {
	a, err := p.operand(depth)
	if err != nil {
		return nil, err
	}
	b, err := p.operand(depth)
	if err != nil {
		return nil, err
	}
	switch s.out {
	case "frac":
		return el("mfrac", a, b), nil
	case "root":
		return el("mroot", b, a), nil
	case "stackrel", "overset":
		return el("mover", b, a), nil
	}
	return el("munder", b, a), nil // underset
}
