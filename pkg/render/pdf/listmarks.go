package pdf

import (
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"

	"github.com/dihedron/aldvs/pkg/render/common"
)

// bullets are the markers of an unordered list by depth.
var bullets = []string{"•", "◦", "▪"}

// pdfListNumbering is the ListNumbering value of the structure tree for a
// numbering style; Greek has none of its own.
func pdfListNumbering(style string) string {
	switch style {
	case "arabic", "decimal":
		return "Decimal"
	case "loweralpha":
		return "LowerAlpha"
	case "upperalpha":
		return "UpperAlpha"
	case "lowerroman":
		return "LowerRoman"
	case "upperroman":
		return "UpperRoman"
	}
	return "Ordered"
}

// bullet is the marker of an item of an unordered list.
func bullet(l *ast.List) string {
	switch strings.ToLower(l.Style) {
	case "disc":
		return bullets[0]
	case "circle":
		return bullets[1]
	case "square":
		return bullets[2]
	case "no-bullet", "none":
		return ""
	}
	return bullets[min(common.ListLevel(l), len(bullets))-1]
}
