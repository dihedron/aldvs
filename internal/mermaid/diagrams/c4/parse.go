package c4

import (
	"fmt"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/common"
)

// Diagram is a parsed C4 diagram (c4Db): its elements and boundaries, in
// the order first defined, and its relations.
type Diagram struct {
	Type       string // C4Context, C4Container, ...
	Title      string
	Elements   []*Element
	Boundaries []*Element // the first is "global", which holds the top level
	Rels       []*Element
	// ShapeInRow and BoundaryInRow are UpdateLayoutConfig's.
	ShapeInRow, BoundaryInRow int
}

// Element is a person, system, container or component, a boundary or
// deployment node, or a relation: mermaid's objects, whose fields a
// statement's $key="value" arguments may set by any name.
type Element struct {
	Alias          string
	Kind           string // typeC4Shape: person, external_system_db, ...; a relation's type
	NodeType       string // deployment nodes: node, nodeL, nodeR
	ParentBoundary string
	From, To       string // relations
	Wrap           bool
	fields         map[string]field
}

// field is a value mermaid keeps on an element: label, descr, techn and type
// as {text: value} (isText), the others as the value itself.
type field struct {
	val    string
	isText bool
}

// Text is a text field's text (label, descr, techn, type); "" when unset or
// set as a plain value (whose .text mermaid reads as undefined).
func (e *Element) Text(key string) string {
	if f, ok := e.fields[key]; ok && f.isText {
		return f.val
	}
	return ""
}

// Value is a plain field's value (bgColor, tags, ...); ok false when unset.
func (e *Element) Value(key string) (string, bool) {
	f, ok := e.fields[key]
	if !ok || f.isText {
		return "", false
	}
	return f.val, true
}

func (e *Element) has(key string) bool { _, ok := e.fields[key]; return ok }

func (e *Element) setText(key, v string) { e.fields[key] = field{v, true} }

// textFields are TEXT_FIELDS: those a $key="value" argument sets as text.
var textFields = map[string]bool{"label": true, "descr": true, "techn": true, "type": true}

// attr is an argument: a string, or $key="value".
type attr struct {
	key, val string
	kv       bool
}

// str is a positional argument as mermaid takes it; a $key="value" one is
// an object there, which reads as "[object Object]".
func (a attr) str() string {
	if a.kv {
		return "[object Object]"
	}
	return a.val
}

// maxDepth caps the nesting of boundaries: the parser and the layout
// recurse into them.
const maxDepth = 100

// maxElements caps elements, boundaries and relations together.
const maxElements = 1000

type parser struct {
	toks  []token
	pos   int
	d     *Diagram
	wrap  bool
	depth int
	// boundary parse state: c4Db's currentBoundaryParse, parentBoundaryParse
	// and boundaryParseStack.
	current, parent string
	stack           []string
}

// Parse reads a C4 diagram (c4Diagram.jison, c4Db.ts); wrap is the
// configuration's wrap, which mermaid copies onto every element.
func Parse(code string, wrap bool) (*Diagram, error) {
	toks, err := lexer.Lex(code)
	if err != nil {
		return nil, fmt.Errorf("c4: %w", err)
	}
	p := &parser{toks: toks, wrap: wrap, current: "global", stack: []string{""},
		d: &Diagram{ShapeInRow: 4, BoundaryInRow: 2}}
	p.d.Boundaries = []*Element{{Alias: "global", ParentBoundary: "", fields: map[string]field{
		"label": {"global", true}, "type": {"global", true}}}}
	if err := p.doc(); err != nil {
		return nil, err
	}
	return p.d, nil
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) fail(t token) error {
	return fmt.Errorf("c4: line %d: unexpected %s", t.Line, t)
}

func (p *parser) expect(k kind) error {
	if t := p.next(); t.Kind != k {
		return p.fail(t)
	}
	return nil
}

func (p *parser) doc() error {
	t := p.next()
	switch t.Kind {
	case tDirection:
		// start: direction, a diagram of a direction alone.
		return p.expect(tEOF)
	case tDiagram:
	default:
		return p.fail(t)
	}
	if err := p.expect(tNewline); err != nil {
		return err
	}
	if err := p.statements(false); err != nil {
		return err
	}
	if err := p.expect(tEOF); err != nil {
		return err
	}
	p.d.Type = common.SanitizeText(t.Text)
	return nil
}

func isOther(k kind) bool {
	switch k {
	case tTitle, tAccDescription, tAccTitle, tAccDescr, tAccDescrMultiValue:
		return true
	}
	return false
}

func isDiagram(k kind) bool {
	switch k {
	case tBoundary, tElement, tRel, tRelIndex, tUpdateElStyle, tUpdateRelStyle, tUpdateLayoutConfig:
		return true
	}
	return false
}

func isEnd(k kind) bool { return k == tEOF || k == tRBrace }

// statements is the grammar's statements (a boundary's diagramStatements
// when inBoundary): statements on lines of their own, where an other
// statement (title, accessibility) may be followed by a diagram statement
// on the same line; a boundary's first one is a diagram statement.
func (p *parser) statements(inBoundary bool) error {
	first := true
	for {
		t := p.peek()
		switch {
		case isOther(t.Kind) && !(first && inBoundary):
			if err := p.other(); err != nil {
				return err
			}
			if t := p.peek(); t.Kind == tNewline {
				p.next()
				if !isOther(p.peek().Kind) && !isDiagram(p.peek().Kind) && !isEnd(p.peek().Kind) {
					return p.fail(p.peek())
				}
			} else if !isDiagram(t.Kind) && !isEnd(t.Kind) {
				return p.fail(t)
			}
		case isDiagram(t.Kind):
			if err := p.diagram(); err != nil {
				return err
			}
			switch t := p.peek(); {
			case t.Kind == tNewline:
				p.next()
				if !isOther(p.peek().Kind) && !isDiagram(p.peek().Kind) && !isEnd(p.peek().Kind) {
					return p.fail(p.peek())
				}
			case !isEnd(t.Kind):
				return p.fail(t)
			}
		case !first && isEnd(t.Kind):
			return nil
		default:
			return p.fail(t)
		}
		first = false
	}
}

func (p *parser) other() error {
	t := p.next()
	switch t.Kind {
	case tTitle:
		p.d.Title = common.SanitizeText(t.Text[6:])
	case tAccDescription, tAccDescrMultiValue:
		// Accessibility text: not drawn.
	case tAccTitle:
		return p.expect(tAccTitleValue)
	case tAccDescr:
		return p.expect(tAccDescrValue)
	}
	return nil
}

func (p *parser) attributes() ([]attr, error) {
	var out []attr
	for {
		t := p.peek()
		switch t.Kind {
		case tStr:
			p.next()
			out = append(out, attr{val: strings.TrimSpace(t.Text)})
			continue
		case tAttributeEmpty:
			p.next()
			out = append(out, attr{})
			continue
		case tStrKey:
			p.next()
			v := p.next()
			if v.Kind != tStrValue {
				return nil, p.fail(v)
			}
			out = append(out, attr{key: strings.TrimSpace(t.Text), val: strings.TrimSpace(v.Text), kv: true})
			continue
		}
		if len(out) == 0 {
			return nil, p.fail(t)
		}
		return out, nil
	}
}

func (p *parser) count() error {
	if len(p.d.Elements)+len(p.d.Boundaries)+len(p.d.Rels) > maxElements {
		return fmt.Errorf("c4: more than %d elements, boundaries and relations", maxElements)
	}
	return nil
}

func (p *parser) diagram() error {
	t := p.next()
	args, err := p.attributes()
	if err != nil {
		return err
	}
	switch t.Kind {
	case tElement:
		p.addElement(t.Text, args)
	case tRel:
		p.addRel(t.Text, args)
	case tRelIndex:
		p.addRel("rel", args[1:])
	case tUpdateElStyle:
		p.updateElStyle(args)
	case tUpdateRelStyle:
		p.updateRelStyle(args)
	case tUpdateLayoutConfig:
		p.updateLayoutConfig(args)
	case tBoundary:
		return p.boundary(t, args)
	}
	return p.count()
}

// boundary is a boundary or deployment node and the statements between
// its braces.
func (p *parser) boundary(t token, args []attr) error {
	if p.depth++; p.depth > maxDepth {
		return fmt.Errorf("c4: line %d: boundaries nested deeper than %d", t.Line, maxDepth)
	}
	switch t.Text {
	case "enterprise_boundary":
		p.addBoundary(insertAt(args, 2, attr{val: "ENTERPRISE"}), "system", "")
	case "system_boundary":
		p.addBoundary(insertAt(args, 2, attr{val: "SYSTEM"}), "system", "")
	case "boundary":
		p.addBoundary(args, "system", "")
	case "container_boundary":
		p.addBoundary(insertAt(args, 2, attr{val: "CONTAINER"}), "container", "")
	default: // node, nodeL, nodeR
		p.addBoundary(args, "node", t.Text)
	}
	if err := p.count(); err != nil {
		return err
	}
	// boundaryStart LBRACE NEWLINE | boundaryStart NEWLINE LBRACE [NEWLINE]
	if p.peek().Kind == tNewline {
		p.next()
		if err := p.expect(tLBrace); err != nil {
			return err
		}
		if p.peek().Kind == tNewline {
			p.next()
		}
	} else {
		if err := p.expect(tLBrace); err != nil {
			return err
		}
		if err := p.expect(tNewline); err != nil {
			return err
		}
	}
	if err := p.statements(true); err != nil {
		return err
	}
	if err := p.expect(tRBrace); err != nil {
		return err
	}
	p.popBoundary()
	p.depth--
	return nil
}

// insertAt is JavaScript's splice(i, 0, a): at the end when i is past it.
func insertAt(args []attr, i int, a attr) []attr {
	i = min(i, len(args))
	out := append(append(append([]attr(nil), args[:i]...), a), args[i:]...)
	return out
}

func arg(args []attr, i int) (attr, bool) {
	if i < len(args) {
		return args[i], true
	}
	return attr{}, false
}

// setField is how c4Db sets a field from an argument: a string as text
// (key), a $key="value" as the key it names (text when a text field).
func setField(e *Element, key string, a attr) {
	if a.kv {
		e.fields[a.key] = field{a.val, textFields[a.key]}
		return
	}
	e.setText(key, a.val)
}

// setOptional is the `if undefined ??= {text: ""}` fields (descr, techn).
func setOptional(e *Element, key string, args []attr, i int) {
	if a, ok := arg(args, i); ok {
		setField(e, key, a)
	} else if !e.has(key) {
		e.setText(key, "")
	}
}

// assign is assignAttributes: sprite, tags, link as plain values, or the
// keys they name.
func assign(e *Element, args []attr, from int, keys ...string) {
	for i, k := range keys {
		a, ok := arg(args, from+i)
		if !ok {
			continue
		}
		if a.kv {
			e.fields[a.key] = field{a.val, textFields[a.key]}
		} else {
			e.fields[k] = field{a.val, false}
		}
	}
}

func find(list []*Element, alias string) *Element {
	for _, e := range list {
		if e.Alias == alias {
			return e
		}
	}
	return nil
}

// addElement is addPersonOrSystem, addContainer and addComponent: the
// containers and components take a technology before the description.
func (p *parser) addElement(kind string, args []attr) {
	alias, _ := arg(args, 0)
	e := find(p.d.Elements, alias.str())
	if e == nil {
		e = &Element{Alias: alias.str(), fields: map[string]field{}}
		p.d.Elements = append(p.d.Elements, e)
	}
	label, _ := arg(args, 1)
	e.setText("label", label.str())
	i := 2
	if !strings.Contains(kind, "person") && !strings.Contains(kind, "system") {
		setOptional(e, "techn", args, i)
		i++
	}
	setOptional(e, "descr", args, i)
	assign(e, args, i+1, "sprite", "tags", "link")
	e.Kind = kind
	e.ParentBoundary = p.current
	e.Wrap = p.wrap
}

// addBoundary is addPersonOrSystemBoundary, addContainerBoundary and
// addDeploymentNode (with a description, nodeType set).
func (p *parser) addBoundary(args []attr, defType, nodeType string) {
	alias, _ := arg(args, 0)
	e := find(p.d.Boundaries, alias.str())
	if e == nil {
		e = &Element{Alias: alias.str(), fields: map[string]field{}}
		p.d.Boundaries = append(p.d.Boundaries, e)
	}
	label, _ := arg(args, 1)
	e.setText("label", label.str())
	if a, ok := arg(args, 2); ok {
		setField(e, "type", a)
	} else {
		e.setText("type", defType)
	}
	next := 3
	if nodeType != "" {
		setOptional(e, "descr", args, 3)
		next = 4
		assign(e, args, next+1, "tags", "link") // sprite is not kept
		e.NodeType = nodeType
	} else {
		assign(e, args, next, "tags", "link")
	}
	e.ParentBoundary = p.current
	e.Wrap = p.wrap
	p.parent = p.current
	p.current = e.Alias
	p.stack = append(p.stack, p.parent)
}

// popBoundary is popBoundaryParseStack.
func (p *parser) popBoundary() {
	p.current = p.parent
	p.stack = p.stack[:len(p.stack)-1]
	p.parent = p.stack[len(p.stack)-1]
}

// addRel is addRel: dropped without from, to and label.
func (p *parser) addRel(typ string, args []attr) {
	if len(args) < 3 {
		return
	}
	from, to := args[0].str(), args[1].str()
	var r *Element
	for _, o := range p.d.Rels {
		if o.From == from && o.To == to {
			r = o
			break
		}
	}
	if r == nil {
		r = &Element{fields: map[string]field{}}
		p.d.Rels = append(p.d.Rels, r)
	}
	r.Kind, r.From, r.To = typ, from, to
	r.setText("label", args[2].str())
	setOptional(r, "techn", args, 3)
	setOptional(r, "descr", args, 4)
	assign(r, args, 5, "sprite", "tags", "link")
	r.Wrap = p.wrap
}

// setStyle sets plain fields from arguments: a string as key, a
// $key="value" as the key it names.
func setStyle(e *Element, args []attr, from int, keys ...string) {
	for i, k := range keys {
		a, ok := arg(args, from+i)
		if !ok {
			continue
		}
		if a.kv {
			e.fields[a.key] = field{a.val, false}
		} else {
			e.fields[k] = field{a.val, false}
		}
	}
}

func (p *parser) updateElStyle(args []attr) {
	name, _ := arg(args, 0)
	e := find(p.d.Elements, name.str())
	if e == nil {
		if e = find(p.d.Boundaries, name.str()); e == nil {
			return
		}
	}
	setStyle(e, args, 1, "bgColor", "fontColor", "borderColor", "shadowing", "shape", "sprite", "techn",
		"legendText", "legendSprite")
}

func (p *parser) updateRelStyle(args []attr) {
	from, _ := arg(args, 0)
	to, _ := arg(args, 1)
	for _, r := range p.d.Rels {
		if r.From == from.str() && r.To == to.str() {
			setStyle(r, args, 2, "textColor", "lineColor", "offsetX", "offsetY")
			return
		}
	}
}

func (p *parser) updateLayoutConfig(args []attr) {
	val := func(i int) (int, bool) {
		a, ok := arg(args, i)
		if !ok {
			return 0, false
		}
		return parseInt(a.val)
	}
	if n, ok := val(0); ok && n >= 1 {
		p.d.ShapeInRow = n
	}
	if n, ok := val(1); ok && n >= 1 {
		p.d.BoundaryInRow = n
	}
}

// parseInt is JavaScript's parseInt: optional spaces and sign, then
// digits; ok false for NaN.
func parseInt(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\n\r\f\v")
	neg := false
	if s != "" && (s[0] == '+' || s[0] == '-') {
		neg = s[0] == '-'
		s = s[1:]
	}
	n, digits := 0, 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		if n < 1<<40 {
			n = n*10 + int(c-'0')
		}
		digits++
	}
	if digits == 0 {
		return 0, false
	}
	if neg {
		n = -n
	}
	return n, true
}
