package wardley

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type kind uint8

const (
	tEOF kind = iota
	tNewline
	tPunct     // the keywords [ , ] @ / - ( ) { }
	tNumber    // WARDLEY_NUMBER: digits, a dot, digits
	tArrow     // ->
	tPort      // LINK_PORT: +<> +> +<
	tLinkArrow // LINK_ARROW: --> -.-> > +'label'<> +'label'< +'label'>
	tLinkLabel // LINK_LABEL: ; and the rest of the line
	tStrategy  // build, buy, outsource, market
	tKeyword   // KW_*: wardley-beta, size, evolution, ...
	tName      // NAME_WITH_SPACES
	tTitle
	tAccTitle
	tAccDescr
	tInt
	tString
	tID
)

var kindNames = [...]string{"end of input", "newline", "", "number", "arrow", "link port", "link arrow",
	"link label", "strategy", "keyword", "name", "title", "accTitle", "accDescr", "integer", "string", "id"}

type token struct {
	kind kind
	text string
	line int
}

func (t token) String() string {
	if t.kind == tPunct || t.kind == tKeyword || t.kind == tStrategy {
		return strconv.Quote(t.text)
	}
	return kindNames[t.kind]
}

// The terminals of wardley.langium in Langium's order: keywords first,
// then the terminal rules as the grammar lists them; chevrotain takes the
// first that matches, not the longest.
var (
	keywords   = []string{"wardley-beta", "size", "evolution", "anchor", "component", "label", "inertia", "evolve", "pipeline", "note", "annotations", "annotation", "accelerator", "deaccelerator"}
	strategies = []string{"build", "buy", "outsource", "market"}
	reNumber   = regexp.MustCompile(`^[0-9]+\.[0-9]+`)
	reFlowArr  = regexp.MustCompile(`^\+'[^']*'(<>|<|>)`)
	reAccDescr = regexp.MustCompile(`^accDescr(?:[\t ]*:([^\n\r]*)|\s*\{([^}]*)\})`)
	reAccTitle = regexp.MustCompile(`^accTitle[\t ]*:[^\n\r]*`)
	reTitle    = regexp.MustCompile(`^title(?:[\t ][^\n\r]*)?`)
	reInt      = regexp.MustCompile(`^(?:0|[1-9][0-9]*)`)
	reString   = regexp.MustCompile(`^(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`)
	reID       = regexp.MustCompile(`^\w(?:[-\w]*\w)?`)
	reComment  = regexp.MustCompile(`^%%[^\n\r]*`)
)

func lex(src string) ([]token, error) {
	var out []token
	line := 1
	for i := 0; i < len(src); {
		s := src[i:]
		k, n := match(s)
		switch {
		case n == 0:
			return nil, fmt.Errorf("wardley: line %d: unexpected character %q", line, s[:1])
		case k == tNewline:
			out = append(out, token{tNewline, "", line})
			line++
		case k != tEOF: // tEOF: hidden (whitespace, comments)
			out = append(out, token{k, s[:n], line})
			line += strings.Count(s[:n], "\n")
		}
		i += n
	}
	return append(out, token{kind: tEOF, line: line}), nil
}

// match is the first terminal matching at the start of s and its length;
// tEOF stands for a hidden one.
func match(s string) (kind, int) {
	c := s[0]
	switch {
	case c == ' ' || c == '\t':
		return tEOF, len(s) - len(strings.TrimLeft(s, " \t"))
	case c == '\n':
		return tNewline, 1
	case strings.HasPrefix(s, "\r\n"):
		return tNewline, 2
	case strings.HasPrefix(s, "%%"):
		return tEOF, len(reComment.FindString(s))
	}
	if strings.IndexByte("[,]@/-(){}", c) >= 0 {
		// A keyword yields to a terminal that matches it and more (LONGER_ALT).
		for _, a := range []string{"-->", "-.->"} {
			if strings.HasPrefix(s, a) {
				return tLinkArrow, len(a)
			}
		}
		if strings.HasPrefix(s, "->") {
			return tArrow, 2
		}
		return tPunct, 1
	}
	if m := reNumber.FindString(s); m != "" {
		return tNumber, len(m)
	}
	for _, p := range []string{"+<>", "+>", "+<"} {
		if strings.HasPrefix(s, p) {
			return tPort, len(p)
		}
	}
	if c == '>' {
		return tLinkArrow, 1
	}
	if m := reFlowArr.FindString(s); m != "" {
		return tLinkArrow, len(m)
	}
	if c == ';' {
		if n := strings.IndexAny(s, "\r\n"); n != 1 {
			if n < 0 {
				n = len(s)
			}
			return tLinkLabel, n
		}
	}
	for _, w := range strategies {
		if strings.HasPrefix(s, w) {
			return tStrategy, len(w)
		}
	}
	for _, w := range keywords {
		if strings.HasPrefix(s, w) {
			return tKeyword, len(w)
		}
	}
	if n := nameWithSpaces(s); n > 0 {
		return tName, n
	}
	for _, r := range []struct {
		k  kind
		re *regexp.Regexp
	}{{tAccDescr, reAccDescr}, {tAccTitle, reAccTitle}, {tTitle, reTitle}, {tInt, reInt}, {tString, reString}, {tID, reID}} {
		if m := r.re.FindString(s); m != "" {
			// Title and accessibility lines stop at a comment (?=%%).
			if i := strings.Index(m, "%%"); i >= 0 && r.k != tString && !strings.Contains(m[:i], "{") {
				m = m[:i]
			}
			return r.k, len(m)
		}
	}
	return tEOF, 0
}

// nameWithSpaces is NAME_WITH_SPACES: words of letters, digits, _ ( ) &
// and hyphens not starting an arrow, separated by blanks, the first word
// starting with a letter and not title, accTitle or accDescr.
func nameWithSpaces(s string) int {
	if len(s) > 5 && strings.HasPrefix(s, "title") && strings.IndexByte(" \t\n\r\f\v", s[5]) >= 0 ||
		strings.HasPrefix(s, "accTitle") || strings.HasPrefix(s, "accDescr") || !letter(s[0]) {
		return 0
	}
	word := func(i int) int {
		for i < len(s) {
			c := s[i]
			if letter(c) || c >= '0' && c <= '9' || strings.IndexByte("_()&", c) >= 0 || c == '-' && (i+1 == len(s) || s[i+1] != '>') {
				i++
				continue
			}
			break
		}
		return i
	}
	i := word(1)
	for {
		j := i
		for j < len(s) && (s[j] == ' ' || s[j] == '\t') {
			j++
		}
		if j == i || j == len(s) || !letter(s[j]) && s[j] != '(' {
			return i
		}
		i = word(j + 1)
	}
}

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// The grammar's statements, as the AST keeps them.
type (
	stage struct {
		name, second string
		boundary     *float64
	}
	label     struct{ x, y int }
	component struct {
		name                  string
		visibility, evolution float64
		label                 *label
		strategy              string
		inertia               bool
	}
	link struct {
		from, fromPort, arrow, to, toPort, label string
	}
	evolve struct {
		component string
		target    float64
	}
	pipeline struct {
		parent     string
		components []component // visibility unused
	}
	note struct {
		text                  string
		visibility, evolution float64
	}
	annotation struct {
		number int
		x, y   float64
		text   string
	}
	marker struct {
		name string
		x, y float64
	}
)

type ast struct {
	title, accTitle, accDescr string
	size                      *[2]int
	stages                    []stage
	anchors, components       []component
	links                     []link
	evolves                   []evolve
	pipelines                 []pipeline
	notes                     []note
	boxes                     [][2]float64
	annotations               []annotation
	accelerators, decelerated []marker
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.kind != tEOF {
		p.pos++
	}
	return t
}

func (p *parser) is(k kind, text string) bool {
	t := p.peek()
	return t.kind == k && (text == "" || t.text == text)
}

func (p *parser) accept(k kind, text string) bool {
	if p.is(k, text) {
		p.pos++
		return true
	}
	return false
}

func (p *parser) expect(k kind, text string) (token, error) {
	t := p.peek()
	if !p.is(k, text) {
		want := kindNames[k]
		if text != "" {
			want = strconv.Quote(text)
		}
		return t, fmt.Errorf("wardley: line %d: expecting %s, got %s", t.line, want, t)
	}
	return p.next(), nil
}

// eol is EOL: newlines, or the end of the input.
func (p *parser) eol() error {
	if p.is(tEOF, "") {
		return nil
	}
	if _, err := p.expect(tNewline, ""); err != nil {
		return err
	}
	for p.accept(tNewline, "") {
	}
	return nil
}

// name is (STRING | ID | NAME_WITH_SPACES), a string unquoted.
func (p *parser) name() (string, error) {
	t := p.peek()
	switch t.kind {
	case tString:
		p.pos++
		return unquote(t.text), nil
	case tID, tName:
		p.pos++
		return t.text, nil
	}
	return "", fmt.Errorf("wardley: line %d: expecting a name, got %s", t.line, t)
}

// unquote is Langium's convertString: the quotes off, each escaped
// character kept as itself.
func unquote(s string) string {
	var b strings.Builder
	for i := 1; i < len(s)-1; i++ {
		if s[i] == '\\' && i+1 < len(s)-1 {
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func (p *parser) number(k kind) (float64, error) {
	t, err := p.expect(k, "")
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(t.text, 64)
}

// pair is '[' a ',' b ']' of WARDLEY_NUMBERs, or of either kind of number.
func (p *parser) pair(anyNumber bool) (a, b float64, err error) {
	num := func() (float64, error) {
		if anyNumber && p.is(tInt, "") {
			return p.number(tInt)
		}
		return p.number(tNumber)
	}
	if _, err = p.expect(tPunct, "["); err != nil {
		return
	}
	if a, err = num(); err != nil {
		return
	}
	if _, err = p.expect(tPunct, ","); err != nil {
		return
	}
	if b, err = num(); err != nil {
		return
	}
	_, err = p.expect(tPunct, "]")
	return
}

func (p *parser) integer() (int, error) {
	t, err := p.expect(tInt, "")
	if err != nil {
		return 0, err
	}
	n, err := strconv.Atoi(t.text)
	if err != nil {
		return 0, fmt.Errorf("wardley: line %d: %w", t.line, err)
	}
	return n, nil
}

// parse reads the statements of wardley.langium.
func parse(src string) (*ast, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	for p.accept(tNewline, "") {
	}
	if _, err := p.expect(tKeyword, "wardley-beta"); err != nil {
		return nil, err
	}
	a := &ast{}
	for !p.is(tEOF, "") {
		if p.accept(tNewline, "") {
			continue
		}
		if err := p.statement(a); err != nil {
			return nil, err
		}
		if err := p.eol(); err != nil {
			return nil, err
		}
	}
	return a, nil
}

func (p *parser) statement(a *ast) error {
	t := p.peek()
	switch t.kind {
	case tTitle:
		p.pos++
		a.title = strings.TrimSpace(strings.TrimPrefix(t.text, "title"))
		return nil
	case tAccTitle:
		p.pos++
		a.accTitle = strings.TrimSpace(t.text[strings.IndexByte(t.text, ':')+1:])
		return nil
	case tAccDescr:
		p.pos++
		m := reAccDescr.FindStringSubmatch(t.text)
		a.accDescr = strings.TrimSpace(m[1] + m[2])
		return nil
	case tString, tID, tName:
		l, err := p.link()
		a.links = append(a.links, l)
		return err
	case tKeyword:
	default:
		return fmt.Errorf("wardley: line %d: unexpected %s", t.line, t)
	}
	p.pos++
	var err error
	switch t.text {
	case "size":
		var w, h int
		if _, err = p.expect(tPunct, "["); err == nil {
			if w, err = p.integer(); err == nil {
				if _, err = p.expect(tPunct, ","); err == nil {
					if h, err = p.integer(); err == nil {
						_, err = p.expect(tPunct, "]")
					}
				}
			}
		}
		a.size = &[2]int{w, h}
	case "evolution":
		a.stages = nil
		for {
			var s stage
			if s, err = p.stage(); err != nil {
				return err
			}
			a.stages = append(a.stages, s)
			if !p.accept(tArrow, "") {
				break
			}
		}
		if len(a.stages) < 2 {
			t := p.peek()
			return fmt.Errorf("wardley: line %d: expecting arrow, got %s", t.line, t)
		}
	case "anchor":
		var c component
		if c.name, err = p.name(); err == nil {
			c.visibility, c.evolution, err = p.pair(false)
		}
		a.anchors = append(a.anchors, c)
	case "component":
		var c component
		c, err = p.component(true)
		a.components = append(a.components, c)
	case "evolve":
		var e evolve
		if e.component, err = p.name(); err == nil {
			e.target, err = p.number(tNumber)
		}
		a.evolves = append(a.evolves, e)
	case "pipeline":
		var pl pipeline
		if pl.parent, err = p.name(); err != nil {
			return err
		}
		if _, err = p.expect(tPunct, "{"); err != nil {
			return err
		}
		if _, err = p.expect(tNewline, ""); err != nil {
			return err
		}
		for p.accept(tNewline, "") {
		}
		for p.is(tKeyword, "component") || len(pl.components) == 0 {
			if _, err = p.expect(tKeyword, "component"); err != nil {
				return err
			}
			var c component
			if c, err = p.component(false); err != nil {
				return err
			}
			pl.components = append(pl.components, c)
			if err = p.eol(); err != nil {
				return err
			}
		}
		_, err = p.expect(tPunct, "}")
		a.pipelines = append(a.pipelines, pl)
	case "note":
		var n note
		var s token
		if s, err = p.expect(tString, ""); err == nil {
			n.text = unquote(s.text)
			n.visibility, n.evolution, err = p.pair(false)
		}
		a.notes = append(a.notes, n)
	case "annotations":
		var x, y float64
		x, y, err = p.pair(true)
		a.boxes = append(a.boxes, [2]float64{x, y})
	case "annotation":
		var n annotation
		if n.number, err = p.integer(); err == nil {
			if _, err = p.expect(tPunct, ","); err == nil {
				if n.x, n.y, err = p.pair(true); err == nil {
					var s token
					if s, err = p.expect(tString, ""); err == nil {
						n.text = unquote(s.text)
					}
				}
			}
		}
		a.annotations = append(a.annotations, n)
	case "accelerator", "deaccelerator":
		var m marker
		if m.name, err = p.name(); err == nil {
			m.x, m.y, err = p.pair(false)
		}
		if t.text == "accelerator" {
			a.accelerators = append(a.accelerators, m)
		} else {
			a.decelerated = append(a.decelerated, m)
		}
	default:
		return fmt.Errorf("wardley: line %d: unexpected %s", t.line, t)
	}
	return err
}

// stage is EvolutionStage: name ('@' boundary)? ('/' second name)?.
func (p *parser) stage() (stage, error) {
	var s stage
	var err error
	if s.name, err = p.name(); err != nil {
		return s, err
	}
	if p.accept(tPunct, "@") {
		b, err := p.number(tNumber)
		if err != nil {
			return s, err
		}
		s.boundary = &b
	}
	if p.accept(tPunct, "/") {
		s.second, err = p.name()
	}
	return s, err
}

// component is Component (full) or PipelineComponent: a name, its
// coordinates (the evolution alone in a pipeline), a label offset, and in
// full a strategy and inertia.
func (p *parser) component(full bool) (component, error) {
	var c component
	var err error
	if c.name, err = p.name(); err != nil {
		return c, err
	}
	if full {
		c.visibility, c.evolution, err = p.pair(false)
	} else {
		if _, err = p.expect(tPunct, "["); err == nil {
			if c.evolution, err = p.number(tNumber); err == nil {
				_, err = p.expect(tPunct, "]")
			}
		}
	}
	if err != nil {
		return c, err
	}
	if p.accept(tKeyword, "label") {
		var l label
		if _, err = p.expect(tPunct, "["); err != nil {
			return c, err
		}
		for i, v := range []*int{&l.x, &l.y} {
			neg := p.accept(tPunct, "-")
			if *v, err = p.integer(); err != nil {
				return c, err
			}
			if neg {
				*v = -*v
			}
			sep := ","
			if i == 1 {
				sep = "]"
			}
			if _, err = p.expect(tPunct, sep); err != nil {
				return c, err
			}
		}
		c.label = &l
	}
	if !full {
		return c, nil
	}
	// '(' starts a strategy or an inertia in parentheses.
	if p.is(tPunct, "(") && p.toks[p.pos+1].kind == tStrategy {
		p.pos++
		c.strategy = p.next().text
		if _, err = p.expect(tPunct, ")"); err != nil {
			return c, err
		}
	}
	if p.accept(tKeyword, "inertia") {
		c.inertia = true
	} else if p.accept(tPunct, "(") {
		if _, err = p.expect(tKeyword, "inertia"); err != nil {
			return c, err
		}
		c.inertia = true
		_, err = p.expect(tPunct, ")")
	}
	return c, err
}

// link is Link: from port? arrow? to port? label?.
func (p *parser) link() (link, error) {
	var l link
	var err error
	if l.from, err = p.name(); err != nil {
		return l, err
	}
	if p.is(tPort, "") {
		l.fromPort = p.next().text
	}
	if p.is(tLinkArrow, "") || p.is(tArrow, "") {
		l.arrow = p.next().text
	}
	if l.to, err = p.name(); err != nil {
		return l, err
	}
	if p.is(tPort, "") {
		l.toPort = p.next().text
	}
	if p.is(tLinkLabel, "") {
		l.label = strings.TrimSpace(p.next().text[1:])
	}
	return l, nil
}
