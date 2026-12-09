package html

import _ "embed"

// defaultCSS is the default stylesheet: the class names of Asciidoctor, in CSS
// of our own (logical properties, a dark scheme, print rules, system fonts).
//
//go:embed default.css
var defaultCSS string
