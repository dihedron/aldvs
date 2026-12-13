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

// conv writes MathML as Office Math in a font.
type conv struct{ font string }

// omml writes a MathML formula as Office Math: the content of an m:oMath.
func omml(src, font string) (string, error) {
	root, err := parseMathML(src)
	if err != nil {
		return "", err
	}
	return conv{font}.mlist(root.kids), nil
}

var openers = map[string]string{"(": ")", "[": "]", "{": "}", "⟨": "⟩", "|": "|", "‖": "‖", "⌈": "⌉", "⌊": "⌋"}

const narys = "∑∏∐∫∬∭∮∯∰⋃⋂⋁⋀⨁⨂⨀⨄⨆"

const invisibleMathChars = "\u2061\u2062\u2063\u2064\u200b"

var mtextReplacer = strings.NewReplacer("\u2061", "", "\u2062", "", "\u2063", "", "\u2064", "", "\u200b", "")

func mtext(n *mnode) string {
	s := n.text
	if strings.ContainsAny(s, invisibleMathChars) {
		s = mtextReplacer.Replace(s)
	}
	if n.name == "mtext" {
		return s
	}
	return strings.TrimSpace(s)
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

func (cv conv) fenced(open, closeS string, inner []*mnode) string {
	return `<m:d><m:dPr><m:begChr m:val="` + esc(open) + `"/><m:endChr m:val="` + esc(closeS) + `"/></m:dPr><m:e>` + cv.mlist(inner) + `</m:e></m:d>`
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
func (cv conv) mlist(kids []*mnode) string {
	kids = expand(kids)
	if open, closeS, inner, ok := fenceOf(kids); ok && len(kids) > 2 {
		return cv.fenced(open, closeS, inner)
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
			b.WriteString(cv.nary(k, op, operand))
			continue
		}
		b.WriteString(cv.mone(k))
	}
	return b.String()
}

func (cv conv) nary(n, op *mnode, operand []*mnode) string {
	loc, sub, sup := "subSup", "", ""
	kid := func(i int) string {
		if i < len(n.kids) {
			return cv.mone(n.kids[i])
		}
		return ""
	}
	switch n.name {
	case "msub":
		sub = kid(1)
	case "msup":
		sup = kid(1)
	case "msubsup":
		sub, sup = kid(1), kid(2)
	case "munder":
		loc, sub = "undOvr", kid(1)
	case "mover":
		loc, sup = "undOvr", kid(1)
	case "munderover":
		loc, sub, sup = "undOvr", kid(1), kid(2)
	}
	pr := `<m:chr m:val="` + esc(mtext(op)) + `"/><m:limLoc m:val="` + loc + `"/>`
	if sub == "" {
		pr += `<m:subHide m:val="1"/>`
	}
	if sup == "" {
		pr += `<m:supHide m:val="1"/>`
	}
	return `<m:nary><m:naryPr>` + pr + `</m:naryPr><m:sub>` + sub + `</m:sub><m:sup>` + sup + `</m:sup><m:e>` + cv.mlist(operand) + `</m:e></m:nary>`
}

func (cv conv) mr(text, props string) string {
	if text == "" {
		return ""
	}
	if props != "" {
		props = `<m:rPr>` + props + `</m:rPr>`
	}
	return `<m:r>` + props + `<w:rPr><w:rFonts w:ascii="` + esc(cv.font) + `" w:hAnsi="` + esc(cv.font) + `"/></w:rPr><m:t xml:space="preserve">` + esc(text) + `</m:t></m:r>`
}

var variants = map[string]string{
	"normal": `<m:sty m:val="p"/>`, "bold": `<m:sty m:val="b"/>`, "italic": `<m:sty m:val="i"/>`, "bold-italic": `<m:sty m:val="bi"/>`,
	"double-struck": `<m:scr m:val="double-struck"/><m:sty m:val="p"/>`, "script": `<m:scr m:val="script"/>`, "fraktur": `<m:scr m:val="fraktur"/>`,
	"sans-serif": `<m:scr m:val="sans-serif"/>`, "monospace": `<m:scr m:val="monospace"/>`,
}

var accents = map[string]bool{"^": true, "ˆ": true, "~": true, "˜": true, "→": true, "ˇ": true, "˙": true, "¨": true, "´": true, "`": true, "⃗": true}

func (cv conv) arg(tag string, kids ...*mnode) string {
	return `<m:` + tag + `>` + cv.mlist(kids) + `</m:` + tag + `>`
}

// mone writes one element.
func (cv conv) mone(n *mnode) string {
	k := n.kids
	switch n.name {
	case "mi":
		txt := mtext(n)
		props := variants[n.attrs["mathvariant"]]
		if props == "" && len([]rune(txt)) > 1 {
			props = `<m:sty m:val="p"/>`
		}
		return cv.mr(txt, props)
	case "mn", "mo":
		return cv.mr(mtext(n), `<m:sty m:val="p"/>`)
	case "mtext":
		return cv.mr(mtext(n), `<m:nor/>`)
	case "mspace":
		return cv.mr(" ", "")
	case "mfrac":
		if len(k) == 2 {
			pr := ""
			if n.attrs["linethickness"] == "0" {
				pr = `<m:fPr><m:type m:val="noBar"/></m:fPr>`
			}
			return `<m:f>` + pr + cv.arg("num", k[0]) + cv.arg("den", k[1]) + `</m:f>`
		}
	case "msup":
		if len(k) == 2 {
			return `<m:sSup>` + cv.arg("e", k[0]) + cv.arg("sup", k[1]) + `</m:sSup>`
		}
	case "msub":
		if len(k) == 2 {
			return `<m:sSub>` + cv.arg("e", k[0]) + cv.arg("sub", k[1]) + `</m:sSub>`
		}
	case "msubsup":
		if len(k) == 3 {
			return `<m:sSubSup>` + cv.arg("e", k[0]) + cv.arg("sub", k[1]) + cv.arg("sup", k[2]) + `</m:sSubSup>`
		}
	case "mmultiscripts":
		// prescripts only (\ce's isotopes): base <mprescripts/> sub sup
		if len(k) == 4 && k[1].name == "mprescripts" {
			script := func(n *mnode) []*mnode {
				if n.name == "none" {
					return nil
				}
				return []*mnode{n}
			}
			return `<m:sPre>` + cv.arg("sub", script(k[2])...) + cv.arg("sup", script(k[3])...) + cv.arg("e", k[0]) + `</m:sPre>`
		}
		return cv.mlist(k)
	case "msqrt":
		return `<m:rad><m:radPr><m:degHide m:val="1"/></m:radPr><m:deg/>` + cv.arg("e", k...) + `</m:rad>`
	case "mroot":
		if len(k) == 2 {
			return `<m:rad><m:radPr/>` + cv.arg("deg", k[1]) + cv.arg("e", k[0]) + `</m:rad>`
		}
	case "munder", "mover", "munderover":
		return cv.script(n)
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
					b.WriteString(cv.arg("e", c.kids...))
				} else {
					b.WriteString(cv.arg("e", c))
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
		return cv.fenced(open, closeS, k)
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
		return `<m:borderBox><m:borderBoxPr>` + pr + `</m:borderBoxPr>` + cv.arg("e", k...) + `</m:borderBox>`
	case "mrow", "mstyle", "mpadded", "mphantom", "semantics", "merror":
		return cv.mlist(k)
	}
	if len(k) > 0 { // an element Office Math has no name for: what is in it
		return cv.mlist(k)
	}
	return cv.mr(mtext(n), "")
}

// script is a limit under or over a base: an accent or a bar, or a limit.
func (cv conv) script(n *mnode) string {
	k := n.kids
	if len(k) < 2 {
		return cv.mlist(k)
	}
	base, below, above := k[0], k[1], (*mnode)(nil)
	switch n.name {
	case "mover":
		below, above = nil, k[1]
	case "munderover":
		if len(k) < 3 {
			return cv.mlist(k)
		}
		above = k[2]
	}
	if n.name == "mover" && above.name == "mo" {
		if c := mtext(above); accents[c] || n.attrs["accent"] == "true" {
			return `<m:acc><m:accPr><m:chr m:val="` + esc(c) + `"/></m:accPr>` + cv.arg("e", base) + `</m:acc>`
		} else if c == "¯" || c == "‾" || c == "_" {
			return `<m:bar><m:barPr><m:pos m:val="top"/></m:barPr>` + cv.arg("e", base) + `</m:bar>`
		}
	}
	if n.name == "munder" && below.name == "mo" && (mtext(below) == "_" || mtext(below) == "¯") {
		return `<m:bar><m:barPr><m:pos m:val="bot"/></m:barPr>` + cv.arg("e", base) + `</m:bar>`
	}
	out := cv.arg("e", base)
	if below != nil {
		out = `<m:limLow>` + out + cv.arg("lim", below) + `</m:limLow>`
	}
	if above != nil {
		if below != nil { // the lower limit is the base of the upper one
			out = `<m:e>` + out + `</m:e>`
		}
		out = `<m:limUpp>` + out + cv.arg("lim", above) + `</m:limUpp>`
	}
	return out
}
