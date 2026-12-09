package docx

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
)

// maxHighlightBytes is the largest source that is highlighted; a longer one is
// left plain, as in the PDF: the time of the lexers follows the input.
const maxHighlightBytes = 256 << 10

// piece is a stretch of a line of code, with the look the style gives it.
type piece struct {
	text         string
	colour       string
	bold, italic bool
}

// codeLines splits source text into lines of pieces. Without a language the
// language chroma does not know, the highlighter off, or too much text, a line
// is one piece.
func (d *doc) codeLines(text, lang string, sp ast.Span) [][]piece {
	plain := func() [][]piece {
		var out [][]piece
		for _, l := range strings.Split(text, "\n") {
			out = append(out, []piece{{text: l}})
		}
		return out
	}
	if lang == "" || d.attrs["source-highlighter"] == "none" || len(text) > maxHighlightBytes {
		return plain()
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		d.note(render.SeverityInfo, "docx.unsupported", sp, "source language %s is not known: the code is set plain", lang)
		return plain()
	}
	style := styles.Get(d.look.highlight)
	it, err := chroma.Coalesce(lexer).Tokenise(nil, text)
	if err != nil {
		return plain()
	}
	lines := [][]piece{nil}
	for _, tok := range it.Tokens() {
		e := style.Get(tok.Type)
		p := piece{bold: e.Bold == chroma.Yes, italic: e.Italic == chroma.Yes}
		if e.Colour.IsSet() {
			p.colour = strings.ToUpper(strings.TrimPrefix(e.Colour.String(), "#"))
		}
		for i, part := range strings.Split(tok.Value, "\n") {
			if i > 0 {
				lines = append(lines, nil)
			}
			if part != "" {
				q := p
				q.text = part
				lines[len(lines)-1] = append(lines[len(lines)-1], q)
			}
		}
	}
	return lines
}

// pieceRuns writes a line of code as runs; a tab is a tab.
func pieceRuns(line []piece) string {
	var b strings.Builder
	for _, p := range line {
		var props string
		if p.bold {
			props += `<w:b/><w:bCs/>`
		}
		if p.italic {
			props += `<w:i/><w:iCs/>`
		}
		if p.colour != "" {
			props += `<w:color w:val="` + p.colour + `"/>`
		}
		for i, part := range strings.Split(strings.TrimRight(p.text, "\r"), "\t") {
			if i > 0 {
				b.WriteString(run(props, `<w:tab/>`))
			}
			if part != "" {
				b.WriteString(run(props, t(part)))
			}
		}
	}
	return b.String()
}
