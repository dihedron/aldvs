// Package ucd holds the Unicode properties the line, grapheme and word
// segmenter reads (UAX #14, #29), from go-text/typesetting's unicodedata.
package ucd

// GeneralCategory is an enum storing the Unicode General Category of a rune.
type GeneralCategory uint8

// LookupGeneralCategory returns the unicode general categorie of the rune,
// or [Unassigned] if not found.
func LookupGeneralCategory(r rune) GeneralCategory { return GeneralCategory(gcLookup(r)) }

// IsMark returns true for Spacing_Mark, Enclosing_Mark, Nonspacing_Mark
func (gc GeneralCategory) IsMark() bool {
	return gc == Mc || gc == Me || gc == Mn
}

// IsLetter returns true for Lowercase_Letter, Modifier_Letter, Other_Letter, Titlecase_Letter, Uppercase_Letter
func (gc GeneralCategory) IsLetter() bool {
	return gc == Ll || gc == Lm || gc == Lo || gc == Lt || gc == Lu
}

// LineBreak is a flag storing the Unicode Line Break Property.
//
// See https://unicode.org/reports/tr14/#Properties
type LineBreak uint64

// LookupLineBreak returns the break class for the rune,
// or 0 (the XX, Unknown class)
func LookupLineBreak(ch rune) LineBreak {
	i := lbLookup(ch)
	if i == 0 {
		return 0
	}
	return 1 << (i - 1)
}

// GraphemeBreak is a flag storing the Unicode Grapheme Cluster Break Property.
//
// See https://unicode.org/reports/tr29/#Grapheme_Cluster_Break_Property_Values
type GraphemeBreak uint16

// LookupGraphemeBreak returns the grapheme break property for the rune, or 0.
func LookupGraphemeBreak(ch rune) GraphemeBreak {
	i := gbLookup(ch)
	if i == 0 {
		return 0
	}
	return 1 << (i - 1)
}

// WordBreak is a flag storing the Unicode Word Break Property.
//
// See https://unicode.org/reports/tr29/#Table_Word_Break_Property_Values
type WordBreak uint16

// LookupWordBreak returns the word break property for the rune, or 0.
func LookupWordBreak(ch rune) WordBreak {
	i := wbLookup(ch)
	if i == 0 {
		return 0
	}
	return 1 << (i - 1)
}

// IsWord returns true for all the runes we may found in a word,
// that is either a Number (Nd, Nl, No) or a rune with the Alphabetic property
func IsWord(ch rune) bool { return wordLookup(ch) == 1 }

// IndicConjunctBreak is a flag storing the Indic_Conjunct_Break property used for UAX29, rule GB9c.
type IndicConjunctBreak uint8

// LookupIndicConjunctBreak return the value of the Indic_Conjunct_Break,
// or zero.
func LookupIndicConjunctBreak(r rune) IndicConjunctBreak {
	i := indicCBLookup(r)
	if i == 0 {
		return 0
	}
	return 1 << (i - 1)
}

func IsExtendedPictographic(ch rune) bool { return emojiLookup(ch) == 1 }

// IsLargeEastAsian matches runes with East_Asian_Width property of
// F, W or H, and is used for UAX14, rule LB30.
func IsLargeEastAsian(ch rune) bool { return eastAsianWidthLookup(ch) == 1 }
