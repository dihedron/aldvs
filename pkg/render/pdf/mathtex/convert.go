package mathtex

import (
	"errors"
	"fmt"
	"strings"
)

// mnode is a MathML element being built.
type mnode struct {
	tag   string
	attrs []string // name, value, name, value...
	text  string   // the content of a token element
	kids  []*mnode
	// limits says where the scripts of an operator go: 0 at the side, 1 under
	// and over in a display (movable), 2 under and over always.
	limits int
}

func el(tag string, kids ...*mnode) *mnode { return &mnode{tag: tag, kids: kids} }

func leaf(tag, text string, attrs ...string) *mnode {
	return &mnode{tag: tag, text: text, attrs: attrs}
}

func (n *mnode) set(name, value string) *mnode {
	for i := 0; i+1 < len(n.attrs); i += 2 {
		if n.attrs[i] == name {
			n.attrs[i+1] = value
			return n
		}
	}
	n.attrs = append(n.attrs, name, value)
	return n
}

func (n *mnode) get(name string) string {
	for i := 0; i+1 < len(n.attrs); i += 2 {
		if n.attrs[i] == name {
			return n.attrs[i+1]
		}
	}
	return ""
}

// row makes one node of a list: the node itself when there is one.
func row(items []*mnode) *mnode {
	if len(items) == 1 {
		return items[0]
	}
	return el("mrow", items...)
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func (n *mnode) write(b *strings.Builder) {
	if b.Len() > maxOutput {
		return
	}
	b.WriteString("<" + n.tag)
	for i := 0; i+1 < len(n.attrs); i += 2 {
		b.WriteString(" " + n.attrs[i] + `="` + escaper.Replace(n.attrs[i+1]) + `"`)
	}
	b.WriteString(">")
	b.WriteString(escaper.Replace(n.text))
	for _, k := range n.kids {
		if b.Len() > maxOutput {
			return
		}
		k.write(b)
	}
	b.WriteString("</" + n.tag + ">")
}

// xmlChars drops the characters XML cannot hold (T-6): the controls but tab
// and line ends, U+FFFE and U+FFFF; a byte that is not UTF-8 becomes U+FFFD.
func xmlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, "\uFFFD"))
}

// unclosed reports a { or a \begin that the formula does not close: the
// author left something out, and is told so rather than shown a guess.
func unclosed(toks []token) error {
	braces := 0
	var envs []string
	for i, t := range toks {
		switch {
		case t.kind == tBegin:
			braces++
		case t.kind == tEnd && braces > 0:
			braces--
		case t.is(tCS, "begin") || t.is(tCS, "end"):
			name := ""
			if i+1 < len(toks) && toks[i+1].kind == tBegin {
				inner, _ := groupAt(toks, i+1)
				name = plainText(inner)
			}
			if t.s == "begin" {
				envs = append(envs, name)
			} else if n := len(envs); n > 0 && envs[n-1] == name {
				envs = envs[:n-1]
			}
		}
	}
	switch {
	case braces > 0:
		return errors.New("mathtex: a { is not closed")
	case len(envs) > 0:
		return fmt.Errorf("mathtex: \\begin{%s} has no \\end", envs[len(envs)-1])
	}
	return nil
}

// convert is our TeX to MathML converter (.specs/aldvs-texmath.md).
func convert(tex string, display bool, macros map[string]string) (string, error) {
	if len(tex) > maxInput {
		return "", fmt.Errorf("mathtex: the formula is longer than %d KiB", maxInput>>10)
	}
	tex = xmlChars(tex)
	defs := map[string]*macro{}
	for name, body := range macros {
		toks := tokenize(xmlChars(body))
		defs[name] = &macro{args: argCount(toks), body: toks}
	}
	toks := tokenize(tex)
	if err := unclosed(toks); err != nil {
		return "", err
	}
	p := &parser{s: newStream(toks, defs)}
	items := p.list()
	for p.s.peek().kind != tEOF { // a stray } or \end: read on
		p.s.raw()
		items = append(items, p.list()...)
	}
	if p.s.err != nil {
		return "", fmt.Errorf("mathtex: %w", p.s.err)
	}
	mode := "inline"
	if display {
		mode = "block"
	}
	root := el("math", row(items))
	root.attrs = []string{"xmlns", "http://www.w3.org/1998/Math/MathML", "display", mode}
	var b strings.Builder
	root.write(&b)
	if b.Len() > maxOutput {
		return "", errors.New("mathtex: the MathML is larger than 1 MiB")
	}
	return b.String(), nil
}
