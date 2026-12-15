package flow

import (
	"errors"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/document"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// Template describes the pages that Ship makes. Distances are from the top
// left corner of the page.
type Template struct {
	// Left and Top are the origin of the text area.
	Left, Top bag.ScaledPoint
	// LeftOf, when set, gives the left edge of the text area of a page, from
	// its number (mirrored margins); Left and Right are then the margins of
	// the two sides, and their sum the width of the margins of every page.
	LeftOf func(page int) bag.ScaledPoint
	// Head and Foot make the running head and foot of a page (nil for none)
	// from its number; HeadTop and FootTop are where their tops go.
	Head, Foot       func(page int) *node.VList
	HeadTop, FootTop bag.ScaledPoint
	// Under makes what goes behind a page, from its number and size, drawn
	// first from the top left corner of the page (nil for nothing).
	Under func(page int, width, height bag.ScaledPoint) []*node.VList
	// Height and NoteSeparator are the area's height and the separator of
	// Layout: the footnotes of a page end at the foot of the area.
	Height        bag.ScaledPoint
	NoteSeparator *node.VList
	// Right and Bottom are the margins right of and below the text area. With
	// them a page whose area is not Layout's first one gets the size of its
	// area plus the margins, and its foot is kept the same distance from the
	// bottom edge. Left zero, every page has the size of the document.
	Right, Bottom bag.ScaledPoint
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
		left := t.Left
		if t.LeftOf != nil {
			left = t.LeftOf(n)
		}
		height, footTop := t.Height, t.FootTop
		if len(byPage[n]) > 0 && (t.Right != 0 || t.Bottom != 0) {
			a := byPage[n][0].Area
			page.Width, page.Height = a.Width+t.Left+t.Right, a.Height+t.Top+t.Bottom
			height = a.Height
			footTop += page.Height - doc.DefaultPageHeight
		}
		if t.Under != nil {
			for _, vl := range t.Under(n, page.Width, page.Height) {
				page.OutputAt(0, page.Height, vl)
			}
		}
		var notes []Placement
		for _, p := range byPage[n] {
			if p.Note {
				notes = append(notes, p)
				continue
			}
			if p.Bleed {
				page.OutputAt(0, page.Height, p.Content)
				continue
			}
			page.OutputAt(left, page.Height-t.Top-p.Y, p.Content)
		}
		if len(notes) > 0 {
			y := height
			for _, p := range notes {
				y -= extent(p.Content)
			}
			if t.NoteSeparator != nil {
				y -= extent(t.NoteSeparator)
				page.OutputAt(left, page.Height-t.Top-y, t.NoteSeparator.Copy().(*node.VList))
				y += extent(t.NoteSeparator)
			}
			for _, p := range notes {
				page.OutputAt(left, page.Height-t.Top-y, p.Content)
				y += extent(p.Content)
			}
		}
		if t.Head != nil {
			if vl := t.Head(n); vl != nil {
				page.OutputAt(left, page.Height-t.HeadTop, vl)
			}
		}
		if t.Foot != nil {
			if vl := t.Foot(n); vl != nil {
				page.OutputAt(left, page.Height-footTop, vl)
			}
		}
		page.Shipout()
	}
	return nil
}
