// Package patterns embeds the hyphenation patterns that the PDF renderer
// ships: the sets of the TeX hyph-utf8 collection whose licence lets a
// program carry them (MIT, BSD or a permissive notice). The other sets stay
// in this directory for a program that can meet their terms; see README.md.
package patterns

import "embed"

// FS has <tag>.txt and LICENSE-<tag>.md for each embedded set.
//
//go:embed en.txt en-gb.txt en-us.txt de.txt fr.txt es.txt it.txt pt.txt nl.txt pl.txt LICENSE-en.md LICENSE-en-gb.md LICENSE-en-us.md LICENSE-de.md LICENSE-fr.md LICENSE-es.md LICENSE-it.md LICENSE-pt.md LICENSE-nl.md LICENSE-pl.md
var FS embed.FS
