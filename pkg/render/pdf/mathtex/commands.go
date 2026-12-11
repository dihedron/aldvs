package mathtex

import (
	"strconv"
	"strings"
	"unicode"
)

type alphabetSpec struct{ variant, class string }

// alphabets are the commands that set letters in a math alphabet.
var alphabets = map[string]alphabetSpec{
	"mathbf": {"bold", ""}, "mathit": {"italic", ""}, "mathrm": {"normal", ""},
	"mathsf": {"sans-serif", ""}, "mathtt": {"monospace", ""}, "mathbb": {"double-struck", ""},
	"mathcal": {"script", "mathcal"}, "mathscr": {"script", "mathscr"}, "mathfrak": {"fraktur", ""},
	"mathnormal": {"", ""}, "boldsymbol": {"bold-italic", ""}, "bm": {"bold-italic", ""},
	"pmb": {"bold-italic", ""}, "mathbfit": {"bold-italic", ""}, "mathsfit": {"sans-serif-italic", ""},
	"mathbfsf": {"bold-sans-serif", ""}, "Bbb": {"double-struck", ""}, "mathds": {"double-struck", ""},
}

// bigs are the delimiter sizes, by how much larger than normal they are.
var bigs = map[string]int{
	"big": 1, "bigl": 1, "bigr": 1, "bigm": 1, "Big": 2, "Bigl": 2, "Bigr": 2, "Bigm": 2,
	"bigg": 3, "biggl": 3, "biggr": 3, "biggm": 3, "Bigg": 4, "Biggl": 4, "Biggr": 4, "Biggm": 4,
}

var commands map[string]func(*parser, string) *mnode

func init() {
	commands = map[string]func(*parser, string) *mnode{
		"frac":    frac,
		"dfrac":   frac,
		"tfrac":   frac,
		"cfrac":   frac,
		"binom":   binom,
		"dbinom":  binom,
		"tbinom":  binom,
		"genfrac": genfrac,
		"sqrt":    sqrt,
		"left":    func(p *parser, _ string) *mnode { return p.leftRight() },
		"operatorname": func(p *parser, _ string) *mnode {
			limits := false
			if p.s.peek().is(tChar, "*") {
				p.s.raw()
				limits = true
			}
			n := leaf("mi", plainText(p.s.argument()), "lspace", "0.11111em")
			if limits {
				n.set("movablelimits", "true")
				n.limits = 1
			}
			return n
		},
		"mathop": func(p *parser, _ string) *mnode {
			n := p.arg()
			n.limits = 1
			return n
		},
		"overset":    func(p *parser, _ string) *mnode { top := p.arg(); return el("mover", p.arg(), top) },
		"stackrel":   func(p *parser, _ string) *mnode { top := p.arg(); return el("mover", p.arg(), top) },
		"underset":   func(p *parser, _ string) *mnode { bot := p.arg(); return el("munder", p.arg(), bot) },
		"text":       text,
		"textrm":     text,
		"textnormal": text,
		"textup":     text,
		"mbox":       text,
		"hbox":       text,
		"textbf":     text,
		"textit":     text,
		"textsf":     text,
		"texttt":     text,
		"emph":       text,
		"url":        text,
		"boxed":      func(p *parser, _ string) *mnode { return el("menclose", p.arg()).set("notation", "box") },
		// a rule, as TeX draws them: Latin Modern Math has no ‾ to stretch
		"overline":  func(p *parser, _ string) *mnode { return el("menclose", p.arg()).set("notation", "top") },
		"underline": func(p *parser, _ string) *mnode { return el("menclose", p.arg()).set("notation", "bottom") },
		"cancel":    func(p *parser, _ string) *mnode { return el("menclose", p.arg()).set("notation", "updiagonalstrike") },
		"bcancel":   func(p *parser, _ string) *mnode { return el("menclose", p.arg()).set("notation", "downdiagonalstrike") },
		"xcancel": func(p *parser, _ string) *mnode {
			return el("menclose", p.arg()).set("notation", "updiagonalstrike downdiagonalstrike")
		},
		"phantom": func(p *parser, _ string) *mnode { return el("mphantom", p.arg()) },
		"hphantom": func(p *parser, _ string) *mnode {
			return el("mpadded", el("mphantom", p.arg())).set("height", "0").set("depth", "0")
		},
		"vphantom": func(p *parser, _ string) *mnode { return el("mpadded", el("mphantom", p.arg())).set("width", "0") },
		"smash": func(p *parser, _ string) *mnode {
			p.s.optional()
			return el("mpadded", p.arg()).set("height", "0").set("depth", "0")
		},
		"llap": lap, "rlap": lap, "clap": lap, "mathllap": lap, "mathrlap": lap, "mathclap": lap,
		"mathstrut": func(*parser, string) *mnode { return el("mphantom", leaf("mo", "(")) },
		"strut":     func(*parser, string) *mnode { return el("mphantom", leaf("mo", "(")) },
		"textcolor": func(p *parser, _ string) *mnode {
			c := colour(tokensText(p.s.argument()))
			n := el("mstyle", p.arg())
			if c != "" {
				n.set("mathcolor", c)
			}
			return n
		},
		"colorbox": func(p *parser, _ string) *mnode {
			c := colour(tokensText(p.s.argument()))
			n := el("mpadded", text(p, "text"))
			if c != "" {
				n.set("mathbackground", c)
			}
			return n
		},
		"not":        not,
		"bmod":       func(*parser, string) *mnode { return leaf("mo", "mod", "lspace", "0.2222em", "rspace", "0.2222em") },
		"pmod":       pmod,
		"mod":        pmod,
		"pod":        pmod,
		"hspace":     func(p *parser, _ string) *mnode { p.s.peek(); return space(tokensText(p.s.argument())) },
		"mspace":     func(p *parser, _ string) *mnode { return space(tokensText(p.s.argument())) },
		"kern":       func(p *parser, _ string) *mnode { return space(p.dimension()) },
		"mkern":      func(p *parser, _ string) *mnode { return space(p.dimension()) },
		"hskip":      func(p *parser, _ string) *mnode { return space(p.dimension()) },
		"mskip":      func(p *parser, _ string) *mnode { return space(p.dimension()) },
		"hfill":      func(*parser, string) *mnode { return nil },
		"quad":       func(*parser, string) *mnode { return leaf("mspace", "", "width", "1em") },
		"newcommand": define, "renewcommand": define, "providecommand": define, "def": define,
		"label": drop, "tag": drop, "notag": dropNone, "nonumber": dropNone, "hline": dropNone, "newline": dropNone,
		"begin": environment,
		"substack": func(p *parser, _ string) *mnode {
			toks := p.s.argument()
			saved := p.s.toks
			p.s.toks = nil
			p.s.push(append(toks, token{tCS, "end"}, token{tBegin, "{"}, token{tChar, "s"}, token{tEnd, "}"}))
			n := p.table("subarray", "c")
			p.s.toks = saved
			return n
		},
		"xrightarrow": xarrow, "xleftarrow": xarrow, "xRightarrow": xarrow, "xLeftarrow": xarrow,
		"xleftrightarrow": xarrow, "xLeftrightarrow": xarrow, "xmapsto": xarrow, "xhookrightarrow": xarrow,
		"xhookleftarrow": xarrow, "xrightharpoonup": xarrow, "xrightharpoondown": xarrow, "xrightleftharpoons": xarrow,
		"href":    href,
		"char":    char,
		"unicode": func(p *parser, _ string) *mnode { return codepoint(p, tokensText(p.s.argument())) },
		"mathchoice": func(p *parser, _ string) *mnode {
			var choice []token
			for i := 0; i < 4; i++ {
				if a := p.s.argument(); i == 1 {
					choice = a
				}
			}
			return p.sub(choice)
		},
		"raisebox": func(p *parser, _ string) *mnode {
			d := toEm(tokensText(p.s.argument()))
			n := el("mpadded", text(p, "text"))
			if d != "" {
				n.set("voffset", d)
			}
			return n
		},
		"rule": func(p *parser, _ string) *mnode {
			p.s.optional()
			w, h := toEm(tokensText(p.s.argument())), toEm(tokensText(p.s.argument()))
			return el("mspace").set("width", w).set("height", h).set("mathbackground", "black")
		},
		"verb":  verb,
		"ce":    func(p *parser, _ string) *mnode { return p.chem(p.s.argument(), false) },
		"pu":    func(p *parser, _ string) *mnode { return p.chem(p.s.argument(), true) },
		"dotsc": sym("…"), "dotsb": sym("⋯"), "dotsm": sym("⋯"), "dotsi": sym("⋯"), "dotso": sym("…"),
		"{": func(*parser, string) *mnode { return leaf("mo", "{", "form", "prefix", "stretchy", "false") },
		"}": func(*parser, string) *mnode { return leaf("mo", "}", "form", "postfix", "stretchy", "false") },
	}
}

func sym(c string) func(*parser, string) *mnode {
	return func(*parser, string) *mnode { return leaf("mi", c) }
}

func drop(p *parser, _ string) *mnode { p.s.argument(); return nil }

func dropNone(*parser, string) *mnode { return nil }

func define(p *parser, name string) *mnode { p.s.define(name); return nil }

func frac(p *parser, name string) *mnode {
	num := p.arg()
	f := el("mfrac", num, p.arg())
	switch name {
	case "dfrac", "cfrac":
		f.set("displaystyle", "true")
	case "tfrac":
		f.set("displaystyle", "false")
	}
	return f
}

func binom(p *parser, name string) *mnode {
	top := p.arg()
	f := el("mfrac", top, p.arg()).set("linethickness", "0")
	switch name {
	case "dbinom":
		f.set("displaystyle", "true")
	case "tbinom":
		f.set("displaystyle", "false")
	}
	return fenced("(", ")", f)
}

// genfrac reads \genfrac{left}{right}{thickness}{style}{num}{den}.
func genfrac(p *parser, _ string) *mnode {
	l := tokensText(p.s.argument())
	r := tokensText(p.s.argument())
	thick := toEm(tokensText(p.s.argument()))
	style := strings.TrimSpace(tokensText(p.s.argument()))
	num := p.arg()
	f := el("mfrac", num, p.arg())
	if thick != "" {
		f.set("linethickness", thick)
	}
	switch style {
	case "0":
		f.set("displaystyle", "true")
	case "1", "2", "3":
		f.set("displaystyle", "false")
	}
	if l == "" && r == "" {
		return f
	}
	return fenced(fenceOf(l), fenceOf(r), f)
}

func fenceOf(s string) string {
	s = strings.TrimSpace(s)
	if d, ok := fences[strings.TrimPrefix(s, `\`)]; ok {
		return d
	}
	if d, ok := fences[s]; ok {
		return d
	}
	return s
}

func sqrt(p *parser, _ string) *mnode {
	if idx, ok := p.s.optional(); ok {
		i := p.sub(idx)
		return el("mroot", p.arg(), i)
	}
	return el("msqrt", p.arg())
}

func lap(p *parser, name string) *mnode {
	n := el("mpadded", p.arg()).set("width", "0")
	switch strings.TrimPrefix(name, "math") {
	case "llap":
		n.set("lspace", "-1width")
	case "clap":
		n.set("lspace", "-0.5width")
	}
	return n
}

// not puts a slash through the next symbol: \not= is ≠.
func not(p *parser, _ string) *mnode {
	n := p.atom()
	if n == nil {
		return leaf("mo", "⧸")
	}
	negated := map[string]string{"=": "≠", "<": "≮", ">": "≯", "∈": "∉", "∋": "∌", "≤": "≰", "≥": "≱",
		"⊂": "⊄", "⊃": "⊅", "⊆": "⊈", "⊇": "⊉", "∼": "≁", "≃": "≄", "≅": "≇", "≈": "≉", "≡": "≢",
		"∣": "∤", "∥": "∦", "≺": "⊀", "≻": "⊁", "∃": "∄"}
	if neg, ok := negated[n.text]; ok && len(n.kids) == 0 {
		n.text = neg
		return n
	}
	if len(n.kids) == 0 {
		n.text += "̸"
	}
	return n
}

func pmod(p *parser, name string) *mnode {
	arg := p.arg()
	if name == "mod" {
		return el("mrow", leaf("mspace", "", "width", "1em"), leaf("mi", "mod"), leaf("mspace", "", "width", "0.1667em"), arg)
	}
	items := []*mnode{leaf("mspace", "", "width", "1em"), leaf("mo", "(", "form", "prefix", "stretchy", "false")}
	if name == "pmod" {
		items = append(items, leaf("mi", "mod"), leaf("mspace", "", "width", "0.3333em"))
	}
	return el("mrow", append(items, arg, leaf("mo", ")", "form", "postfix", "stretchy", "false"))...)
}

func space(s string) *mnode {
	w := toEm(s)
	if w == "" {
		return nil
	}
	return leaf("mspace", "", "width", w)
}

// xarrow makes \xrightarrow[below]{above}: an arrow as wide as its words.
func xarrow(p *parser, name string) *mnode {
	arrows := map[string]string{"xrightarrow": "→", "xleftarrow": "←", "xRightarrow": "⇒", "xLeftarrow": "⇐",
		"xleftrightarrow": "↔", "xLeftrightarrow": "⇔", "xmapsto": "↦", "xhookrightarrow": "↪", "xhookleftarrow": "↩",
		"xrightharpoonup": "⇀", "xrightharpoondown": "⇁", "xrightleftharpoons": "⇌"}
	arrow := leaf("mo", arrows[name], "stretchy", "true")
	below, hasBelow := p.s.optional()
	above := p.arg()
	pad := func(n *mnode) *mnode {
		return el("mpadded", n).set("width", "+0.6em").set("lspace", "0.3em")
	}
	if hasBelow {
		return el("munderover", arrow, pad(p.sub(below)), pad(above))
	}
	return el("mover", arrow, pad(above))
}

// href links its text when the address is a web or mail one (T-7).
func href(p *parser, _ string) *mnode {
	url := strings.TrimSpace(tokensText(p.s.argument()))
	n := el("mrow", p.arg())
	if strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "mailto:") {
		n.set("href", url)
	}
	return n
}

// char reads \char followed by a number: decimal, "hex or 'octal.
func char(p *parser, _ string) *mnode {
	p.s.skipSpaces()
	var b strings.Builder
	for i := 0; i < 10; i++ {
		t := p.s.peek()
		if t.kind != tChar || !(unicode.IsDigit([]rune(t.s)[0]) || strings.ContainsAny(t.s, `"'ABCDEFabcdef`)) {
			break
		}
		p.s.raw()
		b.WriteString(t.s)
	}
	s := b.String()
	base := 10
	switch {
	case strings.HasPrefix(s, `"`):
		base, s = 16, s[1:]
	case strings.HasPrefix(s, "'"):
		base, s = 8, s[1:]
	}
	v, err := strconv.ParseInt(s, base, 32)
	if err != nil {
		return nil
	}
	return codepointNode(rune(v))
}

func codepoint(p *parser, s string) *mnode {
	s = strings.TrimSpace(s)
	base := 10
	if t, ok := strings.CutPrefix(strings.ToLower(s), "x"); ok {
		base, s = 16, t
	}
	v, err := strconv.ParseInt(s, base, 32)
	if err != nil {
		return nil
	}
	return codepointNode(rune(v))
}

func codepointNode(r rune) *mnode {
	if r <= 0 || r > unicode.MaxRune || (r >= 0xD800 && r <= 0xDFFF) || unicode.IsControl(r) || r == 0xFFFE || r == 0xFFFF {
		return nil
	}
	if unicode.IsLetter(r) {
		return leaf("mi", string(r))
	}
	if unicode.IsDigit(r) {
		return leaf("mn", string(r))
	}
	return leaf("mo", string(r))
}

// verb reads \verb|text| up to the second delimiter.
func verb(p *parser, _ string) *mnode {
	d := p.s.raw()
	var b strings.Builder
	for {
		t := p.s.raw()
		if t.kind == tEOF || (t.kind == d.kind && t.s == d.s) {
			break
		}
		if t.kind == tCS {
			b.WriteString(`\` + t.s)
		} else {
			b.WriteString(t.s)
		}
	}
	return leaf("mtext", b.String(), "mathvariant", "monospace")
}

// plainText writes tokens as text: the letters of \operatorname{rank}.
func plainText(toks []token) string {
	var b strings.Builder
	for _, t := range toks {
		switch t.kind {
		case tCS:
			if t.s == "," || t.s == " " {
				b.WriteString(" ")
			} else if c, ok := textEscapes[t.s]; ok {
				b.WriteString(c)
			}
		case tSpace:
			b.WriteString(" ")
		case tBegin, tEnd:
		default:
			b.WriteString(t.s)
		}
	}
	return b.String()
}

var textEscapes = map[string]string{
	"{": "{", "}": "}", "$": "$", "%": "%", "&": "&", "_": "_", "#": "#", " ": " ", "textbackslash": `\`,
	"textasciitilde": "~", "textasciicircum": "^", "ldots": "…", "dots": "…", "textendash": "–", "textemdash": "—",
	"S": "§", "P": "¶", "copyright": "©", "pounds": "£", "dag": "†", "ddag": "‡", "quad": " ", "qquad": "  ",
	"textdegree": "°", "degree": "°", "-": "",
}

// text reads \text{...}: words, with $...$ inside set as math again.
func text(p *parser, name string) *mnode {
	toks := p.s.argument()
	variant := map[string]string{"textbf": "bold", "textit": "italic", "emph": "italic", "textsf": "sans-serif", "texttt": "monospace", "url": "monospace"}[name]
	var items []*mnode
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			n := leaf("mtext", strings.ReplaceAll(b.String(), " ", " "))
			if variant != "" {
				n.set("mathvariant", variant)
			}
			items = append(items, n)
			b.Reset()
		}
	}
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch t.kind {
		case tShift:
			j := i + 1
			for j < len(toks) && toks[j].kind != tShift {
				j++
			}
			flush()
			items = append(items, p.sub(toks[i+1:min(j, len(toks))]))
			i = j
		case tCS:
			if c, ok := textEscapes[t.s]; ok {
				b.WriteString(c)
			} else if t.s == "textcolor" || t.s == "textbf" || t.s == "textit" || t.s == "text" {
				// a command of text inside text: its argument as text
				continue
			} else {
				b.WriteString(`\` + t.s)
			}
		case tSpace, tActive:
			b.WriteString(" ")
		case tBegin, tEnd:
		default:
			b.WriteString(t.s)
		}
	}
	flush()
	if len(items) == 0 {
		return leaf("mtext", "")
	}
	return row(items)
}
