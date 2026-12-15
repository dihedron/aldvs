package pdf

import (
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/render/common"
	"github.com/dihedron/aldvs/pkg/typeset/flow"
)

// frontStyles are the styles of the level 1 sections that are front matter,
// not chapters.
var frontStyles = map[string]bool{"preface": true, "dedication": true, "abstract": true, "colophon": true}

// folios numbers the pages of a layout. Pages with no head or foot (covers,
// title page) have no number. The pages before the first chapter are front
// matter when the theme numbers them apart (pdf.page.numbering.front: roman
// or none); the first chapter then starts again at 1.
type folios struct {
	n     []int  // the number of each page, from 1
	sheet []int  // the pages counted from the first with a folio, front matter included: their parity says the side
	front []bool // the page is front matter
	style string // roman, none, or arabic: the number of the front matter
}

// folios counts the pages of ps.
func (b *builder) folios(ps []flow.Placement) folios {
	last, opener := 0, 0
	bare := map[int]bool{}
	chapter := map[string]bool{}
	for _, h := range b.outline {
		if h.chapter {
			chapter[h.id] = true
		}
	}
	for _, p := range ps {
		last = max(last, p.Page)
		tag, ok := p.Tag.(blockTag)
		if !ok {
			continue
		}
		if tag.bare {
			bare[p.Page] = true
		}
		if chapter[tag.section] && !p.Continued && !p.Repeated && (opener == 0 || p.Page < opener) {
			opener = p.Page
		}
	}
	f := folios{n: make([]int, last+1), sheet: make([]int, last+1), front: make([]bool, last+1), style: b.th.Page.Numbering.Front}
	apart := f.style != "arabic" && opener > 0
	for n := 1; n <= last; n++ {
		f.n[n], f.sheet[n] = f.n[n-1], f.sheet[n-1]
		if apart && n == opener {
			f.n[n] = 0
		}
		f.front[n] = apart && n < opener
		if !bare[n] {
			f.n[n]++
			f.sheet[n]++
		}
	}
	return f
}

// text is the number of a page as it is printed.
func (f folios) text(page int) string {
	page = min(page, len(f.n)-1)
	if page < 1 {
		return ""
	}
	if f.front[page] {
		switch f.style {
		case "none":
			return ""
		case "roman":
			return strings.TrimSuffix(common.Number("lowerroman", f.n[page]), ".")
		}
	}
	return strconv.Itoa(f.n[page])
}
