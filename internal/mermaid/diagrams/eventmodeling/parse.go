package eventmodeling

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/langium"
)

// Frame is a time frame (tf) or a reset frame (rf): a model entity at a
// point of the timeline.
type Frame struct {
	// Name is the frame's number, as written ("01").
	Name  string
	Reset bool
	// Type is the entity's type keyword (ui, cmd, evt, ...).
	Type string
	// Entity is the entity's qualified name, its parts joined by dots.
	Entity string
	// Sources are the frames (->>) the frame follows from.
	Sources []string
	// DataRef names a data entity ([[name]]); Inline is the data written
	// in line ({...}, "..." or '...'), with its delimiters.
	DataRef, Inline       string
	HasDataRef, HasInline bool
	Line                  int
}

// Model is a parsed diagram. Entities, notes and given/when/then blocks
// are read but mermaid.js draws none of them.
type Model struct {
	Title  string
	Frames []Frame
	// Data are the data entities' blocks, by name; the first of a name wins.
	Data map[string]string
}

// maxFrames bounds the frames: layout is quadratic in them.
const maxFrames = 1000

var entityTypes = []string{"rmo", "readmodel", "ui", "cmd", "command", "evt", "event", "pcr", "processor"}

var dataTypes = []string{"json", "jsobj", "figma", "salt", "uri", "md", "html", "text"}

// lexer is eventmodeling.langium's: its terminals in the grammar's order.
var lexer = langium.NewOrderedLexer("eventmodeling", "eventmodeling",
	append(append([]string{"`", ".", "tf", "timeframe", "rf", "resetframe", "->>", "[[", "]]",
		"entity", "data", "note", "gwt", "given", "when", "then"}, entityTypes...), dataTypes...),
	langium.Terminal{Kind: "EM_ID", Match: langium.Re(`[_a-zA-Z]\w*`)},
	langium.Terminal{Kind: "EM_FID", Match: langium.Re(`\d{1,3}`)},
	langium.Terminal{Kind: "EM_DATA_INLINE", Match: langium.Re(`\{` + jsDot + `*\}|"` + jsDot + `*"|'` + jsDot + `*'`)},
	langium.Terminal{Kind: "EM_DATA_BLOCK", Match: dataBlock},
	langium.AccDescrRule,
	langium.AccTitleRule,
	langium.TitleRule,
	langium.Whitespace,
	langium.Comment,
	langium.Terminal{Kind: "ML_COMMENT", Match: langium.Re(`/\*[\s\S]*?\*/`), Hidden: true},
	langium.Terminal{Kind: "SL_COMMENT", Match: langium.Re(`//[^\n\r]*`), Hidden: true},
)

// jsDot is JavaScript's . : any character but a line terminator.
const jsDot = `[^\n\r\x{2028}\x{2029}]`

// dataBlock is EM_DATA_BLOCK, /\{[\t ]*\r?\n(?:[\S\s]*?\r?\n)?\}(?:\r?\n|(?!\S))/:
// a brace, a line break, and the first line starting with a closing brace
// followed by a line break, a blank or the end.
func dataBlock(s string) int {
	if s == "" || s[0] != '{' {
		return 0
	}
	i := 1
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i < len(s) && s[i] == '\r' {
		i++
	}
	if i >= len(s) || s[i] != '\n' {
		return 0
	}
	body := i + 1
	end := func(j int) int { // j is just past a '}'
		switch {
		case strings.HasPrefix(s[j:], "\r\n"):
			return j + 2
		case strings.HasPrefix(s[j:], "\n"):
			return j + 1
		case j == len(s):
			return j
		}
		r, _ := utf8.DecodeRuneInString(s[j:])
		if jsSpace(r) {
			return j
		}
		return 0
	}
	for k := body; k < len(s); k++ {
		if s[k] == '\n' && k+1 < len(s) && s[k+1] == '}' {
			if n := end(k + 2); n > 0 {
				return n
			}
		}
	}
	if body < len(s) && s[body] == '}' {
		return end(body + 1)
	}
	return 0
}

func jsSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }

type parser struct{ langium.Parser }

// Parse reads an eventmodeling diagram.
func Parse(src string) (*Model, error) {
	toks, err := lexer.Lex(src)
	if err != nil {
		return nil, err
	}
	p := &parser{langium.Parser{Name: "eventmodeling", Toks: toks}}
	m := &Model{Data: map[string]string{}}
	if _, err := p.Expect("eventmodeling"); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for !p.Is("EOF") {
		t := p.Peek()
		switch {
		case t.Kind == "TITLE":
			p.Next()
			m.Title = langium.Title(t.Text, nil)
		case t.Kind == "ACC_TITLE" || t.Kind == "ACC_DESCR":
			p.Next()
		case p.Is("tf") || p.Is("timeframe") || p.Is("rf") || p.Is("resetframe"):
			f, err := p.frame()
			if err != nil {
				return nil, err
			}
			if seen[f.Name] {
				return nil, fmt.Errorf("eventmodeling: line %d: duplicate frame ID %q", f.Line, f.Name)
			}
			seen[f.Name] = true
			if len(m.Frames) == maxFrames {
				return nil, fmt.Errorf("eventmodeling: more than %d frames", maxFrames)
			}
			m.Frames = append(m.Frames, f)
		case p.Is("entity"):
			p.Next()
			if _, err := p.qualifiedName(); err != nil {
				return nil, err
			}
		case p.Is("data"):
			p.Next()
			name, err := p.Expect("EM_ID")
			if err != nil {
				return nil, err
			}
			block, err := p.block()
			if err != nil {
				return nil, err
			}
			if _, ok := m.Data[name.Text]; !ok {
				m.Data[name.Text] = block
			}
		case p.Is("note"):
			p.Next()
			if _, err := p.Expect("EM_FID"); err != nil {
				return nil, err
			}
			if _, err := p.block(); err != nil {
				return nil, err
			}
		case p.Is("gwt"):
			if err := p.gwt(); err != nil {
				return nil, err
			}
		default:
			return nil, p.Unexpected("a frame, entity, data, note or gwt")
		}
	}
	return m, nil
}

// frame reads EmTimeFrame or EmResetFrame.
func (p *parser) frame() (Frame, error) {
	kw := p.Next()
	f := Frame{Reset: kw.Text == "rf" || kw.Text == "resetframe", Line: kw.Line}
	name, err := p.Expect("EM_FID")
	if err != nil {
		return f, err
	}
	f.Name = name.Text
	if f.Type, err = p.entityType(); err != nil {
		return f, err
	}
	if f.Entity, err = p.qualifiedName(); err != nil {
		return f, err
	}
	for p.Accept("->>") {
		src, err := p.Expect("EM_FID")
		if err != nil {
			return f, err
		}
		f.Sources = append(f.Sources, src.Text)
	}
	if p.Accept("[[") {
		ref, err := p.Expect("EM_ID")
		if err != nil {
			return f, err
		}
		if _, err := p.Expect("]]"); err != nil {
			return f, err
		}
		f.DataRef, f.HasDataRef = ref.Text, true
	}
	if p.Is("`") || p.Is("EM_DATA_INLINE") {
		if err := p.dataType(); err != nil {
			return f, err
		}
		v, err := p.Expect("EM_DATA_INLINE")
		if err != nil {
			return f, err
		}
		f.Inline, f.HasInline = v.Text, true
	}
	return f, nil
}

func (p *parser) entityType() (string, error) {
	for _, k := range entityTypes {
		if p.Is(k) {
			return p.Next().Text, nil
		}
	}
	return "", p.Unexpected("an entity type (" + strings.Join(entityTypes, ", ") + ")")
}

// dataType reads an optional `type`.
func (p *parser) dataType() error {
	if !p.Accept("`") {
		return nil
	}
	ok := false
	for _, k := range dataTypes {
		ok = ok || p.Accept(k)
	}
	if !ok {
		return p.Unexpected("a data type (" + strings.Join(dataTypes, ", ") + ")")
	}
	_, err := p.Expect("`")
	return err
}

// block reads EmDataBlock.
func (p *parser) block() (string, error) {
	if err := p.dataType(); err != nil {
		return "", err
	}
	t, err := p.Expect("EM_DATA_BLOCK")
	return t.Text, err
}

// qualifiedName reads EM_ID ("." EM_ID)*: Langium joins the tokens.
func (p *parser) qualifiedName() (string, error) {
	t, err := p.Expect("EM_ID")
	if err != nil {
		return "", err
	}
	name := t.Text
	for p.Accept(".") {
		t, err := p.Expect("EM_ID")
		if err != nil {
			return "", err
		}
		name += "." + t.Text
	}
	return name, nil
}

// gwt reads a given/when/then block: "gwt" frame "given" stmt+ ("when"
// stmt+)? "then" stmt+, a statement being a type and a name.
func (p *parser) gwt() error {
	p.Next()
	if _, err := p.Expect("EM_FID"); err != nil {
		return err
	}
	stmts := func(kw string, optional bool) error {
		if !p.Accept(kw) {
			if optional {
				return nil
			}
			return p.Unexpected(fmt.Sprintf("%q", kw))
		}
		for n := 0; ; n++ {
			isType := false
			for _, k := range entityTypes {
				isType = isType || p.Is(k)
			}
			if !isType && n > 0 {
				return nil
			}
			if _, err := p.entityType(); err != nil {
				return err
			}
			if _, err := p.Expect("EM_ID"); err != nil {
				return err
			}
		}
	}
	if err := stmts("given", false); err != nil {
		return err
	}
	if err := stmts("when", true); err != nil {
		return err
	}
	return stmts("then", false)
}
