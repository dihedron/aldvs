package mathml

// applyVariant maps a rune through the MathML mathvariant attribute to its
// stylistic Unicode equivalent. The Unicode Mathematical Alphanumeric Symbols
// block (U+1D400–U+1D7FF) carries pre-styled letters; rather than relying on
// fonts to honour OpenType variant tags, we just pick the right codepoint
// up front and let the engine work on plain glyphs.
//
// It covers italic, normal and the alphabets of the block: bold,
// bold-italic, double-struck, fraktur, script, sans-serif and monospace.
// Only ASCII letters and digits are mapped.
//
// Runes outside the ASCII letter range (digits, Greek, symbols, …) are
// returned unchanged. Specifically: variables remain in U+1D44E ff for
// italic; Greek letters are not yet remapped to the Mathematical Greek block.
func applyVariant(r rune, variant string) rune {
	switch variant {
	case "italic":
		return mathItalic(r)
	case "normal", "", "upright":
		return r
	}
	if f, ok := alphabets[variant]; ok {
		return f.apply(r)
	}
	// unknown variant: leave the rune as-is so the user at least gets the
	// upright glyph instead of a missing one
	return r
}

// alphabet is a block of the Mathematical Alphanumeric Symbols: where the
// capitals, the small letters and the digits start (0 for none), and the
// letters that Unicode put in the Letterlike Symbols block instead.
type alphabet struct {
	upper, lower, digit rune
	holes               map[rune]rune
}

func (a alphabet) apply(r rune) rune {
	if h, ok := a.holes[r]; ok {
		return h
	}
	switch {
	case r >= 'A' && r <= 'Z' && a.upper != 0:
		return a.upper + r - 'A'
	case r >= 'a' && r <= 'z' && a.lower != 0:
		return a.lower + r - 'a'
	case r >= '0' && r <= '9' && a.digit != 0:
		return a.digit + r - '0'
	}
	return r
}

var alphabets = map[string]alphabet{
	"bold":          {0x1D400, 0x1D41A, 0x1D7CE, nil},
	"bold-italic":   {0x1D468, 0x1D482, 0, nil},
	"sans-serif":    {0x1D5A0, 0x1D5BA, 0x1D7E2, nil},
	"monospace":     {0x1D670, 0x1D68A, 0x1D7F6, nil},
	"double-struck": {0x1D538, 0x1D552, 0x1D7D8, map[rune]rune{'C': 0x2102, 'H': 0x210D, 'N': 0x2115, 'P': 0x2119, 'Q': 0x211A, 'R': 0x211D, 'Z': 0x2124}},
	"script":        {0x1D49C, 0x1D4B6, 0, map[rune]rune{'B': 0x212C, 'E': 0x2130, 'F': 0x2131, 'H': 0x210B, 'I': 0x2110, 'L': 0x2112, 'M': 0x2133, 'R': 0x211B, 'e': 0x212F, 'g': 0x210A, 'o': 0x2134}},
	"fraktur":       {0x1D504, 0x1D51E, 0, map[rune]rune{'C': 0x212D, 'H': 0x210C, 'I': 0x2111, 'R': 0x211C, 'Z': 0x2128}},
}

// mathItalic maps an ASCII letter to its Mathematical Italic codepoint
// (U+1D434 ff for uppercase, U+1D44E ff for lowercase). Non-letters pass
// through unchanged.
//
// Special case: U+1D455 (italic lowercase h) is reserved by Unicode because
// the slot conflicts with the Planck constant ℎ (U+210E). Anyone rendering
// a math italic h must use U+210E instead — we map h → U+210E here so the
// font lookup succeeds.
func mathItalic(r rune) rune {
	switch {
	case r == 'h':
		return 0x210E
	case r >= 'a' && r <= 'z':
		return 0x1D44E + (r - 'a')
	case r >= 'A' && r <= 'Z':
		return 0x1D434 + (r - 'A')
	}
	return r
}
