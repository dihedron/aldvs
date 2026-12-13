package pdf

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
)

// maxHighlightBytes is the largest source that is highlighted; a longer one
// is set plain (rule P-10): the lexers are regular expressions and the time
// they take follows the input.
const maxHighlightBytes = common.MaxHighlightBytes

// highlight splits source text into the spans of its tokens, coloured by the
// style of the theme. ok is false when the text is left as it is: no language,
// a language chroma does not know, the highlighter off, or too much text.
func (b *builder) highlight(lang, text string, at render.Diagnostic) (items []any, ok bool) {
	if lang == "" || b.attrs["source-highlighter"] == "none" {
		return nil, false
	}
	toks, known, ok := common.SafeTokenise(lang, text, &b.highlightedBytes)
	if !known {
		b.unsupported("lang:"+lang, at.Span, "source language "+lang+" is not known: the code is set plain")
		return nil, false
	}
	if !ok {
		b.unsupported("highlight-limit", at.Span, common.HighlightLimitMessage)
		return nil, false
	}
	style := styles.Get(b.th.Code.Highlight)
	for _, tok := range toks {
		if tok.Value == "" {
			continue
		}
		e := style.Get(tok.Type)
		if !e.Colour.IsSet() && e.Bold != chroma.Yes {
			items = append(items, tok.Value)
			continue
		}
		t := frontend.NewText()
		if e.Colour.IsSet() {
			t.Settings[frontend.SettingColor] = strings.ToLower(e.Colour.String())
		}
		if e.Bold == chroma.Yes {
			t.Settings[frontend.SettingFontWeight] = frontend.FontWeight700
		}
		t.Items = []any{tok.Value}
		items = append(items, t)
	}
	return items, len(items) > 0
}

// styleNames lists the highlighting styles for the theme check.
func styleNames() string { return strings.Join(styles.Names(), ", ") }
