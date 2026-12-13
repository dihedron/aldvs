package mathtex

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// parser reads the tokens of a formula into MathML nodes.
type parser struct {
	s       *stream
	depth   int
	variant string // the math alphabet of the letters now (\mathbf...), "" for the default
	class   string // a class attribute for the letters (mathcal, mathscr)
}

// enter counts one more level of groups; false when there are too many (T-2).
func (p *parser) enter() bool {
	if p.depth >= maxDepth {
		return false
	}
	p.depth++
	return true
}

func (p *parser) leave() { p.depth-- }

func tooDeep() *mnode { return el("merror", leaf("mtext", "nested too deeply")) }

// stops says whether a token ends the list being read: } & \\ \end \right
// \middle and the end of the formula.
func stops(t token) bool {
	switch t.kind {
	case tEOF, tEnd, tAlign:
		return true
	case tCS:
		switch t.s {
		case "\\", "cr", "end", "right", "middle":
			return true
		}
	}
	return false
}

// list reads nodes up to a token that stops it, which is left unread.
func (p *parser) list() []*mnode {
	var items []*mnode
	for {
		t := p.s.peek()
		if stops(t) {
			return items
		}
		switch {
		case t.kind == tSpace || t.kind == tShift:
			p.s.raw()
		case t.kind == tSup || t.kind == tSub:
			p.s.raw()
			var base *mnode
			if n := len(items); n > 0 {
				base, items = items[n-1], items[:n-1]
			}
			items = append(items, p.scripts(base, t.kind))
		case t.is(tChar, "'"):
			items = p.primes(items)
		case t.kind == tCS && (t.s == "limits" || t.s == "nolimits" || t.s == "displaylimits"):
			p.s.raw()
			if n := len(items); n > 0 {
				it := items[n-1]
				it.limits = map[string]int{"limits": 2, "nolimits": 0, "displaylimits": 1}[t.s]
				if it.get("movablelimits") != "" {
					it.set("movablelimits", strconv.FormatBool(it.limits == 1))
				}
			}
		case t.kind == tCS && isInfix(t.s):
			p.s.raw()
			return []*mnode{p.infix(t.s, items)}
		case t.kind == tCS && isStyle(t.s):
			// \displaystyle, \color...: the rest of the group in that style
			p.s.raw()
			return append(items, p.styled(t.s))
		default:
			if n := p.atom(); n != nil {
				items = append(items, n)
			}
		}
	}
}

// primes reads the primes after a node, as TeX's \prime does:
// x' is x followed by a prime; x'^2 puts the 2 on the prime.
func (p *parser) primes(items []*mnode) []*mnode {
	n := 0
	for p.s.peek().is(tChar, "'") {
		p.s.raw()
		n++
	}
	marks := map[int]string{2: "″", 3: "‴", 4: "⁗"}
	m, ok := marks[n]
	if !ok {
		m = strings.Repeat("′", n)
	}
	mark := leaf("mo", m)
	return append(items, mark)
}

// scripts reads the script after ^ or _ and the other one if it follows,
// and puts them on base.
func (p *parser) scripts(base *mnode, first kind) *mnode {
	var sub, sup *mnode
	if first == tSup {
		sup = p.script()
	} else {
		sub = p.script()
	}
	for {
		p.s.skipSpaces()
		t := p.s.peek()
		if t.kind == tSup && sup == nil {
			p.s.raw()
			sup = p.script()
		} else if t.kind == tSub && sub == nil {
			p.s.raw()
			sub = p.script()
		} else {
			break
		}
	}
	if base == nil {
		base = el("mrow")
	}
	under, over, script := "munder", "mover", false
	if base.limits == 0 {
		under, over, script = "msub", "msup", true
	}
	var n *mnode
	switch {
	case sub != nil && sup != nil && script:
		n = el("msubsup", base, sub, sup)
	case sub != nil && sup != nil:
		n = el("munderover", base, sub, sup)
	case sub != nil:
		n = el(under, base, sub)
	default:
		n = el(over, base, sup)
	}
	if base.limits == 2 && base.tag == "mo" {
		base.set("movablelimits", "false")
	}
	return n
}

// script reads the argument of ^ or _: a group or one symbol.
func (p *parser) script() *mnode {
	p.s.skipSpaces()
	t := p.s.peek()
	if t.kind == tBegin {
		return p.atom()
	}
	if t.kind == tEOF || stops(t) {
		return el("mrow")
	}
	if t.kind == tChar && isDigit(t.s) { // x^12 is x^1 2: one digit
		p.s.raw()
		return leaf("mn", p.alpha(t.s))
	}
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	if n := p.atom(); n != nil {
		return n
	}
	return el("mrow")
}

// group reads { ... } whose { comes next.
func (p *parser) group() *mnode {
	p.s.raw()
	if !p.enter() {
		p.s.group()
		return tooDeep()
	}
	defer p.leave()
	items := p.list()
	if p.s.peek().kind == tEnd {
		p.s.raw()
	}
	return row(items)
}

// arg reads an argument as math: a group or one token.
func (p *parser) arg() *mnode {
	p.s.skipSpaces()
	t := p.s.peek()
	switch {
	case t.kind == tBegin:
		return p.group()
	case t.kind == tEOF || stops(t):
		return el("mrow")
	case t.kind == tChar && isDigit(t.s): // one token: \frac12 is 1 over 2
		p.s.raw()
		n := leaf("mn", p.alpha(t.s))
		if p.variant == "normal" {
			n.set("mathvariant", "normal")
		}
		return n
	}
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	if n := p.atom(); n != nil {
		return n
	}
	return el("mrow")
}

// sub reads tokens as a formula of their own, with the macros of this one.
func (p *parser) sub(toks []token) *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	saved := p.s.toks
	p.s.toks = nil
	p.s.push(toks)
	items := p.list()
	for p.s.peek().kind != tEOF {
		p.s.raw()
		items = append(items, p.list()...)
	}
	p.s.toks = saved
	return row(items)
}

func isDigit(s string) bool { return len(s) == 1 && s[0] >= '0' && s[0] <= '9' }

// atom reads one thing: a letter, a number, a symbol, a group or a command.
func (p *parser) atom() *mnode {
	t := p.s.peek()
	switch t.kind {
	case tBegin:
		return p.group()
	case tActive:
		p.s.raw()
		return leaf("mspace", "", "width", "0.3333em") // ~, an interword space
	case tParam:
		p.s.raw()
		return leaf("mi", "#")
	case tChar:
		p.s.raw()
		return p.char(t.s)
	case tCS:
		p.s.raw()
		return p.command(t.s)
	}
	p.s.raw()
	return nil
}

// char makes the node of a character written as itself.
func (p *parser) char(c string) *mnode {
	if isDigit(c) {
		num := c
		for {
			t := p.s.peek()
			if t.kind == tChar && isDigit(t.s) {
				p.s.raw()
				num += t.s
				continue
			}
			if t.is(tChar, ".") {
				p.s.raw()
				if n := p.s.peek(); n.kind == tChar && isDigit(n.s) {
					num += "."
					continue
				}
				p.s.push([]token{{tChar, "."}})
			}
			break
		}
		n := leaf("mn", p.alpha(num))
		if p.variant == "normal" {
			n.set("mathvariant", "normal")
		}
		return n
	}
	r, _ := utf8.DecodeRuneInString(c)
	switch c {
	case "+", "=", "<", ">", ",", ";", "!", "?", "/", ":":
		return leaf("mo", c)
	case "-":
		return leaf("mo", "−")
	case "*":
		return leaf("mo", "∗")
	case "(", "[":
		return leaf("mo", c, "form", "prefix", "stretchy", "false")
	case ")", "]":
		return leaf("mo", c, "form", "postfix", "stretchy", "false")
	case "|":
		return leaf("mi", "|")
	case ".":
		return leaf("mo", ".")
	}
	if unicode.IsLetter(r) {
		return p.letter(c)
	}
	if unicode.IsDigit(r) {
		return leaf("mn", c)
	}
	if unicode.In(r, unicode.Sm) {
		return leaf("mo", c)
	}
	return leaf("mi", c)
}

// letter makes the <mi> of a letter in the alphabet of the moment.
func (p *parser) letter(c string) *mnode {
	n := leaf("mi", p.alpha(c))
	if p.variant == "normal" {
		n.set("mathvariant", "normal")
	}
	if p.class != "" {
		n.set("class", p.class)
	}
	return n
}

// alpha writes text in the math alphabet of the moment.
func (p *parser) alpha(s string) string {
	if p.variant == "" || p.variant == "normal" {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		b.WriteRune(styled(r, p.variant))
	}
	return b.String()
}

// command makes the node of a control sequence.
func (p *parser) command(name string) *mnode {
	if sym, ok := symbols[name]; ok {
		return p.symbol(sym)
	}
	if limits, ok := functions[name]; ok {
		return p.function(name, limits)
	}
	if w, ok := spaces[name]; ok {
		return leaf("mspace", "", "width", w)
	}
	if a, ok := accents[name]; ok {
		return p.accent(a.char, a.under, a.stretch, a.accent)
	}
	if v, ok := alphabets[name]; ok {
		return p.alphabet(v)
	}
	if f, ok := commands[name]; ok {
		return f(p, name)
	}
	if strings.HasPrefix(name, "big") || strings.HasPrefix(name, "Big") {
		if lvl, ok := bigs[name]; ok {
			return p.big(name, lvl)
		}
	}
	return el("merror", leaf("mtext", `\`+name))
}

func (p *parser) symbol(sym symbol) *mnode {
	switch sym.class {
	case ord:
		return leaf("mi", p.alpha(sym.char))
	case upright:
		if p.variant != "" && p.variant != "normal" {
			return leaf("mi", p.alpha(sym.char))
		}
		return leaf("mi", sym.char, "mathvariant", "normal")
	case open:
		return leaf("mo", sym.char, "form", "prefix", "stretchy", "false")
	case close:
		return leaf("mo", sym.char, "form", "postfix", "stretchy", "false")
	case large:
		n := leaf("mo", sym.char, "largeop", "true", "movablelimits", "true")
		n.limits = 1
		return n
	case integral:
		return leaf("mo", sym.char, "largeop", "true", "movablelimits", "true")
	}
	return leaf("mo", sym.char)
}

// function makes the upright name of \sin, \lim and the like.
func (p *parser) function(name string, limits bool) *mnode {
	text := map[string]string{"liminf": "lim inf", "limsup": "lim sup"}[name]
	if text == "" {
		text = name
	}
	n := leaf("mi", text, "lspace", "0.11111em")
	if limits {
		n.set("movablelimits", "true")
		n.limits = 1
	}
	return n
}

// accent puts a mark over or under the argument.
func (p *parser) accent(char string, under, stretch, accent bool) *mnode {
	base := p.arg()
	mark := leaf("mo", char, "stretchy", strconv.FormatBool(stretch))
	tag := "mover"
	if under {
		tag = "munder"
	}
	n := el(tag, base, mark)
	if accent {
		if under {
			n.set("accentunder", "true")
		} else {
			n.set("accent", "true")
		}
	} else {
		n.limits = 2 // \overbrace{x}^{n} puts the n over the brace
	}
	return n
}

// alphabet sets its argument in a math alphabet.
func (p *parser) alphabet(a alphabetSpec) *mnode {
	saved, savedClass := p.variant, p.class
	p.variant, p.class = a.variant, a.class
	n := p.arg()
	p.variant, p.class = saved, savedClass
	return n
}

// big makes a delimiter of a fixed larger size.
func (p *parser) big(name string, level int) *mnode {
	d := p.delimiter()
	n := leaf("mo", d, "scriptlevel", strconv.Itoa(-level), "stretchy", "false")
	switch {
	case strings.HasSuffix(name, "l"):
		n.set("form", "prefix")
	case strings.HasSuffix(name, "r"):
		n.set("form", "postfix")
	case strings.HasSuffix(name, "m"):
		n.set("form", "infix")
	}
	return n
}

// delimiter reads the delimiter after \left, \right, \big...
func (p *parser) delimiter() string {
	p.s.skipSpaces()
	t := p.s.raw()
	switch t.kind {
	case tChar:
		if d, ok := fences[t.s]; ok {
			return d
		}
		return t.s
	case tCS:
		if d, ok := fences[t.s]; ok {
			return d
		}
		if d, ok := fences[`\`+t.s]; ok {
			return d
		}
		if sym, ok := symbols[t.s]; ok {
			return sym.char
		}
	}
	return ""
}

// leftRight reads \left X ... \middle Y ... \right Z.
func (p *parser) leftRight() *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	l := p.delimiter()
	items := []*mnode{leaf("mo", l, "fence", "true", "form", "prefix", "stretchy", "true")}
	for {
		items = append(items, p.list()...)
		t := p.s.peek()
		if t.is(tCS, "middle") {
			p.s.raw()
			m := p.delimiter()
			items = append(items, leaf("mo", m, "fence", "true", "form", "infix", "stretchy", "true", "symmetric", "true"))
			continue
		}
		if t.is(tCS, "right") {
			p.s.raw()
			r := p.delimiter()
			c := leaf("mo", r, "fence", "true", "form", "postfix", "stretchy", "true")
			if r == "|" || r == "‖" {
				c.set("symmetric", "true")
			}
			items = append(items, c)
			return el("mrow", items...)
		}
		if t.kind == tEOF || t.kind == tEnd || t.is(tCS, "end") {
			items = append(items, leaf("mo", "", "fence", "true", "form", "postfix", "stretchy", "true"))
			return el("mrow", items...)
		}
		p.s.raw() // & or \\ inside \left...\right: read on
	}
}

func isInfix(name string) bool {
	switch name {
	case "over", "atop", "above", "choose", "brace", "brack":
		return true
	}
	return false
}

// infix makes {a \over b} and its kin: num is what came before.
func (p *parser) infix(name string, num []*mnode) *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	var thick string
	if name == "above" {
		thick = p.dimension()
	}
	den := p.list()
	f := el("mfrac", row(num), row(den))
	switch name {
	case "atop":
		f.set("linethickness", "0")
	case "above":
		f.set("linethickness", thick)
	case "choose":
		return fenced("(", ")", f.set("linethickness", "0"))
	case "brace":
		return fenced("{", "}", f.set("linethickness", "0"))
	case "brack":
		return fenced("[", "]", f.set("linethickness", "0"))
	}
	return f
}

// fenced puts stretchy delimiters round a node, as \binom does.
func fenced(l, r string, n *mnode) *mnode {
	return el("mrow", leaf("mo", l, "fence", "true", "stretchy", "true"), n, leaf("mo", r, "fence", "true", "stretchy", "true"))
}

func isStyle(name string) bool {
	switch name {
	case "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle", "color",
		"rm", "bf", "it", "sf", "tt", "cal":
		return true
	}
	return false
}

// styled reads the rest of the group in a style: \displaystyle, \color{red}...
func (p *parser) styled(name string) *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	var attrs []string
	switch name {
	case "displaystyle":
		attrs = []string{"displaystyle", "true", "scriptlevel", "0"}
	case "textstyle":
		attrs = []string{"displaystyle", "false", "scriptlevel", "0"}
	case "scriptstyle":
		attrs = []string{"displaystyle", "false", "scriptlevel", "1"}
	case "scriptscriptstyle":
		attrs = []string{"displaystyle", "false", "scriptlevel", "2"}
	case "color":
		if c := colour(tokensText(p.s.argument())); c != "" {
			attrs = []string{"mathcolor", c}
		}
	default: // \rm, \bf...: the old font switches
		saved := p.variant
		p.variant = map[string]string{"rm": "normal", "bf": "bold", "it": "italic", "sf": "sans-serif", "tt": "monospace", "cal": "script"}[name]
		n := row(p.list())
		p.variant = saved
		return n
	}
	n := el("mstyle", row(p.list()))
	n.attrs = attrs
	return n
}

var (
	colourName = regexp.MustCompile(`^[A-Za-z]{1,32}$`)
	colourHex  = regexp.MustCompile(`^#?([0-9A-Fa-f]{3}|[0-9A-Fa-f]{6})$`)
)

// colour accepts a colour name or #rrggbb (T-7); "" for anything else.
func colour(s string) string {
	s = strings.TrimSpace(s)
	switch {
	case colourName.MatchString(s):
		return s
	case colourHex.MatchString(s):
		return "#" + strings.TrimPrefix(s, "#")
	}
	return ""
}

// tokensText writes tokens back as text.
func tokensText(toks []token) string {
	var b strings.Builder
	for _, t := range toks {
		if t.kind == tCS {
			b.WriteString(`\` + t.s)
		} else {
			b.WriteString(t.s)
		}
	}
	return b.String()
}

var dimension = regexp.MustCompile(`^\s*(-?[0-9]*\.?[0-9]+)\s*(em|ex|pt|mm|cm|in|mu|px|pc|bp)\s*$`)

// toEm turns a TeX length into a MathML one; "" when it is not one (T-7).
func toEm(s string) string {
	m := dimension.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v > 1000 || v < -1000 {
		return ""
	}
	if m[2] == "mu" {
		return fmt.Sprintf("%.4gem", v/18)
	}
	return strconv.FormatFloat(v, 'g', 4, 64) + m[2]
}

// dimension reads a length written after \kern, \above...: digits and a unit.
func (p *parser) dimension() string {
	p.s.skipSpaces()
	var b strings.Builder
	for i := 0; i < 16; i++ {
		t := p.s.peek()
		if t.kind != tChar {
			break
		}
		r, _ := utf8.DecodeRuneInString(t.s)
		if (r < '0' || r > '9') && r != '.' && r != '-' && (r < 'a' || r > 'z') {
			break
		}
		p.s.raw()
		b.WriteString(t.s)
		if toEm(b.String()) != "" && (strings.HasSuffix(b.String(), "m") || strings.HasSuffix(b.String(), "t") ||
			strings.HasSuffix(b.String(), "x") || strings.HasSuffix(b.String(), "n") || strings.HasSuffix(b.String(), "u") ||
			strings.HasSuffix(b.String(), "c") || strings.HasSuffix(b.String(), "p")) {
			break
		}
	}
	return toEm(b.String())
}
