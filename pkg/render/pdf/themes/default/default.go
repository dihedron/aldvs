// Package defaulttheme is the default theme of the PDF renderer, in the
// layout of a theme pack: theme.yaml here, and the fonts it names in the
// fonts directory (a package of its own, which embeds them).
package defaulttheme

import _ "embed"

// YAML is the manifest of the default theme.
//
//go:embed theme.yaml
var YAML []byte
