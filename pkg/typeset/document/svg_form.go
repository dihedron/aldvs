package document

import (
	"fmt"

	pdf "github.com/dihedron/aldvs/pkg/pdf"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// SVGForm makes the drawing of r, a rule that CreateSVGNodeWithOptions made
// (or one of the functions that call it), into a Form XObject that the PDF
// holds once, however often it is shown. It returns a function that gives a
// new rule of the size of r drawing the form: call it for each place, like
// each page, that shows the drawing, since a node is in one list only.
func (d *PDFDocument) SVGForm(r *node.Rule) func() *node.Rule {
	d.svgFormCounter++
	f := &svgForm{
		name:    pdf.Name(fmt.Sprintf("FmSVG%d", d.svgFormCounter)),
		content: r.Pre,
		// the drawing hangs from the rule's origin: the form space is the one
		// of the rule, so its shadings need no place on the page
		bbox:  [4]float64{0, -(r.Height + r.Depth).ToPT(), r.Width.ToPT(), r.Height.ToPT()},
		whole: true,
	}
	f.shadings, _ = r.Attributes["shadings"].([]pendingShading)
	f.gstates, _ = r.Attributes["extgstates"].([]pdf.ExtGState)
	f.forms, _ = r.Attributes["svgforms"].([]*svgForm)
	f.masks, _ = r.Attributes["svgmasks"].([]*svgMask)
	f.faces, _ = r.Attributes["usedFaces"].([]*pdf.Face)
	return func() *node.Rule {
		n := node.NewRule()
		n.Width, n.Height, n.Depth, n.Hide = r.Width, r.Height, r.Depth, true
		n.Pre = "q " + f.name.String() + " Do Q"
		n.Attributes = node.H{"svgforms": []*svgForm{f}}
		if len(f.faces) > 0 { // the page knows the fonts too, so that they are written
			n.Attributes["usedFaces"] = f.faces
		}
		return n
	}
}
