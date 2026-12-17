package ishikawa

import (
	"fmt"
	"strings"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/common"
	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/jison"
)

type kind uint8

const (
	tFinal kind = iota // the end of the token list
	tSkip
	tSpaceLine
	tKey
	tNL
	tSpaceList
	tText
	tEOF // the grammar's EOF: the rule matching the end of the input
)

var names = map[kind]string{
	tFinal: "end of input", tSpaceLine: "blank line", tKey: "ishikawa", tNL: "newline",
	tSpaceList: "indentation", tText: "text", tEOF: "end of input",
}

type token = jison.Token[kind]

// lexer is ishikawa.jison's lexer, in its order.
var lexer = jison.New(jison.Options[kind]{Skip: tSkip, EOF: tFinal, CaseInsensitive: true},
	jison.On("", `\s*%%.*`, tSpaceLine),
	jison.On("", `ishikawa-beta\b`, tKey),
	jison.On("", `ishikawa\b`, tKey),
	jison.On("", `[\s]+[\n]`, tSpaceLine),
	jison.On("", `[\n]+`, tNL),
	jison.On("", `[\s]+`, tSpaceList),
	jison.On("", `[^\n]+`, tText),
	jison.On("", `$`, tEOF),
)

// Node is a cause; the root is the effect, the fish's head.
type Node struct {
	Text     string
	Children []*Node
}

// maxDepth bounds the causes' nesting: the layout recurses on it.
const maxDepth = 100

type db struct {
	root      *Node
	stack     []entry
	baseLevel int
	based     bool
}

type entry struct {
	level int
	node  *Node
}

// add is IshikawaDB.addNode: the first line is the root; an indentation
// deeper than the line before's makes a child of it.
func (d *db) add(rawLevel int, text string) error {
	label := common.SanitizeText(text)
	if d.root == nil {
		d.root = &Node{Text: label}
		d.stack = []entry{{0, d.root}}
		return nil
	}
	if !d.based {
		d.baseLevel, d.based = rawLevel, true
	}
	level := max(rawLevel-d.baseLevel+1, 1)
	for len(d.stack) > 1 && d.stack[len(d.stack)-1].level >= level {
		d.stack = d.stack[:len(d.stack)-1]
	}
	if len(d.stack) > maxDepth {
		return fmt.Errorf("ishikawa: causes nested deeper than %d", maxDepth)
	}
	n := &Node{Text: label}
	parent := d.stack[len(d.stack)-1].node
	parent.Children = append(parent.Children, n)
	d.stack = append(d.stack, entry{level, n})
	return nil
}

// Parse reads an ishikawa diagram (ishikawa.jison); the root is nil when
// the diagram has only comments. The grammar:
//
//	start     : spaceLines? ISHIKAWA NL? (statement stop)+
//	spaceLines: SPACELINE (SPACELINE | NL)*
//	stop      : (NL | EOF | SPACELINE) (NL | EOF)*
//	statement : SPACELIST TEXT | TEXT | SPACELINE | SPACELIST
func Parse(code string) (*Node, error) {
	toks, err := lexer.Lex(code)
	if err != nil {
		return nil, err
	}
	p := parser{toks: toks}
	if p.is(tSpaceLine) {
		for p.is(tSpaceLine) || p.is(tNL) {
			p.pos++
		}
	}
	if err := p.expect(tKey); err != nil {
		return nil, err
	}
	if p.is(tNL) {
		p.pos++
	}
	var d db
	for first := true; first || !p.is(tFinal); first = false {
		t := p.next()
		switch t.Kind {
		case tSpaceList:
			if p.is(tText) {
				if err := d.add(len(t.Text), strings.TrimSpace(p.next().Text)); err != nil {
					return nil, err
				}
			}
		case tText:
			if err := d.add(0, strings.TrimSpace(t.Text)); err != nil {
				return nil, err
			}
		case tSpaceLine:
		default:
			return nil, p.unexpected(t, "text")
		}
		if t := p.next(); t.Kind != tNL && t.Kind != tEOF && t.Kind != tSpaceLine {
			return nil, p.unexpected(t, "newline")
		}
		for p.is(tNL) || p.is(tEOF) {
			p.pos++
		}
	}
	return d.root, nil
}

type parser struct {
	toks []token
	pos  int
}

func (p *parser) is(k kind) bool { return p.toks[p.pos].Kind == k }

func (p *parser) next() token {
	t := p.toks[p.pos]
	if t.Kind != tFinal {
		p.pos++
	}
	return t
}

func (p *parser) expect(k kind) error {
	if t := p.next(); t.Kind != k {
		return p.unexpected(t, names[k])
	}
	return nil
}

func (p *parser) unexpected(t token, want string) error {
	return fmt.Errorf("Parse error on line %d: expecting %s, got %s", t.Line, want, names[t.Kind])
}
