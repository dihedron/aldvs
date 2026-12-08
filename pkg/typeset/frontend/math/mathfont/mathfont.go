// Package mathfont holds the font the PDF renderer sets mathematics in: Latin
// Modern Math, the OpenType font with a MATH table that the TeX distributions
// ship, by B. Jackowski, J. M. Nowacki and P. Strzelczyk (GUST e-foundry),
// under the GUST Font License (GUST-FONT-LICENSE.txt). The file is the one of
// the CTAN package lm-math, unmodified; its SHA-256 is in SHA256SUMS.
package mathfont

import (
	_ "embed"
)

// Name is the family name of the font.
const Name = "Latin Modern Math"

// FileName is the name of the font file, for a face that needs one.
const FileName = "latinmodern-math.otf"

//go:embed latinmodern-math.otf
var data []byte

//go:embed GUST-FONT-LICENSE.txt
var license string

// Data returns the font file. The slice is shared: do not change it.
func Data() []byte { return data }

// License returns the text of the GUST Font License.
func License() string { return license }
