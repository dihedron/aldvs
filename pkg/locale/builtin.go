package locale

import "embed"

// builtinFS holds the language files built into the program. They are made
// from the locale files of Asciidoctor by pkg/locale/gen.
//
//go:embed builtin/*.yaml
var builtinFS embed.FS
