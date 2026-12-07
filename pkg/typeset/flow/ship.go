package flow

import (
	"errors"

	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/document"
	"github.com/dihedron/galley/pkg/typeset/node"
)

// Template describes the pages that Ship makes. Distances are from the top
// left corner of the page.
type Template struct {
	// Left and Top are the origin of the text area.
	Left, Top bag.ScaledPoint
	// Head and Foot make the running head and foot of a page (nil for none)
	// from its number; HeadTop and FootTop are where their tops go.
	Head, Foot       func(page int) *node.VList
	HeadTop, FootTop bag.ScaledPoint
	// Height and NoteSeparator are the area's height and the separator of
	// Layout: the footnotes of a page end at the foot of the area.
	Height        bag.ScaledPoint
	NoteSeparator *node.VList
}

// Ship makes the pages of the placements in doc, one per page number, and
// ships them out. The caller finishes the document.
func Ship(doc *document.PDFDocument, ps []Placement, t Template) error {
	if doc == nil {
		return errors.New("flow: no document")
	}
	pages := 0
	for _, p := range ps {
		pages = max(pages, p.Page)
	}
	byPage := make([][]Placement, pages+1)
	for _, p := range ps {
		byPage[p.Page] = append(byPage[p.Page], p)
	}
	for n := 1; n <= pages; n++ {
		page := doc.NewPage()
		var notes []Placement
		for _, p := range byPage[n] {
			if p.Note {
				notes = append(notes, p)
				continue
			}
			page.OutputAt(t.Left, page.Height-t.Top-p.Y, p.Content)
		}
		if len(notes) > 0 {
			y := t.Height
			for _, p := range notes {
				y -= extent(p.Content)
			}
			if t.NoteSeparator != nil {
				y -= extent(t.NoteSeparator)
				page.OutputAt(t.Left, page.Height-t.Top-y, t.NoteSeparator.Copy().(*node.VList))
				y += extent(t.NoteSeparator)
			}
			for _, p := range notes {
				page.OutputAt(t.Left, page.Height-t.Top-y, p.Content)
				y += extent(p.Content)
			}
		}
		if t.Head != nil {
			if vl := t.Head(n); vl != nil {
				page.OutputAt(t.Left, page.Height-t.HeadTop, vl)
			}
		}
		if t.Foot != nil {
			if vl := t.Foot(n); vl != nil {
				page.OutputAt(t.Left, page.Height-t.FootTop, vl)
			}
		}
		page.Shipout()
	}
	return nil
}
