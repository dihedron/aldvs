package html

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

var safeCSSLength = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?(mm|cm|in|pt|px|em|rem|%)$`)

func (d *doc) sigRegistry() *common.SignatureRegistry {
	if d.sigReg == nil {
		d.sigReg = common.NewSignatureRegistry()
	}
	return d.sigReg
}

func (d *doc) parseSignature(m *ast.Macro) (common.SignatureSpec, bool) {
	if d.inTableHeader {
		err := errors.New("signature:: is not allowed inside a repeating table header")
		d.note(render.SeverityError, "signature.in-header", m.Span, "%s", err)
		if d.err == nil {
			d.err = err
		}
		return common.SignatureSpec{}, false
	}
	spec, code, err := d.sigRegistry().ParseSignature(m, d.label("signature.label"))
	if err != nil {
		d.note(render.SeverityError, code, m.Span, "%v", err)
		if d.err == nil {
			d.err = err
		}
		return common.SignatureSpec{}, false
	}
	if spec.Digital {
		d.note(render.SeverityInfo, "signature.non-pdf-visual-only", m.Span, "digital signature fields are emitted as visual signature boxes in non-PDF output")
	}
	return spec, true
}

func (d *doc) signatureBlock(m *ast.Macro) {
	spec, ok := d.parseSignature(m)
	if !ok {
		return
	}
	d.writeSignatureFigure(spec, m, false)
}

func (d *doc) signaturesBlock(blk *ast.BlockNode) {
	if d.inTableCell {
		d.note(render.SeverityWarning, "signature.unexpected-block", blk.Span, "a [signatures] block is not allowed inside a table cell and is ignored")
		return
	}
	var specs []common.SignatureSpec
	var macros []*ast.Macro
	for _, child := range blk.Blocks {
		m, ok := child.(*ast.Macro)
		if !ok || m.Name != "signature" {
			d.note(render.SeverityWarning, "signature.unexpected-block", child.Pos(), "a [signatures] block holds only signature:: macros: %s is ignored", child.Kind())
			continue
		}
		spec, valid := d.parseSignature(m)
		if !valid {
			return
		}
		specs = append(specs, spec)
		macros = append(macros, m)
	}
	if len(specs) == 0 {
		d.note(render.SeverityWarning, "signature.empty", blk.Span, "empty [signatures] block: nothing is drawn")
		return
	}
	cols := common.SignatureCols(blk.Attributes, len(specs))
	style := "--sig-cols: " + strconv.Itoa(cols) + ";"
	if gap := strings.TrimSpace(blk.Attributes["gap"]); safeCSSLength.MatchString(gap) {
		style += " --sig-gap: " + gap + ";"
	}
	hasWrap := len(blk.Title) > 0 || d.ids[blk] != "" || len(blk.Roles) > 0
	if hasWrap {
		d.open(blk, "signaturesblock")
		d.title(blk)
	}
	d.w(`<div class="signatures" style="` + style + `">` + "\n")
	for i, spec := range specs {
		d.writeSignatureFigure(spec, macros[i], true)
	}
	d.w("</div>\n")
	if hasWrap {
		d.w("</div>\n")
	}
}

func (d *doc) writeSignatureFigure(spec common.SignatureSpec, m *ast.Macro, inGrid bool) {
	cls := []string{"signature-box"}
	if !inGrid && spec.Align != "" && spec.Align != "left" {
		cls = append(cls, "signature-align-"+spec.Align)
	}
	cls = append(cls, m.Roles...)
	var styleParts []string
	if !inGrid && safeCSSLength.MatchString(spec.Width) {
		styleParts = append(styleParts, "max-width: "+spec.Width)
	}
	if safeCSSLength.MatchString(spec.Height) {
		styleParts = append(styleParts, "--sig-height: "+spec.Height)
	}
	style := strings.Join(styleParts, "; ")
	if style != "" {
		style += ";"
	}
	id := d.ids[m]
	d.w("<figure" + attrList("id", id, "class", classes(cls...), "style", style, "data-signature-id", spec.ID) + ">\n")
	if spec.Label != "" {
		d.w(`<figcaption class="signature-label">` + esc(spec.Label) + "</figcaption>\n")
	}
	areaClass := "signature-area"
	if !spec.Digital {
		areaClass += " signature-ink"
	}
	d.w(`<div class="` + areaClass + `" aria-label="` + esc(spec.Description) + `"></div>` + "\n")
	if spec.Name != "" || spec.Role != "" || spec.LocShow || spec.DateShow {
		d.w(`<div class="signature-meta">` + "\n")
		if spec.Name != "" {
			d.w(`<div class="signature-name">` + esc(spec.Name) + "</div>\n")
		}
		if spec.Role != "" {
			d.w(`<div class="signature-role">` + esc(spec.Role) + "</div>\n")
		}
		if spec.LocShow {
			val := spec.LocValue
			if val == "" {
				val = "____________________"
			}
			d.w(`<div class="signature-field">` + esc(d.label("signature.location")) + ": " + esc(val) + "</div>\n")
		}
		if spec.DateShow {
			val := spec.DateValue
			if val == "" {
				val = "____________________"
			}
			d.w(`<div class="signature-field">` + esc(d.label("signature.date")) + ": " + esc(val) + "</div>\n")
		}
		d.w("</div>\n")
	}
	d.w("</figure>\n")
}
