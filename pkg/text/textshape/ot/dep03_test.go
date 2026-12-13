package ot

import (
	"encoding/binary"
	"testing"
)

func TestDEP03PanicsPrevented(t *testing.T) {
	// 1. DFONT with negative resourceListOffset.
	dfont := make([]byte, 64)
	binary.BigEndian.PutUint32(dfont[0:], 0x00000100) // resource data offset = 256
	binary.BigEndian.PutUint32(dfont[4:], 16)         // resourceMapOffset = 16
	// At map (16): typeListOffset at 16+24 = 40 -> value 28 -> typeCountOffset = 44.
	binary.BigEndian.PutUint16(dfont[40:], 28)
	binary.BigEndian.PutUint16(dfont[44:], 0)          // typeCount = 0+1 = 1
	binary.BigEndian.PutUint32(dfont[46:], 0x73666e74) // "sfnt"
	binary.BigEndian.PutUint16(dfont[50:], 0)          // numFonts = 1
	binary.BigEndian.PutUint16(dfont[52:], 0x8000)     // resourceListOffset = -32768
	if _, err := ParseFont(dfont, 0); err == nil {
		t.Fatal("expected error for negative DFONT resourceListOffset")
	}

	// 2. Truncated offset table declaring 65535 tables.
	sfnt := make([]byte, 12)
	binary.BigEndian.PutUint32(sfnt[0:], 0x00010000)
	binary.BigEndian.PutUint16(sfnt[4:], 65535)
	if _, err := ParseFont(sfnt, 0); err == nil {
		t.Fatal("expected error for truncated sfnt table directory")
	}

	// 3. CFF with hdrSize > len(data).
	if _, err := ParseCFF([]byte{1, 0, 200, 1}); err == nil {
		t.Fatal("expected error for CFF hdrSize > len(data)")
	}

	// 4. CFF FDSelect format 3 with end > numGlyphs.
	fds := []byte{
		3,    // format 3
		0, 2, // nRanges = 2
		0, 0, 0, // range 0: first=0, fd=0
		0xFF, 0xFF, 0, // range 1: first=65535, fd=0
		0, 10, // sentinel = 10 == numGlyphs
	}
	if _, err := parseFDSelect(fds, 10, 1); err == nil {
		t.Fatal("expected error for FDSelect format 3 end > numGlyphs")
	}

	// 5. Truncated hintmask CharString must not panic in parseCharString.
	_ = parseCharString([]byte{139, 139, csHstem, csHintmask}, 107, 107)

	// 6. CBLC with first > last+1.
	cblc := make([]byte, 8+48+8+8)
	binary.BigEndian.PutUint32(cblc[0:], 0x00030000)
	binary.BigEndian.PutUint32(cblc[4:], 1)   // numSizes = 1
	binary.BigEndian.PutUint32(cblc[8:], 56)  // idxArrOff
	binary.BigEndian.PutUint32(cblc[16:], 1)  // numSubtables = 1
	binary.BigEndian.PutUint16(cblc[56:], 10) // first = 10
	binary.BigEndian.PutUint16(cblc[58:], 2)  // last = 2 (< first)
	binary.BigEndian.PutUint32(cblc[60:], 8)  // subOff = 8
	binary.BigEndian.PutUint16(cblc[64:], 1)  // indexFormat = 1
	if _, err := ParseCBLC(cblc); err == nil {
		t.Fatal("expected error for CBLC last < first")
	}

	// 7. CBLC format 19 with imgLen < 4.
	c := &CBLC{strikes: []cblcStrike{{
		subtables: []indexSubtable{{
			firstGlyphIndex: 1, lastGlyphIndex: 1,
			indexFormat: 1, imageFormat: 19,
			offsetArray: []uint32{0, 2},
		}},
	}}}
	if got := c.GlyphPNG(1, 0, []byte{1, 2}); got != nil {
		t.Fatalf("expected nil for truncated CBDT format 19, got %v", got)
	}

	// 8. ParseVmtx with numberOfVMetrics > numGlyphs.
	if v, err := ParseVmtx(make([]byte, 16), 5, 2); err != nil || len(v.vMetrics) != 2 {
		t.Fatalf("ParseVmtx clamped = %v, %v", v, err)
	}

	// 9. ParseVORG with 6 bytes.
	if _, err := ParseVORG(make([]byte, 6)); err == nil {
		t.Fatal("expected error for 6-byte VORG")
	}

	// 10. Gvar with reversed startOffset > endOffset and huge dataOffset.
	gv := &Gvar{
		glyphCount:          1,
		glyphVarDataOffsets: []uint32{10, 4},
		data:                make([]byte, 20),
	}
	if d := gv.GetGlyphDeltasWithCoords(0, nil, 1, nil); d != nil {
		t.Fatal("expected nil for reversed gvar offsets")
	}
	gv2 := &Gvar{
		glyphCount:          1,
		glyphVarDataOffsets: []uint32{0, 8},
		data:                []byte{0x80, 0x01, 0x01, 0x00, 0, 0, 0, 0}, // tupleCount=1, sharedPts=true, dataOffset=256
	}
	// HarfBuzz skips a glyph whose tuple data is out of bounds: no deltas.
	if d := gv2.GetGlyphDeltasWithCoords(0, nil, 1, nil); d != nil && (d.XDeltas[0] != 0 || d.YDeltas[0] != 0) {
		t.Fatal("expected no deltas for OOB gvar dataOffset")
	}

	// 11. SinglePos format 1/2 truncated, ClassDef format 1 truncated, ContextPos glyphCount=0.
	sp := make([]byte, 12)
	binary.BigEndian.PutUint16(sp[0:], 1)  // format 1
	binary.BigEndian.PutUint16(sp[2:], 6)  // coverageOff = 6
	binary.BigEndian.PutUint16(sp[4:], 15) // valueFormat needs 8 bytes > remaining 6
	binary.BigEndian.PutUint16(sp[6:], 1)  // cov format 1
	binary.BigEndian.PutUint16(sp[8:], 1)  // glyphCount = 1
	binary.BigEndian.PutUint16(sp[10:], 1)
	if _, err := parseSinglePos(sp, 0); err == nil {
		t.Fatal("expected error for truncated SinglePos format 1")
	}
	if _, err := ParseClassDef([]byte{0, 1, 0, 0}, 0); err == nil {
		t.Fatal("expected error for 4-byte ClassDef format 1")
	}
	chainRule := []byte{0, 0, 0, 0} // backtrack=0, inputCount=0
	if _, err := parseGPOSChainRule(chainRule, 0); err == nil {
		t.Fatal("expected error for GPOSChainRule inputCount=0")
	}

	// 12. Parser negative arguments & Buffer.moveTo(-1).
	p := NewParser([]byte{1, 2, 3, 4})
	if err := p.Skip(-1); err == nil {
		t.Fatal("expected error for Parser.Skip(-1)")
	}
	if _, err := p.Bytes(-1); err == nil {
		t.Fatal("expected error for Parser.Bytes(-1)")
	}
	if _, err := p.U16At(-1); err == nil {
		t.Fatal("expected error for Parser.U16At(-1)")
	}
	if _, err := p.U32At(-1); err == nil {
		t.Fatal("expected error for Parser.U32At(-1)")
	}
	buf := NewBuffer()
	buf.AddCodepoints([]Codepoint{'a'})
	buf.clearOutput()
	if buf.moveTo(-1) {
		t.Fatal("expected moveTo(-1) to return false")
	}

	// 13. Loca with end < start.
	loca := &Loca{numGlyphs: 1, offsets: []uint32{20, 10}}
	if _, _, ok := loca.GetOffset(0); ok {
		t.Fatal("expected Loca.GetOffset to reject end < start")
	}

	// 14. CheckVowelConstraints with pos < 0; Khmer/Myanmar with nil/short inputs.
	if got := CheckVowelConstraints([]Codepoint{0x0905}, -1, MakeTag('D', 'e', 'v', 'a')); got != 0 {
		t.Fatalf("CheckVowelConstraints(-1) = %d, want 0", got)
	}
	if FindSyllablesKhmer(nil, nil) || FindSyllablesKhmer(buf, nil) {
		t.Fatal("expected FindSyllablesKhmer to ignore nil/short inputs")
	}
	if FindSyllablesMyanmar(nil, nil) || FindSyllablesMyanmar(buf, nil) {
		t.Fatal("expected FindSyllablesMyanmar to ignore nil/short inputs")
	}
}
