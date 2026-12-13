package common

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/locale"
)

// BlockMeta returns the BlockMeta of any AST block node, or nil for unknown
// implementations.
func BlockMeta(b ast.Block) *ast.BlockMeta {
	switch b := b.(type) {
	case *ast.Section:
		return &b.BlockMeta
	case *ast.Paragraph:
		return &b.BlockMeta
	case *ast.BlockNode:
		return &b.BlockMeta
	case *ast.List:
		return &b.BlockMeta
	case *ast.Break:
		return &b.BlockMeta
	case *ast.Macro:
		return &b.BlockMeta
	case *ast.Table:
		return &b.BlockMeta
	}
	return nil
}

// Label resolves a renderer label by its pkg/locale key: the corresponding
// document attribute if set and non-blank, else the request label override,
// else the built-in English default.
func Label(key string, attrs, reqLabels map[string]string) string {
	if attr, ok := locale.AttributeOf(key); ok {
		if v := strings.TrimSpace(attrs[attr]); v != "" {
			return v
		}
	}
	if v := reqLabels[key]; v != "" {
		return v
	}
	en, _ := locale.English(key)
	return en
}

// IsLabelUnset reports whether the document explicitly unset the attribute
// backing a locale label key.
func IsLabelUnset(key string, unset map[string]bool) bool {
	attr, ok := locale.AttributeOf(key)
	return ok && unset[attr]
}

// FormatCaption builds plain-text caption text such as "Figure 3. title",
// incrementing n only when unset is false.
func FormatCaption(label string, unset bool, n *int, title ast.Inlines) string {
	text := ast.PlainText(title)
	if unset {
		return text
	}
	*n++
	return label + " " + strconv.Itoa(*n) + ". " + text
}

// HeadingText returns a section's plain-text title prefixed with its assigned
// section number when present.
func HeadingText(s *ast.Section, secNum map[*ast.Section]string) string {
	title := strings.TrimSpace(ast.PlainText(s.Title))
	if n := secNum[s]; n != "" {
		return strings.TrimSpace(n) + " " + title
	}
	return title
}
