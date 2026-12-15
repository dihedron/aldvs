package pdf

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/locale"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

// label returns a word the renderer adds to the document, by its key in
// pkg/locale: the attribute of the document if it sets one (note-caption,
// toc-title), else the label the request carries, else English. It reports
// once if the font the label is set in cannot draw it.
func (b *builder) label(key, fontKey string) string {
	text := b.labelText(key)
	b.checkGlyphs(key, text, fontKey)
	return text
}

// numbered counts a figure, table or example and returns "Figure 3. ". A
// document that unsets the attribute of the label (:figure-caption!:) has
// no label and no number, as in Asciidoctor.
func (b *builder) numbered(key string, n *int) string {
	if b.isUnset(key) {
		return ""
	}
	*n++
	num := strconv.Itoa(*n)
	if c := b.th.Caption; c.Numbering == "chapter" && b.chapter > 0 {
		num = strconv.Itoa(b.chapter) + c.Separator + num
	}
	return b.label(key, b.th.Base.Font) + " " + num + ". "
}

// isUnset tells whether the document unsets the attribute of a label.
func (b *builder) isUnset(key string) bool {
	attr, ok := locale.AttributeOf(key)
	return ok && slices.Contains(b.unset, attr)
}

// appendixLabel is the word before the letter of an appendix; empty when the
// document unsets appendix-caption.
func (b *builder) appendixLabel(fontKey string) string {
	if b.isUnset("caption.appendix") {
		return ""
	}
	return b.label("caption.appendix", fontKey)
}

func (b *builder) labelText(key string) string {
	if attr, ok := locale.AttributeOf(key); ok {
		if v := strings.TrimSpace(b.attrs[attr]); v != "" {
			return v
		}
	}
	if v := b.labels[key]; v != "" {
		return v
	}
	en, _ := locale.English(key)
	return en
}

// checkGlyphs warns, once for each key, about the characters of a label that
// the font has no glyph for: they would show as empty boxes.
func (b *builder) checkGlyphs(key, text, fontKey string) {
	if b.warned["glyph:"+key] {
		return
	}
	f := b.otFont(fontKey)
	if f == nil {
		return
	}
	for _, r := range text {
		if r > ' ' && !f.HasGlyph(ot.Codepoint(r)) && !b.fallbackHas(r) {
			b.warned["glyph:"+key] = true
			b.report(render.SeverityWarning, "pdf.glyph", ast.Span{},
				"the label %s, %q, has a character (%q, U+%04X) that the font %s has no glyph for: set the font of the theme to one that has it", key, text, r, r, fontKey)
			return
		}
	}
}

// fallbackHas tells whether the fallback font of the theme draws a character.
func (b *builder) fallbackHas(r rune) bool {
	f := b.otFont(fontFallback)
	return f != nil && f.HasGlyph(ot.Codepoint(r))
}

// otFont parses the regular file of a font of the theme, once.
func (b *builder) otFont(fontKey string) *ot.Font {
	if f, ok := b.otFonts[fontKey]; ok {
		return f
	}
	if b.otFonts == nil {
		b.otFonts = map[string]*ot.Font{}
	}
	var f *ot.Font
	if data := b.fontData[fontKey]; data != nil {
		f, _ = ot.ParseFont(data, 0)
	}
	b.otFonts[fontKey] = f
	return f
}

// transform sets the case of a label as the theme says.
func transform(s, how, tag string) string {
	var c unicode.SpecialCase
	if lang, _, _ := strings.Cut(strings.ToLower(tag), "-"); lang == "tr" || lang == "az" {
		c = unicode.TurkishCase // i is İ and I is ı
	}
	switch how {
	case "uppercase":
		return strings.ToUpperSpecial(c, s)
	case "lowercase":
		return strings.ToLowerSpecial(c, s)
	}
	return s
}

// labelTag is the language the case of a label follows: the one of the labels,
// else the one of the document.
func (b *builder) labelTag() string {
	if b.labelLang != "" {
		return b.labelLang
	}
	return b.attrs["lang"]
}

// admonitionKinds are the kinds an admonition label is looked up for.
var admonitionKinds = []string{"note", "tip", "important", "warning", "caution"}
