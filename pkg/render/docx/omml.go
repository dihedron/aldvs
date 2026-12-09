package docx

import (
	"encoding/xml"
	"errors"
	"io"
	"strings"
)

// mnode is an element of a MathML formula.
type mnode struct {
	name  string
	attrs map[string]string
	text  string
	kids  []*mnode
}

func parseMathML(src string) (*mnode, error) {
	dec := xml.NewDecoder(strings.NewReader(src))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	var stack []*mnode
	var root *mnode
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			n := &mnode{name: tok.Name.Local, attrs: map[string]string{}}
			for _, a := range tok.Attr {
				n.attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(tok)
			}
		}
	}
	if root == nil {
		return nil, errors.New("the formula is empty")
	}
	return root, nil
}

// omml writes a MathML formula as Office Math: the content of an m:oMath.
func omml(src string) (string, error) {
	root, err := parseMathML(src)
	if err != nil {
		return "", err
	}
	return mlist(root.kids), nil
}

var openers = map[string]string{"(": ")", "[": "]", "{": "}", "⟨": "⟩", "|": "|", "‖": "‖", "⌈": "⌉", "⌊": "⌋"}

const narys = "∑∏∐∫∬∭∮∯∰⋃⋂⋁⋀⨁⨂⨀⨄⨆"

func mtext(n *mnode) string {
	r := strings.NewReplacer("\u2061", "", "\u2062", "", "\u2063", "", "\u2064", "", "\u200b", "")
	if n.name == "mtext" {
		return r.Replace(n.text)
	}
	return strings.TrimSpace(r.Replace(n.text))
}

func isMo(n *mnode, set string) bool {
	return n != nil && n.name == "mo" && strings.Contains(set, mtext(n)) && mtext(n) != ""
}

// expand splices the rows that only group their children into the list round
// them, so that an operator and its operand are siblings. A row that is a
// fence stays one.
func expand(kids []*mnode) []*mnode {
	var out []*mnode
	for _, k := range kids {
		switch {
		case k.name == "annotation" || k.name == "annotation-xml":
		case k.name == "semantics":
			if len(k.kids) > 0 {
				out = append(out, expand(k.kids[:1])...)
			}
		case (k.name == "mrow" || k.name == "mstyle" || k.name == "mpadded" || k.name == "mphantom" || k.name == "merror") && !isFence(k):
			out = append(out, expand(k.kids)...)
		default:
			out = append(out, k)
		}
	}
	return out
}

// fenceOf tells whether a row is a delimited group (a first and a last
// operator that match, with a balanced inside) and gives its parts.
func fenceOf(kids []*mnode) (open, closeS string, inner []*mnode, ok bool) {
	if len(kids) < 2 || kids[0].name != "mo" || kids[len(kids)-1].name != "mo" {
		return
	}
	open, closeS = mtext(kids[0]), mtext(kids[len(kids)-1])
	if want, found := openers[open]; !found || want != closeS {
		return "", "", nil, false
	}
	inner = kids[1 : len(kids)-1]
	depth := 0
	for _, k := range inner {
		if k.name != "mo" {
			continue
		}
		switch s := mtext(k); {
		case open == closeS && s == open:
			return "", "", nil, false
		case s == open:
			depth++
		case s == closeS:
			if depth--; depth < 0 {
				return "", "", nil, false
			}
		}
	}
	return open, closeS, inner, depth == 0
}

func isFence(n *mnode) bool {
	if n.name != "mrow" {
		return false
	}
	_, _, _, ok := fenceOf(n.kids)
	return ok
}

func fenced(open, closeS string, inner []*mnode) string {
	return `<m:d><m:dPr><m:begChr m:val="` + esc(open) + `"/><m:endChr m:val="` + esc(closeS) + `"/></m:dPr><m:e>` + mlist(inner) + `</m:e></m:d>`
}

// naryBase is the operator a script or a limit hangs on, if it is a sum, a
// product or an integral.
func naryBase(n *mnode) *mnode {
	switch n.name {
	case "msub", "msup", "msubsup", "munder", "mover", "munderover":
		if len(n.kids) > 0 && isMo(n.kids[0], narys) {
			return n.kids[0]
		}
	case "mo":
		if isMo(n, narys) {
			return n
		}
	}
	return nil
}

// mlist writes a run of siblings; an n-ary operator takes the sibling after
// it (and a call, f(x), after it) as its operand.
func mlist(kids []*mnode) string {
	kids = expand(kids)
	if open, closeS, inner, ok := fenceOf(kids); ok && len(kids) > 2 {
		return fenced(open, closeS, inner)
	}
	var b strings.Builder
	for i := 0; i < len(kids); i++ {
		k := kids[i]
		if op := naryBase(k); op != nil {
			var operand []*mnode
			if i+1 < len(kids) && !isMo(kids[i+1], "+-=<>≤≥≠") {
				operand = []*mnode{kids[i+1]}
				i++
				if kids[i].name == "mi" && i+1 < len(kids) && isFence(kids[i+1]) {
					operand = append(operand, kids[i+1])
					i++
				}
			}
			b.WriteString(nary(k, op, operand))
			continue
		}
		b.WriteString(mone(k))
	}
	return b.String()
}

func nary(n, op *mnode, operand []*mnode) string {
	loc, sub, sup := "subSup", "", ""
	switch n.name {
	case "msub":
		sub = mone(n.kids[1])
	case "msup":
		sup = mone(n.kids[1])
	case "msubsup":
		sub, sup = mone(n.kids[1]), mone(n.kids[2])
	case "munder":
		loc, sub = "undOvr", mone(n.kids[1])
	case "mover":
		loc, sup = "undOvr", mone(n.kids[1])
	case "munderover":
		loc, sub, sup = "undOvr", mone(n.kids[1]), mone(n.kids[2])
	}
	pr := `<m:chr m:val="` + esc(mtext(op)) + `"/><m:limLoc m:val="` + loc + `"/>`
	if sub == "" {
		pr += `<m:subHide m:val="1"/>`
	}
	if sup == "" {
		pr += `<m:supHide m:val="1"/>`
	}
	return `<m:nary><m:naryPr>` + pr + `</m:naryPr><m:sub>` + sub + `</m:sub><m:sup>` + sup + `</m:sup><m:e>` + mlist(operand) + `</m:e></m:nary>`
}

func mr(text, props string) string {
	if text == "" {
		return ""
	}
	if props != "" {
		props = `<m:rPr>` + props + `</m:rPr>`
	}
	return `<m:r>` + props + `<w:rPr><w:rFonts w:ascii="Cambria Math" w:hAnsi="Cambria Math"/></w:rPr><m:t xml:space="preserve">` + esc(text) + `</m:t></m:r>`
}

var variants = map[string]string{
	"normal": `<m:sty m:val="p"/>`, "bold": `<m:sty m:val="b"/>`, "italic": `<m:sty m:val="i"/>`, "bold-italic": `<m:sty m:val="bi"/>`,
	"double-struck": `<m:scr m:val="double-struck"/><m:sty m:val="p"/>`, "script": `<m:scr m:val="script"/>`, "fraktur": `<m:scr m:val="fraktur"/>`,
	"sans-serif": `<m:scr m:val="sans-serif"/>`, "monospace": `<m:scr m:val="monospace"/>`,
}

var accents = map[string]bool{"^": true, "ˆ": true, "~": true, "˜": true, "→": true, "ˇ": true, "˙": true, "¨": true, "´": true, "`": true, "⃗": true}

func arg(tag string, kids ...*mnode) string {
	return `<m:` + tag + `>` + mlist(kids) + `</m:` + tag + `>`
}

// mone writes one element.
func mone(n *mnode) string {
	k := n.kids
	switch n.name {
	case "mi":
		txt := mtext(n)
		props := variants[n.attrs["mathvariant"]]
		if props == "" && len([]rune(txt)) > 1 {
			props = `<m:sty m:val="p"/>`
		}
		return mr(txt, props)
	case "mn", "mo":
		return mr(mtext(n), `<m:sty m:val="p"/>`)
	case "mtext":
		return mr(mtext(n), `<m:nor/>`)
	case "mspace":
		return mr(" ", "")
	case "mfrac":
		if len(k) == 2 {
			pr := ""
			if n.attrs["linethickness"] == "0" {
				pr = `<m:fPr><m:type m:val="noBar"/></m:fPr>`
			}
			return `<m:f>` + pr + arg("num", k[0]) + arg("den", k[1]) + `</m:f>`
		}
	case "msup":
		if len(k) == 2 {
			return `<m:sSup>` + arg("e", k[0]) + arg("sup", k[1]) + `</m:sSup>`
		}
	case "msub":
		if len(k) == 2 {
			return `<m:sSub>` + arg("e", k[0]) + arg("sub", k[1]) + `</m:sSub>`
		}
	case "msubsup":
		if len(k) == 3 {
			return `<m:sSubSup>` + arg("e", k[0]) + arg("sub", k[1]) + arg("sup", k[2]) + `</m:sSubSup>`
		}
	case "msqrt":
		return `<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/>` + arg("e", k...) + `</m:rad>`
	case "mroot":
		if len(k) == 2 {
			return `<m:rad><m:radPr/>` + arg("deg", k[1]) + arg("e", k[0]) + `</m:rad>`
		}
	case "munder", "mover", "munderover":
		return script(n)
	case "mtable":
		var b strings.Builder
		b.WriteString(`<m:m>`)
		for _, row := range k {
			b.WriteString(`<m:mr>`)
			cells := row.kids
			if row.name == "mtd" {
				cells = []*mnode{row}
			}
			for _, c := range cells {
				if c.name == "mtd" {
					b.WriteString(arg("e", c.kids...))
				} else {
					b.WriteString(arg("e", c))
				}
			}
			b.WriteString(`</m:mr>`)
		}
		b.WriteString(`</m:m>`)
		return b.String()
	case "mfenced":
		open, closeS := "(", ")"
		if v, ok := n.attrs["open"]; ok {
			open = v
		}
		if v, ok := n.attrs["close"]; ok {
			closeS = v
		}
		return fenced(open, closeS, k)
	case "menclose":
		pr := ""
		note := n.attrs["notation"]
		if strings.Contains(note, "updiagonalstrike") || strings.Contains(note, "downdiagonalstrike") {
			pr = `<m:hideTop m:val="1"/><m:hideBot m:val="1"/><m:hideLeft m:val="1"/><m:hideRight m:val="1"/>`
			if strings.Contains(note, "updiagonalstrike") {
				pr += `<m:strikeBLTR m:val="1"/>`
			}
			if strings.Contains(note, "downdiagonalstrike") {
				pr += `<m:strikeTLBR m:val="1"/>`
			}
		}
		return `<m:borderBox><m:borderBoxPr>` + pr + `</m:borderBoxPr>` + arg("e", k...) + `</m:borderBox>`
	case "mrow", "mstyle", "mpadded", "mphantom", "semantics", "merror":
		return mlist(k)
	}
	if len(k) > 0 { // an element Office Math has no name for: what is in it
		return mlist(k)
	}
	return mr(mtext(n), "")
}

// script is a limit under or over a base: an accent or a bar, or a limit.
func script(n *mnode) string {
	k := n.kids
	if len(k) < 2 {
		return mlist(k)
	}
	base, below, above := k[0], k[1], (*mnode)(nil)
	switch n.name {
	case "mover":
		below, above = nil, k[1]
	case "munderover":
		if len(k) < 3 {
			return mlist(k)
		}
		above = k[2]
	}
	if n.name == "mover" && above.name == "mo" {
		if c := mtext(above); accents[c] || n.attrs["accent"] == "true" {
			return `<m:acc><m:accPr><m:chr m:val="` + esc(c) + `"/></m:accPr>` + arg("e", base) + `</m:acc>`
		} else if c == "¯" || c == "‾" || c == "_" {
			return `<m:bar><m:barPr><m:pos m:val="top"/></m:barPr>` + arg("e", base) + `</m:bar>`
		}
	}
	if n.name == "munder" && below.name == "mo" && (mtext(below) == "_" || mtext(below) == "¯") {
		return `<m:bar><m:barPr><m:pos m:val="bot"/></m:barPr>` + arg("e", base) + `</m:bar>`
	}
	out := arg("e", base)
	if below != nil {
		out = `<m:limLow>` + out + arg("lim", below) + `</m:limLow>`
	}
	if above != nil {
		out = `<m:limUpp><m:e>` + out + `</m:e>` + arg("lim", above) + `</m:limUpp>`
	}
	return out
}
