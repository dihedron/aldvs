package pdf

import (
	"strings"

	"github.com/dihedron/galley/pkg/svgreader"
	"github.com/dihedron/galley/pkg/typeset/frontend"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// The fonts have no ballot box, so a checkbox is drawn: a rounded square, with
// a tick in it when the item is checked.
const (
	boxOpen    = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 10 10"><rect x="0.75" y="0.75" width="8.5" height="8.5" rx="1.2" fill="none" stroke="#333333" stroke-width="1"/></svg>`
	boxChecked = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 10 10"><rect x="0.75" y="0.75" width="8.5" height="8.5" rx="1.2" fill="none" stroke="#333333" stroke-width="1"/><path d="M2.5 5.3 L4.3 7.1 L7.6 2.9" fill="none" stroke="#2156a5" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"/></svg>`
)

// checkbox is the marker of a task list item. If the drawing fails, the
// marker is the text [x] or [ ].
func (b *builder) checkbox(checked bool) []any {
	fallback := map[bool]string{true: "[x]", false: "[ ]"}[checked]
	src := boxOpen
	if checked {
		src = boxChecked
	}
	svg, err := svgreader.Parse(strings.NewReader(src))
	if err != nil {
		return []any{fallback}
	}
	side := b.th.Base.Size.SP * 8 / 10
	tr := frontend.NewSVGTextRenderer(b.f)
	rule := b.f.Doc.CreateSVGNodeFromDocument(svg, side, side, tr)
	if rule == nil {
		return []any{fallback}
	}
	rule.Height, rule.Depth = 0, side
	box := node.Hpack(rule)
	box.Shift, box.Height, box.Depth = side, side, 0
	return []any{box}
}
