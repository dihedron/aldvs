package mathtex

import (
	"strings"
	"unicode"
)

// chemArrows are the arrows of mhchem, longest first so that <=>> is not
// read as <=> and >.
// shortcut: <=>> and <<=> are drawn as ⇌, without the longer half; draw them
// when someone needs the difference.
var chemArrows = []struct{ text, char string }{
	{"<=>>", "⇌"}, {"<<=>", "⇌"}, {"<-->", "⇄"}, {"<=>", "⇌"}, {"<->", "↔"},
	{"->", "→"}, {"<-", "←"},
}

// chem reads the argument of \ce, or of \pu when units is true: the
// formulas, equations and units of mhchem (.specs/aldvs-texmath.md).
func (p *parser) chem(toks []token, units bool) *mnode {
	if !p.enter() {
		return tooDeep()
	}
	defer p.leave()
	if units {
		return row(p.units(toks))
	}
	return row(p.formula(toks))
}

// formula reads a chemical formula or equation. A word starts after a space,
// a * or a ·: a number there is a coefficient; after an element or a
// bracket it is a count, set below.
func (p *parser) formula(toks []token) []*mnode {
	if !p.enter() {
		return []*mnode{tooDeep()}
	}
	defer p.leave()
	var items []*mnode
	start := true // at the start of a word
	last := func() *mnode {
		if len(items) == 0 {
			return nil
		}
		return items[len(items)-1]
	}
	attach := func(tag string, script *mnode) {
		n := last()
		switch {
		case n == nil:
			items = append(items, el(tag, el("mrow"), script))
		case tag == "msup" && n.tag == "msub":
			items[len(items)-1] = el("msubsup", n.kids[0], n.kids[1], script)
		default:
			items[len(items)-1] = el(tag, n, script)
		}
	}
	for i := 0; i < len(toks); {
		t := toks[i]
		end := i+1 >= len(toks) || toks[i+1].kind == tSpace // the last token of its word
		if start {
			if a, n := chemArrow(toks[i:]); a != "" {
				i += n
				// an arrow is a relation: a thick space on either side
				thick := func() *mnode { return leaf("mspace", "", "width", "0.2778em") }
				items = append(items, thick(), p.chemArrowNode(a, toks, &i), thick())
				continue
			}
		}
		switch {
		case t.kind == tSpace:
			start = true
			i++
			continue
		case start && end && t.is(tChar, "+"):
			items = append(items, leaf("mo", "+"))
		case start && end && t.kind == tSup:
			items = append(items, leaf("mo", "↑")) // a gas
		case start && end && t.is(tChar, "v"):
			items = append(items, leaf("mo", "↓")) // a precipitate
		case start && isDigit(t.s) && t.kind == tChar:
			num, n := digits(toks[i:])
			i += n
			if i+1 < len(toks) && toks[i].is(tChar, "/") && isDigit(toks[i+1].s) {
				den, m := digits(toks[i+1:])
				i += 1 + m
				items = append(items, el("mfrac", leaf("mn", num), leaf("mn", den)))
			} else {
				items = append(items, leaf("mn", num))
			}
			start = false
			continue
		case start && end && t.kind == tChar && len(t.s) == 1 && unicode.IsLower(rune(t.s[0])):
			items = append(items, leaf("mi", t.s)) // a variable: x Na
		case start && (t.kind == tSup || t.kind == tSub):
			// ^{227}_{90}Th: the scripts go before the element
			var sup, sub *mnode
			for i < len(toks) && (toks[i].kind == tSup || toks[i].kind == tSub) {
				kind := toks[i].kind
				var s []token
				s, i = scriptTokens(toks, i+1)
				if kind == tSup {
					sup = p.charge(s)
				} else {
					sub = p.charge(s)
				}
			}
			switch {
			case sup != nil && sub != nil:
				items = append(items, el("msubsup", el("mrow"), sub, sup))
			case sup != nil:
				items = append(items, el("msup", el("mrow"), sup))
			default:
				items = append(items, el("msub", el("mrow"), sub))
			}
			start = false
			continue
		case t.kind == tChar && len(t.s) == 1 && t.s[0] >= 'A' && t.s[0] <= 'Z':
			name := t.s
			for i+1 < len(toks) && toks[i+1].kind == tChar && len(toks[i+1].s) == 1 && unicode.IsLower(rune(toks[i+1].s[0])) {
				i++
				name += toks[i].s
			}
			items = append(items, leaf("mi", name, "mathvariant", "normal"))
		case t.kind == tChar && isDigit(t.s):
			num, n := digits(toks[i:])
			i += n
			attach("msub", leaf("mn", num))
			continue
		case t.kind == tSup || t.kind == tSub:
			var s []token
			s, i = scriptTokens(toks, i+1)
			if t.kind == tSup {
				attach("msup", p.charge(s))
			} else {
				attach("msub", p.charge(s))
			}
			start = false
			continue
		case (t.is(tChar, "+") || t.is(tChar, "-")) && (end || toks[i+1].is(tChar, ")")):
			attach("msup", p.charge([]token{t})) // H+ OH-
		case t.is(tChar, "-"):
			items = append(items, leaf("mo", "−", "lspace", "0", "rspace", "0")) // a bond
		case t.is(tChar, "="):
			items = append(items, leaf("mo", "=", "lspace", "0", "rspace", "0"))
		case t.kind == tParam:
			items = append(items, leaf("mo", "≡", "lspace", "0", "rspace", "0"))
		case t.is(tChar, "*") || t.is(tChar, "."):
			items = append(items, leaf("mo", "⋅")) // CuSO4*5H2O
			start = true
			i++
			continue
		case t.is(tChar, "(") || t.is(tChar, "["):
			items = append(items, leaf("mo", t.s, "form", "prefix", "stretchy", "false"))
		case t.is(tChar, ")") || t.is(tChar, "]"):
			items = append(items, leaf("mo", t.s, "form", "postfix", "stretchy", "false"))
		case t.kind == tChar && len(t.s) == 1 && unicode.IsLower(rune(t.s[0])):
			// (aq), (s): the state, upright
			name := t.s
			for i+1 < len(toks) && toks[i+1].kind == tChar && len(toks[i+1].s) == 1 && unicode.IsLower(rune(toks[i+1].s[0])) {
				i++
				name += toks[i].s
			}
			items = append(items, leaf("mi", name, "mathvariant", "normal"))
		case t.kind == tShift: // $math$
			j := i + 1
			for j < len(toks) && toks[j].kind != tShift {
				j++
			}
			items = append(items, p.sub(toks[i+1:j]))
			i = j + 1
			start = false
			continue
		case t.kind == tBegin:
			var g []token
			g, i = groupAt(toks, i)
			items = append(items, row(p.formula(g)))
			start = false
			continue
		case t.kind == tCS: // \Delta, \text{...}: math, with its arguments
			j := i + 1
			for j < len(toks) && toks[j].kind == tBegin {
				_, j = groupAt(toks, j)
			}
			items = append(items, p.sub(toks[i:j]))
			i = j
			start = false
			continue
		case t.kind == tChar:
			items = append(items, leaf("mo", t.s))
		}
		start = false
		i++
	}
	return prescripts(items)
}

// chemArrow says whether toks start with an arrow, and its length in tokens.
func chemArrow(toks []token) (string, int) {
	var b strings.Builder
	for i := 0; i < len(toks) && i < 4 && toks[i].kind == tChar; i++ {
		b.WriteString(toks[i].s)
	}
	s := b.String()
	for _, a := range chemArrows {
		if strings.HasPrefix(s, a.text) {
			return a.char, len(a.text)
		}
	}
	return "", 0
}

// chemArrowNode makes an arrow, with the [above][below] that follow it.
func (p *parser) chemArrowNode(char string, toks []token, i *int) *mnode {
	var texts []*mnode
	for len(texts) < 2 && *i < len(toks) && toks[*i].is(tChar, "[") {
		depth, j := 0, *i
		for ; j < len(toks); j++ {
			if toks[j].is(tChar, "[") {
				depth++
			} else if toks[j].is(tChar, "]") {
				if depth--; depth == 0 {
					break
				}
			}
		}
		texts = append(texts, el("mpadded", row(p.formula(toks[*i+1:min(j, len(toks))]))).set("width", "+0.6em").set("lspace", "0.3em"))
		*i = j + 1
	}
	// the mspace gives the arrow a length when there is no text
	arrow := el("mover", leaf("mo", char, "stretchy", "true"), leaf("mspace", "", "width", "2em"))
	switch len(texts) {
	case 1:
		return el("mover", arrow, texts[0])
	case 2:
		return el("munderover", arrow, texts[1], texts[0])
	}
	return arrow
}

// charge sets a script of a formula: 2+, III, 227.
func (p *parser) charge(toks []token) *mnode {
	var items []*mnode
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t.kind == tChar && isDigit(t.s):
			num, n := digits(toks[i:])
			i += n - 1
			items = append(items, leaf("mn", num))
		case t.is(tChar, "-"):
			items = append(items, leaf("mo", "−"))
		case t.is(tChar, "+"):
			items = append(items, leaf("mo", "+"))
		case t.kind == tChar && unicode.IsLetter([]rune(t.s)[0]):
			items = append(items, leaf("mi", t.s, "mathvariant", "normal"))
		case t.kind == tChar:
			items = append(items, leaf("mo", t.s))
		case t.kind == tCS || t.kind == tShift:
			items = append(items, p.sub(toks[i:]))
			i = len(toks)
		}
	}
	return row(items)
}

// units reads the argument of \pu: a number and its units, 123 kJ/mol.
func (p *parser) units(toks []token) []*mnode {
	var items []*mnode
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch {
		case t.kind == tChar && (isDigit(t.s) || t.s == "." || t.s == ","):
			num := t.s
			for i+1 < len(toks) && toks[i+1].kind == tChar && (isDigit(toks[i+1].s) || toks[i+1].s == "." || toks[i+1].s == ",") {
				i++
				num += toks[i].s
			}
			items = append(items, leaf("mn", num))
		case t.kind == tSpace:
			items = append(items, leaf("mspace", "", "width", "0.1667em"))
		case t.kind == tChar && unicode.IsLetter([]rune(t.s)[0]):
			name := t.s
			for i+1 < len(toks) && toks[i+1].kind == tChar && unicode.IsLetter([]rune(toks[i+1].s)[0]) {
				i++
				name += toks[i].s
			}
			unit := leaf("mi", name, "mathvariant", "normal")
			// mol-1, m^2: the power
			j := i + 1
			if j < len(toks) && toks[j].kind == tSup {
				j++
			}
			pow := ""
			for j < len(toks) && toks[j].kind == tChar && (isDigit(toks[j].s) || toks[j].s == "-" && pow == "") {
				pow += strings.ReplaceAll(toks[j].s, "-", "−")
				j++
			}
			if pow != "" && pow != "−" {
				items = append(items, el("msup", unit, leaf("mn", pow)))
				i = j - 1
			} else {
				items = append(items, unit)
			}
		case t.is(tChar, "*") || t.is(tChar, "."):
			items = append(items, leaf("mo", "⋅"))
		case t.kind == tChar:
			items = append(items, leaf("mo", t.s))
		}
	}
	return items
}

// digits reads the digits at the start of toks.
func digits(toks []token) (string, int) {
	n := 0
	for n < len(toks) && toks[n].kind == tChar && isDigit(toks[n].s) {
		n++
	}
	var b strings.Builder
	for _, t := range toks[:n] {
		b.WriteString(t.s)
	}
	return b.String(), n
}

// scriptTokens reads the script that starts at toks[i]: a group, or the
// characters up to the end of the word.
func scriptTokens(toks []token, i int) ([]token, int) {
	if i < len(toks) && toks[i].kind == tBegin {
		return groupAt(toks, i)
	}
	j := i
	for j < len(toks) && toks[j].kind == tChar && !toks[j].is(tChar, "(") && !toks[j].is(tChar, ")") {
		j++
	}
	return toks[i:j], j
}

// groupAt gives the tokens inside the group that starts at toks[i], and the
// place after it.
func groupAt(toks []token, i int) ([]token, int) {
	depth := 0
	for j := i; j < len(toks); j++ {
		switch toks[j].kind {
		case tBegin:
			depth++
		case tEnd:
			if depth--; depth == 0 {
				return toks[i+1 : j], j + 1
			}
		}
	}
	return toks[i+1:], len(toks)
}

// prescripts turns the scripts written before an element (^{227}_{90}Th, an
// empty base with scripts) into its prescripts, which are set right aligned
// against it, as mhchem does.
func prescripts(items []*mnode) []*mnode {
	out := make([]*mnode, 0, len(items))
	for i := 0; i < len(items); i++ {
		n := items[i]
		empty := len(n.kids) > 0 && n.kids[0].tag == "mrow" && len(n.kids[0].kids) == 0 && n.kids[0].text == ""
		if !empty || i+1 == len(items) || (n.tag != "msub" && n.tag != "msup" && n.tag != "msubsup") || (items[i+1].tag != "mi" && items[i+1].tag != "mrow") {
			out = append(out, n)
			continue
		}
		sub, sup := el("none"), el("none")
		switch n.tag {
		case "msub":
			sub = n.kids[1]
		case "msup":
			sup = n.kids[1]
		default:
			sub, sup = n.kids[1], n.kids[2]
		}
		out = append(out, el("mmultiscripts", items[i+1], el("mprescripts"), sub, sup))
		i++
	}
	return out
}
