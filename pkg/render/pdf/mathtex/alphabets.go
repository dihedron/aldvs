package mathtex

type latinAlphabet struct{ upper, lower, digit rune }

var latinBases = map[string]latinAlphabet{
	"bold":                   {0x1D400, 0x1D41A, 0x1D7CE},
	"italic":                 {0x1D434, 0x1D44E, 0},
	"bold-italic":            {0x1D468, 0x1D482, 0x1D7CE},
	"script":                 {0x1D49C, 0x1D4B6, 0},
	"bold-script":            {0x1D4D0, 0x1D4EA, 0x1D7CE},
	"fraktur":                {0x1D504, 0x1D51E, 0},
	"double-struck":          {0x1D538, 0x1D552, 0x1D7D8},
	"bold-fraktur":           {0x1D56C, 0x1D586, 0x1D7CE},
	"sans-serif":             {0x1D5A0, 0x1D5BA, 0x1D7E2},
	"bold-sans-serif":        {0x1D5D4, 0x1D5EE, 0x1D7EC},
	"sans-serif-italic":      {0x1D608, 0x1D622, 0x1D7E2},
	"sans-serif-bold-italic": {0x1D63C, 0x1D656, 0x1D7EC},
	"monospace":              {0x1D670, 0x1D68A, 0x1D7F6},
}

var latinHoles = map[string]map[rune]rune{
	"italic":        {'h': 0x210E},
	"script":        {'B': 0x212C, 'E': 0x2130, 'F': 0x2131, 'H': 0x210B, 'I': 0x2110, 'L': 0x2112, 'M': 0x2133, 'R': 0x211B, 'e': 0x212F, 'g': 0x210A, 'o': 0x2134},
	"fraktur":       {'C': 0x212D, 'H': 0x210C, 'I': 0x2111, 'R': 0x211C, 'Z': 0x2128},
	"double-struck": {'C': 0x2102, 'H': 0x210D, 'N': 0x2115, 'P': 0x2119, 'Q': 0x211A, 'R': 0x211D, 'Z': 0x2124},
}

var greekBases = map[string]rune{
	"bold": 0x1D6A8, "italic": 0x1D6E2, "bold-italic": 0x1D71C,
	"bold-sans-serif": 0x1D756, "sans-serif-bold-italic": 0x1D790,
}

var greekExtra = map[rune]rune{
	0x2202: 51, 0x3F5: 52, 0x3D1: 53, 0x3F0: 54, 0x3D5: 55, 0x3F1: 56, 0x3D6: 57,
}

// styled gives the character of the Mathematical Alphanumeric Symbols block
// (U+1D400...) for a letter or digit in a math alphabet, with the letters
// that Unicode had already encoded elsewhere (ℎ, ℬ, ℭ, ℂ...). Others are
// left as they are.
func styled(r rune, variant string) rune {
	b, ok := latinBases[variant]
	if !ok {
		return r
	}
	if h, ok := latinHoles[variant][r]; ok {
		return h
	}
	switch {
	case r >= 'A' && r <= 'Z':
		return b.upper + r - 'A'
	case r >= 'a' && r <= 'z':
		return b.lower + r - 'a'
	case r >= '0' && r <= '9':
		if b.digit == 0 {
			return r
		}
		return b.digit + r - '0'
	}
	return greek(r, variant)
}

// greek gives the styled Greek letter: bold, italic, bold italic and the
// bold sans-serif forms; the order of the block is that of Unicode's Greek
// capitals (with ϴ after Ρ and ∇ at the end), then the small letters (with
// ∂ ϵ ϑ ϰ ϕ ϱ ϖ at the end).
func greek(r rune, variant string) rune {
	base, ok := greekBases[variant]
	if !ok {
		return r
	}
	var i rune
	switch {
	case r >= 0x391 && r <= 0x3A9 && r != 0x3A2:
		i = r - 0x391
	case r == 0x3F4: // ϴ
		i = 17
	case r == 0x2207: // ∇
		i = 25
	case r >= 0x3B1 && r <= 0x3C9:
		i = 26 + r - 0x3B1
	default:
		e, ok := greekExtra[r]
		if !ok {
			return r
		}
		i = e
	}
	return base + i
}
