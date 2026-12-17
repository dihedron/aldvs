package venn

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/common"
)

// Subset is a set (one name) or an intersection of sets, sorted.
type Subset struct {
	Sets  []string
	Size  float64
	Label string
}

// TextNode is a text set in an area.
type TextNode struct {
	Sets      []string
	ID, Label string
}

// Style is a style line: its targets, sorted, and properties in order.
type Style struct {
	Targets []string
	Props   [][2]string
}

// Diagram is a parsed venn diagram.
type Diagram struct {
	Title   string
	Subsets []Subset
	Texts   []TextNode
	Styles  []Style
}

// maxSubsets bounds the sets and intersections: venn.js's greedy start
// tries about n^2 points for each set, each against all pairs of sets. 64
// holds every area of six sets (63).
const maxSubsets = 64

type kind uint8

const (
	tEOF kind = iota
	tNewline
	tTitle
	tVenn
	tSet
	tUnion
	tText
	tStyle
	tLabel
	tNumber
	tHex
	tRGBA
	tRGB
	tIdent
	tString
	tComma
	tColon
	tIndentText
)

var kindNames = map[kind]string{
	tEOF: "end of input", tNewline: "newline", tTitle: "title", tVenn: "venn-beta", tSet: "set", tUnion: "union",
	tText: "text", tStyle: "style", tLabel: "label", tNumber: "number", tHex: "color", tRGBA: "color", tRGB: "color",
	tIdent: "identifier", tString: "string", tComma: `","`, tColon: `":"`, tIndentText: "indented text",
}

type token struct {
	kind kind
	text string
	line int
}

func (t token) String() string {
	if t.kind == tEOF || t.kind == tNewline {
		return kindNames[t.kind]
	}
	return strconv.Quote(t.text)
}

func re(p string) *regexp.Regexp { return regexp.MustCompile(`^(?i:` + p + `)`) }

// The rules of venn.jison's lexer, in its order (case-insensitive).
var (
	rComment0  = re(`%%[^\n]*`) // %%(?!\{): directives are gone by now
	rComment1  = re(`[^}]%%[^\n]*`)
	rBlankEOL  = re(`[ \t]+[\n\r]`)
	rIndentTxt = re(`[ \t]+text\b`)
	rBlanks    = re(`[ \t]+`)
	rNewlines  = re(`[\n\r]+`)
	rTitle     = re(`title\s[^#\n;]+`)
	rVenn      = re(`venn-beta\b`)
	rSet       = re(`set\b`)
	rUnion     = re(`union\b`)
	rText      = re(`text\b`)
	rStyle     = re(`style\b`)
	rLabelQ    = re(`\["[^"]*"\]`)
	rLabel     = re(`\[[^\]"]+\]`)
	rNumber    = re(`[+-]?(?:\d+(?:\.\d+)?|\.\d+)`)
	rHex       = re(`#[0-9a-fA-F]{3,8}`)
	rRGBA      = re(`rgba\(\s*[0-9.]+\s*[,]\s*[0-9.]+\s*[,]\s*[0-9.]+\s*[,]\s*[0-9.]+\s*\)`)
	rRGB       = re(`rgb\(\s*[0-9.]+\s*[,]\s*[0-9.]+\s*[,]\s*[0-9.]+\s*\)`)
	rIdent     = re(`[A-Za-z_][A-Za-z0-9\-_]*`)
	rString    = re(`"[^"]*"`)
)

// parser reads tokens as jison's parser does, one ahead, lexing on demand:
// the lexer reads the indent mode the statements set.
type parser struct {
	src     string
	pos     int
	line    int
	bol     bool
	ahead   *token
	indent  bool // the last statement was a set or a union: indented text lines belong to it
	consume bool // an indented text line's "text" keyword is due
	current []string
	known   map[string]bool
	d       *Diagram
}

func (p *parser) errorf(line int, format string, args ...any) error {
	return fmt.Errorf("venn: line %d: "+format, append([]any{line}, args...)...)
}

// lex is the next token, the skipped ones left out.
func (p *parser) lex() (token, error) {
	for {
		s := p.src[p.pos:]
		if s == "" {
			return token{kind: tEOF, line: p.line}, nil
		}
		emit := func(n int, k kind, text string) token {
			t := token{kind: k, text: text, line: p.line} // the line it starts on
			p.line += strings.Count(s[:n], "\n")
			p.pos += n
			return t
		}
		skip := func(n int) {
			p.line += strings.Count(s[:n], "\n")
			p.pos += n
		}
		if m := rComment0.FindString(s); m != "" && !strings.HasPrefix(s, "%%{") {
			skip(len(m))
			continue
		}
		if m := rComment1.FindString(s); m != "" {
			skip(len(m))
			continue
		}
		if p.bol {
			if m := rBlankEOL.FindString(s); m != "" {
				skip(len(m) - 1)
				continue
			}
			if m := rIndentTxt.FindString(s); m != "" {
				n := len(m) - len("text")
				if p.indent {
					p.consume, p.bol = true, false
					return emit(n, tIndentText, s[:n]), nil
				}
				skip(n)
				continue
			}
			if m := rBlanks.FindString(s); m != "" {
				skip(len(m))
				continue
			}
			if s[0] != '\n' && s[0] != '\r' {
				p.indent, p.bol = false, false
				continue
			}
		}
		if m := rNewlines.FindString(s); m != "" {
			p.bol = true
			return emit(len(m), tNewline, m), nil
		}
		if m := rBlanks.FindString(s); m != "" {
			skip(len(m))
			continue
		}
		switch {
		case rTitle.MatchString(s):
			m := rTitle.FindString(s)
			return emit(len(m), tTitle, m), nil
		case rVenn.MatchString(s):
			return emit(len("venn-beta"), tVenn, s[:len("venn-beta")]), nil
		case rSet.MatchString(s):
			return emit(3, tSet, s[:3]), nil
		case rUnion.MatchString(s):
			return emit(5, tUnion, s[:5]), nil
		case rText.MatchString(s):
			if p.consume {
				p.consume = false
				skip(4)
				continue
			}
			return emit(4, tText, s[:4]), nil
		case rStyle.MatchString(s):
			return emit(5, tStyle, s[:5]), nil
		}
		if m := rLabelQ.FindString(s); m != "" {
			return emit(len(m), tLabel, m[2:len(m)-2]), nil
		}
		if m := rLabel.FindString(s); m != "" {
			return emit(len(m), tLabel, strings.TrimSpace(m[1:len(m)-1])), nil
		}
		for _, r := range []struct {
			re *regexp.Regexp
			k  kind
		}{{rNumber, tNumber}, {rHex, tHex}, {rRGBA, tRGBA}, {rRGB, tRGB}, {rIdent, tIdent}, {rString, tString}} {
			if m := r.re.FindString(s); m != "" {
				return emit(len(m), r.k, m), nil
			}
		}
		switch s[0] {
		case ',':
			return emit(1, tComma, ","), nil
		case ':':
			return emit(1, tColon, ":"), nil
		}
		return token{}, p.errorf(p.line, "unexpected character %q", s[:1])
	}
}

func (p *parser) peek() (token, error) {
	if p.ahead == nil {
		t, err := p.lex()
		if err != nil {
			return t, err
		}
		p.ahead = &t
	}
	return *p.ahead, nil
}

func (p *parser) next() (token, error) {
	t, err := p.peek()
	p.ahead = nil
	return t, err
}

// skip drops the token peek gave.
func (p *parser) skip() { p.ahead = nil }

// is tells whether the next token is of one of the kinds.
func (p *parser) is(ks ...kind) (bool, error) {
	t, err := p.peek()
	return slices.Contains(ks, t.kind), err
}

func (p *parser) expect(what string, ks ...kind) (token, error) {
	t, err := p.peek()
	if err != nil {
		return t, err
	}
	if !slices.Contains(ks, t.kind) {
		return t, p.errorf(t.line, "expecting %s, got %s", what, t)
	}
	return p.next()
}

// Parse reads a venn diagram.
func Parse(src string) (*Diagram, error) {
	p := &parser{src: src, line: 1, known: map[string]bool{}, d: &Diagram{}}
	for {
		t, err := p.peek()
		if err != nil {
			return nil, err
		}
		if t.kind != tNewline {
			break
		}
		p.skip()
	}
	if _, err := p.expect(`"venn-beta"`, tVenn); err != nil {
		return nil, err
	}
	for {
		t, err := p.peek()
		if err != nil {
			return nil, err
		}
		switch t.kind {
		case tEOF:
			return p.d, nil
		case tNewline:
			p.skip()
		default:
			if err := p.statement(); err != nil {
				return nil, err
			}
		}
	}
}

func (p *parser) statement() error {
	t, _ := p.next()
	switch t.kind {
	case tTitle:
		p.d.Title = strings.TrimLeftFunc(common.SanitizeText(t.text[6:]), unicode.IsSpace) // setDiagramTitle
		return nil
	case tSet:
		id, err := p.identifier()
		if err != nil {
			return err
		}
		label, size, sized, err := p.labelAndSize()
		if err != nil {
			return err
		}
		return p.addSubset(t.line, []string{id}, label, size, sized)
	case tUnion:
		ids, err := p.identifierList()
		if err != nil {
			return err
		}
		label, size, sized, err := p.labelAndSize()
		if err != nil {
			return err
		}
		if len(ids) < 2 {
			return p.errorf(t.line, "union requires multiple identifiers")
		}
		var unknown []string
		for _, id := range ids {
			if !p.known[normalize(id)] {
				unknown = append(unknown, normalize(id))
			}
		}
		if len(unknown) > 0 {
			return p.errorf(t.line, "unknown set identifier: %s", strings.Join(unknown, ", "))
		}
		return p.addSubset(t.line, ids, label, size, sized)
	case tText:
		ids, err := p.identifierList()
		if err != nil {
			return err
		}
		return p.textTail(ids)
	case tIndentText:
		if p.current == nil {
			return p.errorf(t.line, "text requires set")
		}
		return p.textTail(p.current)
	case tStyle:
		return p.style()
	}
	return p.errorf(t.line, "unexpected %s", t)
}

// textTail reads a text's id, and its label after an identifier or a string.
func (p *parser) textTail(sets []string) error {
	id, err := p.expect("a text id", tIdent, tString, tNumber)
	if err != nil {
		return err
	}
	label := ""
	if id.kind != tNumber {
		if ok, err := p.is(tLabel); err != nil {
			return err
		} else if ok {
			l, _ := p.next()
			label = l.text
		}
	}
	p.d.Texts = append(p.d.Texts, TextNode{Sets: sortedNames(sets), ID: normalize(id.text), Label: normalize(label)})
	return nil
}

func (p *parser) style() error {
	targets, err := p.identifierList()
	if err != nil {
		return err
	}
	st := Style{Targets: sortedNames(targets)}
	for {
		key, err := p.expect("a style property", tIdent)
		if err != nil {
			return err
		}
		if _, err := p.expect(`":"`, tColon); err != nil {
			return err
		}
		value := ""
		if ok, err := p.is(tString); err != nil {
			return err
		} else if ok {
			v, _ := p.next()
			value = v.text
		} else {
			var parts []string
			for {
				ok, err := p.is(tNumber, tIdent, tHex, tRGB, tRGBA)
				if err != nil {
					return err
				}
				if !ok {
					break
				}
				v, _ := p.next()
				parts = append(parts, v.text)
			}
			if len(parts) == 0 {
				_, err := p.expect("a style value", tString)
				return err
			}
			value = strings.Join(parts, " ")
		}
		st.Props = append(st.Props, [2]string{key.text, normalize(value)})
		if ok, err := p.is(tComma); err != nil {
			return err
		} else if !ok {
			break
		}
		p.skip()
	}
	p.d.Styles = append(p.d.Styles, st)
	return nil
}

func (p *parser) identifier() (string, error) {
	t, err := p.expect("a set name", tIdent, tString)
	return t.text, err
}

func (p *parser) identifierList() ([]string, error) {
	var out []string
	for {
		id, err := p.identifier()
		if err != nil {
			return nil, err
		}
		out = append(out, id)
		if ok, err := p.is(tComma); err != nil {
			return nil, err
		} else if !ok {
			return out, nil
		}
		p.skip()
	}
}

// labelAndSize reads [label]? (: size)?; sized says whether a size was given.
func (p *parser) labelAndSize() (label string, size float64, sized bool, err error) {
	if ok, err := p.is(tLabel); err != nil {
		return "", 0, false, err
	} else if ok {
		t, _ := p.next()
		label = t.text
	}
	if ok, err := p.is(tColon); err != nil {
		return "", 0, false, err
	} else if ok {
		p.skip()
		t, err := p.expect("a size", tNumber)
		if err != nil {
			return "", 0, false, err
		}
		size, sized = parseFloat(t.text), true
	}
	return label, size, sized, nil
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(s, 64)
	return v
}

// addSubset is addSubsetData; the statement's end sets the indent mode.
func (p *parser) addSubset(line int, ids []string, label string, size float64, sized bool) error {
	if len(p.d.Subsets) == maxSubsets {
		return p.errorf(line, "more than %d sets and unions", maxSubsets)
	}
	sets := sortedNames(ids)
	if !sized {
		size = 10 / float64(len(ids)*len(ids))
	}
	p.current = sets
	if len(sets) == 1 {
		p.known[sets[0]] = true
	}
	p.d.Subsets = append(p.d.Subsets, Subset{Sets: sets, Size: size, Label: normalize(label)})
	p.indent = true
	return nil
}

func sortedNames(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = normalize(id)
	}
	slices.SortStableFunc(out, jsCompare)
	return out
}

// normalize is normalizeText: trimmed, and the quotes off a quoted text.
func normalize(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}
	return s
}
