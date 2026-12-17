package text

import (
	"math"
	"unicode"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

// Style is how a piece of text is set.
type Style struct {
	// Family is a CSS font-family list.
	Family string
	Size   float64
	// Weight is a CSS weight: 400 normal, 700 bold.
	Weight int
	Italic bool
}

// weight is the style's weight, normal when unset.
func (st Style) weight() float64 {
	if st.Weight == 0 {
		return 400
	}
	return float64(st.Weight)
}

// Width is a single line's advance width in px, rounded up to 1/64 px as a
// browser's layout does.
func (fs *Fonts) Width(s string, st Style) float64 {
	if s == "" {
		return 0
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	k := widthKey{s, st}
	if w, ok := fs.widths[k]; ok {
		return w
	}
	w := 0.0
	fs.runs(s, st, func(rw float64, _ *ot.Buffer, _ *face) { w += rw })
	w = math.Ceil(w*64-1e-6) / 64
	fs.widths[k] = w
	return w
}

// Extents is the ascent and descent, in px, of the style's first available
// family (CSS's primary font), each rounded to whole px as browsers do. Zero
// when no family is registered.
func (fs *Fonts) Extents(st Style) (ascent, descent float64) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fams := fs.resolve(st.Family)
	if len(fams) == 0 {
		return 0, 0
	}
	fc := fs.faceFor(fams[0].pick(st.weight(), st.Italic), st.weight())
	return math.Round(fc.ascent * st.Size), math.Round(fc.descent * st.Size)
}

// Ink is the horizontal extent of a single line's glyph outlines, in px from
// the line's start, together with its advance: SVG's getBBox in Chrome spans
// both (a final r or f overhangs its advance).
func (fs *Fonts) Ink(s string, st Style) (left, right float64) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	k := widthKey{s, st}
	if v, ok := fs.inks[k]; ok {
		return v[0], v[1]
	}
	defer func() { fs.inks[k] = [2]float64{left, right} }()
	pen := 0.0
	fs.runs(s, st, func(rw float64, buf *ot.Buffer, fc *face) {
		if buf != nil {
			scale := st.Size / fc.upem
			x := pen
			for i, g := range buf.Info {
				if b, ok := fc.shaper.Face().GlyphExtents(ot.GlyphID(g.GlyphID)); ok {
					// Skia's glyph bounds: whole pixels about the glyph's origin.
					left = math.Min(left, x+math.Floor(float64(b.XMin)*scale))
					right = math.Max(right, x+math.Ceil(float64(b.XMax)*scale))
				}
				x += float64(buf.Pos[i].XAdvance) * scale
			}
		}
		pen += rw
	})
	return left, math.Max(right, math.Ceil(pen*64-1e-6)/64) // the advance as Width rounds it
}

// runs calls fn with the width of each stretch of s set in one face, and
// the shaped glyphs and their face (nil for a stretch no face has). A
// character no family has is given an em (wide characters) or half an em: a
// guess, for when the caller registered no font for it.
func (fs *Fonts) runs(s string, st Style, fn func(w float64, buf *ot.Buffer, fc *face)) {
	fams := fs.resolve(st.Family)
	rs := []rune(s)
	wt := st.weight()
	files := make([]*file, len(fams))
	for i, f := range fams {
		files[i] = f.pick(wt, st.Italic)
	}
	which := func(r rune) int {
		for i, f := range files {
			if _, ok := f.face.Cmap().Lookup(ot.Codepoint(r)); ok {
				return i
			}
		}
		return -1
	}
	start, cur := 0, -2
	flush := func(end int) {
		if end <= start {
			return
		}
		if cur < 0 {
			w := 0.0
			for _, r := range rs[start:end] {
				if unicode.Is(unicode.Han, r) || wide(r) {
					w += st.Size
				} else {
					w += st.Size / 2
				}
			}
			fn(w, nil, nil)
			return
		}
		fc := fs.faceFor(files[cur], wt)
		// Shaped in font units, then scaled: exact advances.
		buf := ot.NewBuffer()
		cps := make([]ot.Codepoint, end-start)
		for i, r := range rs[start:end] {
			cps[i] = ot.Codepoint(r)
		}
		buf.AddCodepoints(cps)
		buf.SetDirection(ot.DirectionLTR)
		buf.GuessSegmentProperties()
		fc.shaper.Shape(buf, nil)
		adv := 0
		for _, p := range buf.Pos {
			adv += int(p.XAdvance)
		}
		fn(float64(adv)*st.Size/fc.upem, buf, fc)
	}
	for i, r := range rs {
		w := cur
		// Marks stay with their base; anything else takes the first face that
		// has it, as CSS font matching does character by character.
		if !(cur >= 0 && unicode.Is(unicode.Mn, r)) {
			w = which(r)
		}
		if i == 0 {
			cur = w
			continue
		}
		if w != cur {
			flush(i)
			start, cur = i, w
		}
	}
	flush(len(rs))
}

// wide reports East Asian wide and fullwidth characters, roughly: the CJK
// blocks, Hangul, fullwidth forms.
func wide(r rune) bool {
	return r >= 0x1100 && r <= 0x115F || r >= 0x2E80 && r <= 0xA4CF || r >= 0xAC00 && r <= 0xD7A3 ||
		r >= 0xF900 && r <= 0xFAFF || r >= 0xFE30 && r <= 0xFE4F || r >= 0xFF00 && r <= 0xFF60 ||
		r >= 0xFFE0 && r <= 0xFFE6 || r >= 0x20000 && r <= 0x3FFFD
}

// XHeight is the x-height, in px, of the style's primary font (CSS's ex);
// half an em when no family is registered or the font has none.
func (fs *Fonts) XHeight(st Style) float64 {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fams := fs.resolve(st.Family)
	if len(fams) == 0 {
		return st.Size / 2
	}
	fc := fs.faceFor(fams[0].pick(st.weight(), st.Italic), st.weight())
	if fc.xHeight > 0 {
		return fc.xHeight * st.Size
	}
	return st.Size / 2
}
