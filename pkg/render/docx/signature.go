package docx

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

const (
	defaultSigHeightTwips = 1417 // ~25mm
	minSigHeightTwips     = 454  // ~8mm
	maxSigHeightTwips     = 8504 // ~150mm
	defaultSigGapTwips    = 240  // ~4.2mm gutter between columns
)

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
	avail := d.width()
	boxW := parseWidthTwips(spec.Width, avail)
	jc := ""
	switch spec.Align {
	case "center":
		jc = "center"
	case "right":
		jc = d.endAlign()
	}
	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr>`)
	if d.rtl {
		b.WriteString(`<w:bidiVisual/>`)
	}
	b.WriteString(`<w:tblW w:w="` + itoa(boxW) + `" w:type="dxa"/>`)
	if jc != "" {
		b.WriteString(`<w:jc w:val="` + jc + `"/>`)
	}
	if d.indent > 0 && d.cell == 0 && jc == "" {
		b.WriteString(`<w:tblInd w:w="` + itoa(d.indent) + `" w:type="dxa"/>`)
	}
	b.WriteString(`<w:tblBorders>`)
	for _, side := range []string{"top", "left", "bottom", "right"} {
		b.WriteString(`<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="CCCCCC"/>`)
	}
	b.WriteString(`</w:tblBorders><w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid><w:gridCol w:w="` + itoa(boxW) + `"/></w:tblGrid>`)
	b.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
	b.WriteString(d.signatureCellXML(spec, boxW, false))
	b.WriteString(`</w:tr></w:tbl>`)
	d.pending = ""
	d.emit(b.String())
	if d.cell == 0 {
		d.emit(`<w:p><w:pPr><w:spacing w:after="0" w:line="120" w:lineRule="exact"/></w:pPr></w:p>`)
	}
}

func (d *doc) signaturesBlock(blk *ast.BlockNode) {
	if d.cell > 0 {
		d.note(render.SeverityWarning, "signature.unexpected-block", blk.Span, "a [signatures] block is not allowed inside a table cell and is ignored")
		return
	}
	var specs []common.SignatureSpec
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
	}
	if len(specs) == 0 {
		d.note(render.SeverityWarning, "signature.empty", blk.Span, "empty [signatures] block: nothing is drawn")
		return
	}
	cols := common.SignatureCols(blk.Attributes, len(specs))
	gap := defaultSigGapTwips
	if raw := strings.TrimSpace(blk.Attributes["gap"]); raw != "" {
		if g := parseLengthTwips(raw); g >= 0 {
			gap = g
		}
	}
	total := d.width()
	totalGap := gap * (cols - 1)
	if totalGap >= total/2 {
		gap = 0
		totalGap = 0
	}
	colW := (total - totalGap) / cols

	// Layout grid: alternate signature columns and narrow gutter columns so each
	// signature box has its own distinct border.
	gridCols := make([]int, 0, cols*2-1)
	for c := 0; c < cols; c++ {
		if c > 0 && gap > 0 {
			gridCols = append(gridCols, gap)
		}
		gridCols = append(gridCols, colW)
	}

	var b strings.Builder
	b.WriteString(`<w:tbl><w:tblPr>`)
	if d.rtl {
		b.WriteString(`<w:bidiVisual/>`)
	}
	b.WriteString(`<w:tblW w:w="` + itoa(total) + `" w:type="dxa"/>`)
	if d.indent > 0 {
		b.WriteString(`<w:tblInd w:w="` + itoa(d.indent) + `" w:type="dxa"/>`)
	}
	b.WriteString(`<w:tblBorders><w:top w:val="none"/><w:left w:val="none"/><w:bottom w:val="none"/><w:right w:val="none"/><w:insideH w:val="none"/><w:insideV w:val="none"/></w:tblBorders>`)
	b.WriteString(`<w:tblLayout w:type="fixed"/></w:tblPr><w:tblGrid>`)
	for _, g := range gridCols {
		b.WriteString(`<w:gridCol w:w="` + itoa(g) + `"/>`)
	}
	b.WriteString(`</w:tblGrid>`)

	for start := 0; start < len(specs); start += cols {
		if start > 0 && gap > 0 {
			// Vertical spacer row between signature rows.
			b.WriteString(`<w:tr><w:trPr><w:trHeight w:val="` + itoa(gap) + `" w:hRule="exact"/></w:trPr>`)
			for _, g := range gridCols {
				b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(g) + `" w:type="dxa"/></w:tcPr><w:p/></w:tc>`)
			}
			b.WriteString(`</w:tr>`)
		}
		b.WriteString(`<w:tr><w:trPr><w:cantSplit/></w:trPr>`)
		for c := 0; c < cols; c++ {
			if c > 0 && gap > 0 {
				b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(gap) + `" w:type="dxa"/></w:tcPr><w:p/></w:tc>`)
			}
			idx := start + c
			if idx < len(specs) {
				b.WriteString(d.signatureCellXML(specs[idx], colW, true))
			} else {
				b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(colW) + `" w:type="dxa"/></w:tcPr><w:p/></w:tc>`)
			}
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl>`)
	d.pending = ""
	d.emit(b.String())
	d.emit(`<w:p><w:pPr><w:spacing w:after="0" w:line="120" w:lineRule="exact"/></w:pPr></w:p>`)
}

func (d *doc) signatureCellXML(spec common.SignatureSpec, width int, explicitBorder bool) string {
	var b strings.Builder
	b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="` + itoa(width) + `" w:type="dxa"/>`)
	if explicitBorder {
		b.WriteString(`<w:tcBorders>`)
		for _, side := range []string{"top", "left", "bottom", "right"} {
			b.WriteString(`<w:` + side + ` w:val="single" w:sz="4" w:space="0" w:color="CCCCCC"/>`)
		}
		b.WriteString(`</w:tcBorders>`)
	}
	b.WriteString(`<w:tcMar><w:top w:w="100" w:type="dxa"/><w:left w:w="120" w:type="dxa"/><w:bottom w:w="100" w:type="dxa"/><w:right w:w="120" w:type="dxa"/></w:tcMar></w:tcPr>`)

	bidi := ""
	if d.rtl {
		bidi = `<w:bidi/>`
	}
	if spec.Label != "" {
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:spacing w:before="0" w:after="80"/></w:pPr>` + run(style{bold: true}.props(d.rtl), t(spec.Label)) + `</w:p>`)
	}
	areaH := defaultSigHeightTwips
	if spec.Height != "" {
		if h := parseLengthTwips(spec.Height); h > 0 {
			areaH = max(minSigHeightTwips, min(maxSigHeightTwips, h))
		}
	}
	if spec.Digital {
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:pBdr><w:top w:val="dashed" w:sz="4" w:space="4" w:color="CCCCCC"/><w:left w:val="dashed" w:sz="4" w:space="4" w:color="CCCCCC"/><w:bottom w:val="dashed" w:sz="4" w:space="4" w:color="CCCCCC"/><w:right w:val="dashed" w:sz="4" w:space="4" w:color="CCCCCC"/></w:pBdr><w:spacing w:before="0" w:after="100" w:line="` + itoa(areaH) + `" w:lineRule="exact"/></w:pPr></w:p>`)
	} else {
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:pBdr><w:bottom w:val="single" w:sz="4" w:space="1" w:color="666666"/></w:pBdr><w:spacing w:before="0" w:after="100" w:line="` + itoa(areaH) + `" w:lineRule="exact"/></w:pPr></w:p>`)
	}
	if spec.Name != "" {
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:spacing w:before="0" w:after="40"/></w:pPr>` + run(style{bold: true}.props(d.rtl), t(spec.Name)) + `</w:p>`)
	}
	if spec.Role != "" {
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:spacing w:before="0" w:after="40"/></w:pPr>` + run(style{italic: true}.props(d.rtl), t(spec.Role)) + `</w:p>`)
	}
	if spec.LocShow {
		val := spec.LocValue
		if val == "" {
			val = "____________________"
		}
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:spacing w:before="0" w:after="40"/></w:pPr>` + run("", t(d.label("signature.location")+": "+val)) + `</w:p>`)
	}
	if spec.DateShow {
		val := spec.DateValue
		if val == "" {
			val = "____________________"
		}
		b.WriteString(`<w:p><w:pPr>` + bidi + `<w:spacing w:before="0" w:after="0"/></w:pPr>` + run("", t(d.label("signature.date")+": "+val)) + `</w:p>`)
	}
	b.WriteString(`</w:tc>`)
	return b.String()
}

func parseWidthTwips(raw string, avail int) int {
	s := strings.TrimSpace(raw)
	if s == "" {
		return avail
	}
	if pctStr, ok := strings.CutSuffix(s, "%"); ok {
		if f, err := strconv.ParseFloat(strings.TrimSpace(pctStr), 64); err == nil && f > 0 {
			w := int(math.Round(float64(avail) * f / 100.0))
			return max(1134, min(avail, w))
		}
		return avail
	}
	if tw := parseLengthTwips(s); tw > 0 {
		return max(1134, min(avail, tw))
	}
	return avail
}

func parseLengthTwips(raw string) int {
	s := strings.TrimSpace(raw)
	for _, u := range []struct {
		suffix string
		twips  float64
	}{
		{"mm", 1440.0 / 25.4},
		{"cm", 1440.0 / 2.54},
		{"in", 1440.0},
		{"pt", 20.0},
		{"px", 15.0},
	} {
		if num, ok := strings.CutSuffix(s, u.suffix); ok {
			if f, err := strconv.ParseFloat(strings.TrimSpace(num), 64); err == nil && f >= 0 {
				return int(math.Round(f * u.twips))
			}
			return -1
		}
	}
	return -1
}
