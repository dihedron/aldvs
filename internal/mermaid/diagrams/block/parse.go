package block

import (
	"fmt"
	"strconv"
	"strings"
)

// maxDepth caps the nesting of blocks: the parser and the layout recurse.
const maxDepth = 100

// maxElements caps blocks, spaces and links together.
const maxElements = 1000

// Block is a block of the diagram (blockDB's Block): a node, a composite
// holding blocks, a space, or one of the statements the parser hands the
// db (a link, a column setting, a class or style).
type Block struct {
	ID    string
	Label string
	// Type is the block's shape (square, round, composite, space, na, ...),
	// or edge, column-setting, classDef, applyClass, applyStyles.
	Type           string
	Directions     []string
	WidthInColumns int // 0 when unset
	Children       []*Block
	// Columns is a composite's column count, -1 for auto; columns
	// statements set it.
	Columns    int
	hasColumns bool
	Classes    []string
	Styles     []string
	ColorIndex *int

	// The parser's statements.
	width                      int // space:N
	css, styleClass, stylesStr string
	Start, End                 string // links
	ArrowStart, ArrowEnd       string
	Thickness, Pattern         string
	columnsStatement           int
	size                       *size
}

// size is a block's laid out size and centre.
type size struct{ w, h, x, y float64 }

// Diagram is a parsed block diagram (blockDB): the root's children, every
// block by id, the links and the classes.
type Diagram struct {
	Root    *Block
	Blocks  map[string]*Block
	Edges   []*Block
	Classes map[string][]string // classDef styles by name

	edgeCount map[string]int
	colors    int
	spaces    int
}

// Parse reads a block diagram.
func Parse(code string) (*Diagram, error) {
	toks, err := lexer.Lex(code)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	stmts, err := p.diagram()
	if err != nil {
		return nil, err
	}
	d := &Diagram{
		Root:      &Block{ID: "root", Type: "composite", Columns: -1},
		Blocks:    map[string]*Block{},
		Classes:   map[string][]string{},
		edgeCount: map[string]int{},
	}
	d.Blocks["root"] = d.Root
	if err := d.populate(stmts, d.Root); err != nil {
		return nil, err
	}
	return d, nil
}

type parser struct {
	toks  []token
	pos   int
	depth int
	count int
}

func (p *parser) peek() token { return p.toks[p.pos] }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) unexpected(t token) error {
	name := names[t.Kind]
	if t.Kind != tEOF {
		name += " " + strconv.Quote(t.Text)
	}
	return fmt.Errorf("line %d: unexpected %s", t.Line, name)
}

func (p *parser) expect(k kind) (token, error) {
	t := p.next()
	if t.Kind != k {
		return t, p.unexpected(t)
	}
	return t, nil
}

// diagram is start: BLOCK_DIAGRAM_KEY document EOF.
func (p *parser) diagram() ([]*Block, error) {
	if _, err := p.expect(tKey); err != nil {
		return nil, err
	}
	stmts, err := p.document()
	if err != nil {
		return nil, err
	}
	if _, err := p.expect(tEOF); err != nil {
		return nil, err
	}
	return stmts, nil
}

// document is one statement or more, up to the end of the input or of the
// enclosing block.
func (p *parser) document() ([]*Block, error) {
	var out []*Block
	for {
		k := p.peek().Kind
		if len(out) > 0 && (k == tEOF || k == tEnd) {
			return out, nil
		}
		st, err := p.statement()
		if err != nil {
			return nil, err
		}
		for _, b := range st {
			p.count++
			if b.Type == "space" {
				p.count += b.width - 1
			}
		}
		if p.count > maxElements {
			return nil, fmt.Errorf("more than %d blocks and links", maxElements)
		}
		out = append(out, st...)
	}
}

func (p *parser) statement() ([]*Block, error) {
	t := p.next()
	switch t.Kind {
	case tNodeID:
		return p.nodeStatement(t)
	case tColumns:
		n, err := strconv.Atoi(t.Text)
		if err != nil {
			return nil, fmt.Errorf("line %d: columns %s: %w", t.Line, t.Text, err)
		}
		return []*Block{{Type: "column-setting", columnsStatement: n}}, nil
	case tSpaceBlock:
		n, err := strconv.Atoi(t.Text)
		if err != nil || n > maxElements {
			return nil, fmt.Errorf("line %d: space wider than %d", t.Line, maxElements)
		}
		return []*Block{{Type: "space", width: n}}, nil
	case tKey, tIDBlock:
		if p.depth++; p.depth > maxDepth {
			return nil, fmt.Errorf("line %d: blocks nested deeper than %d", t.Line, maxDepth)
		}
		defer func() { p.depth-- }()
		b := &Block{Type: "composite"}
		if t.Kind == tIDBlock {
			id, err := p.expect(tNodeID)
			if err != nil {
				return nil, err
			}
			st, err := p.nodeStatement(id)
			if err != nil {
				return nil, err
			}
			if len(st) != 1 {
				// mermaid spreads the link's three objects into the block.
				return nil, fmt.Errorf("line %d: a link cannot name a block", t.Line)
			}
			b = st[0]
			b.Type = "composite"
		}
		children, err := p.document()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(tEnd); err != nil {
			return nil, err
		}
		b.Children = children
		return []*Block{b}, nil
	case tClassDef:
		id, err := p.expect(tClassDefID)
		if err != nil {
			return nil, err
		}
		css, err := p.expect(tClassDefOpts)
		if err != nil {
			return nil, err
		}
		return []*Block{{Type: "classDef", ID: trim(id.Text), css: trim(css.Text)}}, nil
	case tClass:
		ids, err := p.expect(tClassIDs)
		if err != nil {
			return nil, err
		}
		cl, err := p.expect(tStyleClass)
		if err != nil {
			return nil, err
		}
		return []*Block{{Type: "applyClass", ID: trim(ids.Text), styleClass: trim(cl.Text)}}, nil
	case tStyle:
		ids, err := p.expect(tStyleIDs)
		if err != nil {
			return nil, err
		}
		st, err := p.expect(tStyleData)
		if err != nil {
			return nil, err
		}
		return []*Block{{Type: "applyStyles", ID: trim(ids.Text), stylesStr: trim(st.Text)}}, nil
	}
	return nil, p.unexpected(t)
}

// nodeStatement is a node, a node with its width in columns, or nodes
// joined by links.
func (p *parser) nodeStatement(id token) ([]*Block, error) {
	n, err := p.node(id)
	if err != nil {
		return nil, err
	}
	if p.peek().Kind == tSize {
		t := p.next()
		w, err := strconv.Atoi(t.Text)
		if err != nil || w > maxElements {
			return nil, fmt.Errorf("line %d: block wider than %d columns", t.Line, maxElements)
		}
		n.WidthInColumns = w
		return []*Block{n}, nil
	}
	if k := p.peek().Kind; k != tLink && k != tStartLink {
		n.WidthInColumns = 1
		return []*Block{n}, nil
	}
	out := []*Block{n}
	for k := p.peek().Kind; k == tLink || k == tStartLink; k = p.peek().Kind {
		if len(out) > 1 {
			// mermaid reads the first link's three objects as one node,
			// which has no id.
			return nil, fmt.Errorf("line %d: chained links are not supported", p.peek().Line)
		}
		typ, label, err := p.link()
		if err != nil {
			return nil, err
		}
		id, err := p.expect(tNodeID)
		if err != nil {
			return nil, err
		}
		to, err := p.node(id)
		if err != nil {
			return nil, err
		}
		from := out[0]
		from.WidthInColumns = 0
		e := &Block{
			ID: from.ID + "-" + to.ID, Type: "edge", Start: from.ID, End: to.ID, Label: label,
			ArrowEnd: arrowEnd(typ), ArrowStart: arrowStart(typ), Thickness: "normal", Pattern: "solid",
			Directions: to.Directions,
		}
		if strings.Contains(typ, "==") {
			e.Thickness = "thick"
		}
		if strings.Contains(typ, ".-") {
			e.Pattern = "dotted"
		}
		out = append(out, e, to)
	}
	return out, nil
}

// node is NODE_ID with an optional shape and label.
func (p *parser) node(id token) (*Block, error) {
	b := &Block{ID: id.Text, Type: "na"}
	switch p.peek().Kind {
	case tDStart:
		start := p.next()
		label, err := p.expect(tStr)
		if err != nil {
			return nil, err
		}
		end, err := p.expect(tDEnd)
		if err != nil {
			return nil, err
		}
		b.Label, b.Type = label.Text, shapeType(start.Text+end.Text)
	case tArrowStart:
		start := p.next()
		label, err := p.expect(tStr)
		if err != nil {
			return nil, err
		}
		for p.peek().Kind == tDir {
			b.Directions = append(b.Directions, p.next().Text)
		}
		if len(b.Directions) == 0 {
			return nil, p.unexpected(p.peek())
		}
		end, err := p.expect(tArrowEnd)
		if err != nil {
			return nil, err
		}
		b.Label, b.Type = label.Text, shapeType(start.Text+end.Text)
	}
	return b, nil
}

// link is LINK, or START_LINK LINK_LABEL STR LINK: the link's text and its
// label.
func (p *parser) link() (string, string, error) {
	t := p.next()
	if t.Kind == tLink {
		return t.Text, "", nil
	}
	if _, err := p.expect(tLinkLabel); err != nil {
		return "", "", err
	}
	label, err := p.expect(tStr)
	if err != nil {
		return "", "", err
	}
	end, err := p.expect(tLink)
	if err != nil {
		return "", "", err
	}
	return end.Text, label.Text, nil
}

// shapeType is typeStr2Type.
func shapeType(s string) string {
	switch s {
	case "[]":
		return "square"
	case "()":
		return "round"
	case "(())":
		return "circle"
	case ">]":
		return "rect_left_inv_arrow"
	case "{}":
		return "diamond"
	case "{{}}":
		return "hexagon"
	case "([])":
		return "stadium"
	case "[[]]":
		return "subroutine"
	case "[()]":
		return "cylinder"
	case "((()))":
		return "doublecircle"
	case "[//]":
		return "lean_right"
	case `[\\]`:
		return "lean_left"
	case `[/\]`:
		return "trapezoid"
	case `[\/]`:
		return "inv_trapezoid"
	case "<[]>":
		return "block_arrow"
	}
	return "na"
}

// arrowEnd is edgeStrToEdgeData.
func arrowEnd(s string) string {
	s = trim(s)
	if s == "" {
		return ""
	}
	switch s[len(s)-1] {
	case 'x':
		return "arrow_cross"
	case 'o':
		return "arrow_circle"
	case '>':
		return "arrow_point"
	}
	return ""
}

// arrowStart is edgeStrToEdgeStartData.
func arrowStart(s string) string {
	s = trim(s)
	if s == "" {
		return "arrow_open"
	}
	switch s[0] {
	case 'x':
		return "arrow_cross"
	case 'o':
		return "arrow_circle"
	case '<':
		return "arrow_point"
	}
	return "arrow_open"
}

// populate is populateBlockDatabase: it registers the blocks of a list,
// applies its classes and styles, and makes the new ones the parent's
// children (a block named again only updates the first).
func (d *Diagram) populate(list []*Block, parent *Block) error {
	var children []*Block
	for _, b := range list {
		switch b.Type {
		case "classDef":
			d.addClass(b.ID, b.css)
			continue
		case "applyClass":
			for _, id := range strings.Split(b.ID, ",") {
				found := d.Blocks[id]
				if found == nil {
					id = trim(id)
					found = &Block{ID: id, Type: "na"}
					d.Blocks[id] = found
				}
				found.Classes = append(found.Classes, b.styleClass)
			}
			continue
		case "applyStyles":
			found := d.Blocks[b.ID]
			if found == nil {
				// mermaid.js fails on it (foundBlock is undefined).
				return fmt.Errorf("style for an unknown block %q", b.ID)
			}
			if b.stylesStr != "" {
				found.Styles = strings.Split(b.stylesStr, ",")
			}
			continue
		case "column-setting":
			parent.Columns, parent.hasColumns = b.columnsStatement, true
			continue
		case "edge":
			d.edgeCount[b.ID]++
			b.ID = strconv.Itoa(d.edgeCount[b.ID]) + "-" + b.ID
			d.Edges = append(d.Edges, b)
			continue
		}
		if b.Type == "space" {
			d.spaces++
			b.ID = "space-" + strconv.Itoa(d.spaces) // mermaid's is random
		}
		if b.ID == "" {
			d.spaces++
			b.ID = "block-" + strconv.Itoa(d.spaces) // mermaid's is random
		}
		if b.Label == "" && b.Type != "composite" {
			b.Label = b.ID
		}
		existing := d.Blocks[b.ID]
		if existing == nil {
			if b.Type == "composite" {
				c := d.colors
				b.ColorIndex = &c
				d.colors++
			}
			d.Blocks[b.ID] = b
		} else {
			if b.Type != "na" {
				existing.Type = b.Type
			}
			if b.Label != b.ID {
				existing.Label = b.Label
			}
		}
		if b.Children != nil {
			if err := d.populate(b.Children, b); err != nil {
				return err
			}
		}
		switch {
		case b.Type == "space":
			for j := range max(b.width, 0) {
				c := *b
				c.ID = b.ID + "-" + strconv.Itoa(j)
				d.Blocks[c.ID] = &c
				children = append(children, &c)
			}
		case existing == nil:
			children = append(children, b)
		}
	}
	parent.Children = children
	return nil
}

// addClass is addStyleClass: a classDef's styles, the first ";" of each
// dropped.
func (d *Diagram) addClass(id, css string) {
	for _, a := range strings.Split(css, ",") {
		if i := strings.IndexByte(a, ';'); i >= 0 {
			a = a[:i] + a[i+1:]
		}
		d.Classes[id] = append(d.Classes[id], trim(a))
	}
}

// columns is a composite's column count, -1 for none (block.columns ?? -1).
func (b *Block) columns() int {
	if b.hasColumns {
		return b.Columns
	}
	return -1
}

// span is widthInColumns ?? 1.
func (b *Block) span() int {
	if b.WidthInColumns == 0 {
		return 1
	}
	return b.WidthInColumns
}
