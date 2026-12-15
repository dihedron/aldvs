package pdf

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/document"
	"github.com/dihedron/aldvs/pkg/typeset/frontend"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

var (
	minSigHeight = bag.MustSP("8mm")
	maxSigHeight = bag.MustSP("150mm")
	minSigWidth  = bag.MustSP("20mm")
)

func (b *builder) sigRegistry() *common.SignatureRegistry {
	if b.sigReg == nil {
		b.sigReg = common.NewSignatureRegistry()
	}
	return b.sigReg
}

func (b *builder) parseSignature(m *ast.Macro) (common.SignatureSpec, error) {
	labelFont := b.th.Signature.LabelFont
	if labelFont == "" {
		labelFont = b.th.Base.Font
	}
	defLabel := b.label("signature.label", labelFont)
	spec, code, err := b.sigRegistry().ParseSignature(m, defLabel)
	if err != nil {
		b.report(render.SeverityError, code, m.Span, "%v", err)
		return common.SignatureSpec{}, err
	}
	return spec, nil
}

// signatureBlock renders a standalone signature:: macro.
func (b *builder) signatureBlock(m *ast.Macro, depth int) error {
	spec, err := b.parseSignature(m)
	if err != nil {
		return err
	}
	avail := b.width - b.indent(depth)
	boxW := b.signatureWidth(spec.Width, avail)
	vl, err := b.buildSignatureBox(spec, boxW)
	if err != nil {
		return err
	}
	x := b.indent(depth)
	switch spec.Align {
	case "center":
		x += (avail - boxW) / 2
	case "right":
		x += avail - boxW
	}
	bl := b.add(vl, 0, b.th.Base.SpaceAfter.SP, x)
	bl.KeepTogether = true
	return nil
}

// signaturesBlock renders a [signatures] open block containing one or more
// signature:: macros arranged in an atomic multi-column grid.
// Block title is already emitted by builder.block before dispatching here.
func (b *builder) signaturesBlock(blk *ast.BlockNode, depth int) error {
	var specs []common.SignatureSpec
	for _, child := range blk.Blocks {
		m, ok := child.(*ast.Macro)
		if !ok || m.Name != "signature" {
			b.report(render.SeverityWarning, "signature.unexpected-block", child.Pos(), "a [signatures] block holds only signature:: macros: %s is ignored", child.Kind())
			continue
		}
		spec, err := b.parseSignature(m)
		if err != nil {
			return err
		}
		specs = append(specs, spec)
	}
	if len(specs) == 0 {
		b.report(render.SeverityWarning, "signature.empty", blk.Span, "empty [signatures] block: nothing is drawn")
		return nil
	}

	cols := common.SignatureCols(blk.Attributes, len(specs))
	gap := b.th.Signature.Gap.SP
	if raw := strings.TrimSpace(blk.Attributes["gap"]); raw != "" {
		if sp, err := parseLength(raw); err == nil {
			gap = sp
		}
	}
	avail := b.width - b.indent(depth)
	totalGap := gap * bag.ScaledPoint(cols-1)
	if totalGap >= avail {
		gap = 0
		totalGap = 0
	}
	colW := (avail - totalGap) / bag.ScaledPoint(cols)

	for start := 0; start < len(specs); start += cols {
		end := min(start+cols, len(specs))
		rowSpecs := specs[start:end]
		boxes := make([]*node.VList, len(rowSpecs))
		for i, sp := range rowSpecs {
			vl, err := b.buildSignatureBox(sp, colW)
			if err != nil {
				return err
			}
			boxes[i] = vl
		}
		// Match row heights by aligning top edges in an HList.
		var maxH bag.ScaledPoint
		for _, bx := range boxes {
			if h := bx.Height + bx.Depth; h > maxH {
				maxH = h
			}
		}
		if b.rtl {
			for i, j := 0, len(boxes)-1; i < j; i, j = i+1, j-1 {
				boxes[i], boxes[j] = boxes[j], boxes[i]
			}
		}
		hl := node.NewHList()
		hl.Width = avail
		hl.Height = maxH
		var head, tail node.Node
		for i, bx := range boxes {
			if i > 0 && gap > 0 {
				g := node.NewGlue()
				g.Width = gap
				head = node.InsertAfter(head, tail, g)
				tail = g
			}
			head = node.InsertAfter(head, tail, bx)
			tail = bx
		}
		hl.List = head
		rowVL := node.Vpack(hl)
		rowVL.Width = avail
		after := gap
		if end >= len(specs) {
			after = b.th.Base.SpaceAfter.SP
		}
		bl := b.add(rowVL, 0, after, b.indent(depth))
		bl.KeepTogether = true
	}
	return nil
}

func (b *builder) signatureWidth(raw string, avail bag.ScaledPoint) bag.ScaledPoint {
	w := avail
	if raw != "" {
		if pct, ok := strings.CutSuffix(raw, "%"); ok {
			if v, err := strconv.ParseFloat(strings.TrimSpace(pct), 64); err == nil && v > 0 && v <= 100 {
				w = bag.ScaledPoint(float64(avail) * v / 100)
			}
		} else if sp, err := parseLength(raw); err == nil && sp > 0 {
			w = min(sp, avail)
		}
	}
	return max(min(w, avail), min(minSigWidth, avail))
}

func (b *builder) signatureHeight(raw string) bag.ScaledPoint {
	h := b.th.Signature.Height.SP
	if h == 0 {
		h = bag.MustSP("25mm")
	}
	if raw != "" {
		if sp, err := parseLength(raw); err == nil && sp > 0 {
			h = sp
		}
	}
	return max(minSigHeight, min(maxSigHeight, h))
}

// buildSignatureBox formats one atomic signature box of exact width boxW.
// Label, name, role, location, and date sit outside the signing rectangle so
// digital signature stamps never obscure printed signer identity.
func (b *builder) buildSignatureBox(spec common.SignatureSpec, boxW bag.ScaledPoint) (*node.VList, error) {
	sigTh := b.th.Signature
	pad := sigTh.Padding.SP
	if pad == 0 {
		pad = b.th.Block.Padding.SP
	}
	var st boxStyle
	st.pad(pad)
	bg := rgb(sigTh.Background)
	b.edge(&st, sigTh.Edge, b.th.Block.BorderWidth.SP, bg)

	sigH := b.signatureHeight(spec.Height)
	halign := frontend.HAlignLeft
	if b.rtl {
		halign = frontend.HAlignRight
	}

	labelFont := sigTh.LabelFont
	if labelFont == "" {
		labelFont = b.th.Base.Font
	}
	labelSize := sigTh.LabelSize.SP
	if labelSize == 0 {
		labelSize = b.th.Base.Size.SP * 9 / 10
	}
	labelLead := labelSize * 13 / 10
	labelColor := sigTh.LabelColor
	if labelColor == "" {
		labelColor = b.th.Heading.Color
	}

	metaSize := sigTh.MetaSize.SP
	if metaSize == 0 {
		metaSize = b.th.Base.Size.SP * 9 / 10
	}
	metaLead := metaSize * 13 / 10
	metaColor := sigTh.MetaColor
	if metaColor == "" {
		metaColor = b.th.Base.Color
	}

	content := frontend.FormatToVList(func(innerW bag.ScaledPoint) (*node.VList, error) {
		var parts []node.Node
		addGap := func(sp bag.ScaledPoint) {
			if sp > 0 && len(parts) > 0 {
				parts = append(parts, fixedGlue(sp))
			}
		}
		formatLine := func(text string, fontKey string, size, lead bag.ScaledPoint, col Color, bold bool) (*node.VList, error) {
			extra := frontend.TypesettingSettings{frontend.SettingColor: string(col)}
			if bold {
				extra[frontend.SettingFontWeight] = frontend.FontWeight700
			}
			vl, err := b.format([]any{text}, extra, fontKey, size, lead, innerW, halign)
			if err != nil {
				return nil, err
			}
			if b.ua {
				b.tag(vl, "P", "")
			}
			return vl, nil
		}

		// 1. Optional label above signing area.
		if spec.Label != "" {
			lbl, err := formatLine(spec.Label, labelFont, labelSize, labelLead, labelColor, true)
			if err != nil {
				return nil, err
			}
			parts = append(parts, lbl)
			addGap(bag.MustSP("3pt"))
		}

		// 2. Signing area rectangle (interactive /FT /Sig widget or ink baseline rule).
		areaW := innerW
		if spec.Digital && areaW < minSigWidth {
			// T-SIG-03: a field the signer cannot see is not emitted silently.
			err := fmt.Errorf("signature %q has %.1fmm of room, less than the 20mm a signature field needs: widen it or use digital=false", spec.ID, areaW.ToPT()*25.4/72)
			b.report(render.SeverityError, "signature.too-narrow", spec.Span, "%v", err)
			return nil, err
		}
		areaVL := node.NewVList()
		areaVL.Width = areaW
		areaVL.Height = sigH
		if spec.Digital {
			areaBorderW := sigTh.AreaBorderWidth.SP
			if areaBorderW == 0 {
				areaBorderW = bag.MustSP("0.5pt")
			}
			areaBorderC := rgb(sigTh.AreaBorderColor)
			if areaBorderC == nil {
				areaBorderC = rgb(b.th.Block.BorderColor)
			}
			areaStyle := sigTh.AreaBorderStyle.Style()
			if sigTh.AreaBorderStyle == "" {
				areaStyle = frontend.BorderStyleDashed
			}
			sh := shape{
				radius:  1.5,
				border:  areaBorderW.ToPT(),
				borderC: areaBorderC,
				style:   areaStyle,
			}
			r := node.NewRule()
			r.Width = areaW
			r.Height = sigH
			r.Hide = true
			r.Pre = sh.draw(areaW.ToPT(), sigH.ToPT(), false, false)
			areaVL.List = r
			areaVL.Attributes = node.H{
				document.SignatureWidgetAttr: &document.SignatureWidget{
					Name:        spec.ID,
					Description: spec.Description,
					Required:    spec.Required,
					LockAll:     spec.LockAll,
				},
			}
		} else {
			ruleW := sigTh.RuleWidth.SP
			if ruleW == 0 {
				ruleW = bag.MustSP("0.5pt")
			}
			ruleC := rgb(sigTh.RuleColor)
			if ruleC == nil {
				ruleC = rgb(b.th.Block.BorderColor)
			}
			var head, tail node.Node
			if sigH > ruleW {
				g := fixedGlue(sigH - ruleW)
				head = node.InsertAfter(head, tail, g)
				tail = g
			}
			r := node.NewRule()
			r.Width = areaW
			r.Height = ruleW
			r.Hide = true
			if ruleC != nil {
				r.Pre = fmt.Sprintf("q %s 0 0 %.3f %.3f re f Q", rgbOp(ruleC, "rg"), areaW.ToPT(), -ruleW.ToPT())
			}
			head = node.InsertAfter(head, tail, r)
			areaVL.List = head
		}
		parts = append(parts, areaVL)

		// 3. Optional metadata lines below signing area.
		firstMeta := true
		metaGap := func(subsequent bag.ScaledPoint) {
			if firstMeta {
				addGap(bag.MustSP("5pt"))
				firstMeta = false
			} else {
				addGap(subsequent)
			}
		}
		if spec.Name != "" {
			metaGap(bag.MustSP("1pt"))
			nl, err := formatLine(spec.Name, b.th.Base.Font, metaSize, metaLead, b.th.Base.Color, true)
			if err != nil {
				return nil, err
			}
			parts = append(parts, nl)
		}
		if spec.Role != "" {
			metaGap(bag.MustSP("1pt"))
			rl, err := formatLine(spec.Role, b.th.Base.Font, metaSize, metaLead, metaColor, false)
			if err != nil {
				return nil, err
			}
			parts = append(parts, rl)
		}
		if spec.LocShow {
			metaGap(bag.MustSP("2pt"))
			locLbl := b.label("signature.location", b.th.Base.Font)
			val := spec.LocValue
			if val == "" {
				val = "________________"
			}
			ll, err := formatLine(locLbl+": "+val, b.th.Base.Font, metaSize, metaLead, metaColor, false)
			if err != nil {
				return nil, err
			}
			parts = append(parts, ll)
		}
		if spec.DateShow {
			metaGap(bag.MustSP("1pt"))
			dateLbl := b.label("signature.date", b.th.Base.Font)
			val := spec.DateValue
			if val == "" {
				val = "________________"
			}
			dl, err := formatLine(dateLbl+": "+val, b.th.Base.Font, metaSize, metaLead, metaColor, false)
			if err != nil {
				return nil, err
			}
			parts = append(parts, dl)
		}

		var head, tail node.Node
		for _, pt := range parts {
			head = node.InsertAfter(head, tail, pt)
			tail = pt
		}
		out := trimLastLeading(node.Vpack(head))
		out.Width = innerW
		return out, nil
	})

	cell := &frontend.TableCell{
		Contents:        []any{content},
		BackgroundColor: st.background,
		BorderTopWidth:  st.top, BorderBottomWidth: st.bottom, BorderLeftWidth: st.left, BorderRightWidth: st.right,
		BorderTopColor: st.topC, BorderBottomColor: st.bottomC, BorderLeftColor: st.leftC, BorderRightColor: st.rightC,
		PaddingTop: st.padTop, PaddingBottom: st.padBottom, PaddingLeft: st.padLeft, PaddingRight: st.padRt,
		HAlign: halign, VAlign: frontend.VAlignTop,
	}
	if st.shape != nil {
		cell.Decorate = st.shape.ops
	}
	tbl := &frontend.Table{
		FontFamily: b.fam[b.th.Base.Font], FontSize: b.th.Base.Size.SP, Leading: b.th.Base.Leading.SP,
		MaxWidth: boxW,
		ColSpec:  []frontend.ColSpec{{ColumnWidth: fixedGlue(boxW)}},
		Rows:     frontend.TableRows{&frontend.TableRow{Cells: []*frontend.TableCell{cell}, BreakInside: false}},
	}
	vls, err := b.f.BuildTable(tbl)
	if err != nil {
		return nil, err
	}
	out := b.rowsList(rowsOf(vls[0]))
	out.Width = boxW
	return out, nil
}
