package ot

import (
	"encoding/binary"
	"testing"
)

func TestDEP02CyclicCompositeGlyphNoStackOverflow(t *testing.T) {
	// Single composite glyph (gid 0) that references itself (gid 0).
	glyfData := make([]byte, 16)
	binary.BigEndian.PutUint16(glyfData[0:], 0xFFFF) // numberOfContours = -1 (composite)
	// Component header at offset 10: flags (uint16) = 0, glyphIndex (uint16) = 0, arg1/arg2 (2 bytes).
	binary.BigEndian.PutUint16(glyfData[10:], 0)
	binary.BigEndian.PutUint16(glyfData[12:], 0)

	locaData := make([]byte, 8)
	binary.BigEndian.PutUint32(locaData[0:], 0)
	binary.BigEndian.PutUint32(locaData[4:], uint32(len(glyfData)))
	loca, err := ParseLoca(locaData, 1, 1)
	if err != nil {
		t.Fatalf("ParseLoca: %v", err)
	}
	glyf, err := ParseGlyf(glyfData, loca)
	if err != nil {
		t.Fatalf("ParseGlyf: %v", err)
	}

	if n := glyf.GetContourPointCount(0); n != 0 {
		t.Fatalf("GetContourPointCount(cyclic) = %d, want 0", n)
	}
	if _, ok := glyf.glyphOutline(0); ok {
		t.Fatal("expected cyclic composite glyphOutline to return false")
	}
}

func TestDEP02CharStringInterpreterDeepNestingCapped(t *testing.T) {
	// Chain 15 global subrs: subr i calls subr i+1 (exceeds cffMaxCallDepth=10).
	const count = 15
	bias := calcSubrBias(count) // 107
	subrs := make([][]byte, count)
	for idx := range count - 1 {
		arg := (idx + 1) - bias // negative, encode via 139+arg -> 32..246
		subrs[idx] = []byte{byte(arg + 139), csCallgsubr, csReturn}
	}
	subrs[count-1] = []byte{csReturn}

	interp := NewCharStringInterpreter(subrs, nil)
	cs := []byte{byte(0 - bias + 139), csCallgsubr, csEndchar}
	if err := interp.FindUsedSubroutines(cs); err == nil {
		t.Fatal("expected nesting depth error from CharStringInterpreter")
	}
}

func TestDEP02Uint16Uint32WraparoundNoInfiniteLoop(t *testing.T) {
	// Coverage format 2 range ending at 0xFFFF.
	covData := make([]byte, 10)
	binary.BigEndian.PutUint16(covData[0:], 2)      // format 2
	binary.BigEndian.PutUint16(covData[2:], 1)      // rangeCount = 1
	binary.BigEndian.PutUint16(covData[4:], 0xFFFE) // startGlyph
	binary.BigEndian.PutUint16(covData[6:], 0xFFFF) // endGlyph
	binary.BigEndian.PutUint16(covData[8:], 0)
	cov, err := ParseCoverage(covData, 0)
	if err != nil {
		t.Fatalf("ParseCoverage: %v", err)
	}
	if got := cov.Glyphs(); len(got) != 2 || got[0] != 0xFFFE || got[1] != 0xFFFF {
		t.Fatalf("Coverage.Glyphs = %v", got)
	}

	// ClassDef format 2 range ending at 0xFFFF.
	cd := &ClassDef{
		format: 2,
		classRanges: []classRange{
			{startGlyph: 0xFFFE, endGlyph: 0xFFFF, class: 3},
		},
	}
	cm := cd.Mapping()
	if len(cm) != 2 || cm[0xFFFE] != 3 || cm[0xFFFF] != 3 {
		t.Fatalf("ClassDef.Mapping = %v", cm)
	}

	// cmap format 4 segment with startCode < 0xFFFF and endCode == 0xFFFF.
	c4Data := make([]byte, 14+4*2+2)
	binary.BigEndian.PutUint16(c4Data[0:], 4)
	binary.BigEndian.PutUint16(c4Data[2:], uint16(len(c4Data)))
	binary.BigEndian.PutUint16(c4Data[6:], 2)       // segCountX2 = 2 (1 seg)
	binary.BigEndian.PutUint16(c4Data[14:], 0xFFFF) // endCode
	binary.BigEndian.PutUint16(c4Data[18:], 0xFFFE) // startCode
	binary.BigEndian.PutUint16(c4Data[20:], 1)      // idDelta
	binary.BigEndian.PutUint16(c4Data[22:], 0)      // idRangeOffset
	sub4, err := parseCmapFormat4(c4Data, 0)
	if err != nil {
		t.Fatalf("parseCmapFormat4: %v", err)
	}
	m := map[rune]GlyphID{}
	sub4.collectMapping(m)

	// cmap format 12 group ending at 0xFFFFFFFF.
	c12 := &cmapFormat12{
		groups: []cmapGroup12{{startCharCode: 0x10FFFF, endCharCode: 0xFFFFFFFF, startGlyphID: 2}},
	}
	m12 := map[rune]GlyphID{}
	c12.collectMapping(m12)
	if len(m12) != 1 || m12[0x10FFFF] != 2 {
		t.Fatalf("cmap12 mapping = %v", m12)
	}
}

func TestDEP02ExtensionUnwrapsReverseChainSingle(t *testing.T) {
	// GSUB Lookup of Type 7 (Extension) wrapping a Type 8 (ReverseChainSingleSubst)
	// subtable: lookup.Type must become GSUBTypeReverseChainSingle (8).
	data := make([]byte, 32)
	binary.BigEndian.PutUint16(data[0:], GSUBTypeExtension) // lookupType = 7
	binary.BigEndian.PutUint16(data[2:], 0)                 // flag
	binary.BigEndian.PutUint16(data[4:], 1)                 // subtableCount = 1
	binary.BigEndian.PutUint16(data[6:], 8)                 // subtableOff = 8
	// Extension subtable at offset 8 (8 bytes):
	binary.BigEndian.PutUint16(data[8:], 1)                           // format = 1
	binary.BigEndian.PutUint16(data[10:], GSUBTypeReverseChainSingle) // actualType = 8
	binary.BigEndian.PutUint32(data[12:], 8)                          // extOffset = 8 -> abs 16
	// ReverseChainSingleSubst format 1 at offset 16:
	binary.BigEndian.PutUint16(data[16:], 1)  // format = 1
	binary.BigEndian.PutUint16(data[18:], 10) // coverageOffset -> abs 26
	binary.BigEndian.PutUint16(data[20:], 0)  // backtrackCount = 0
	binary.BigEndian.PutUint16(data[22:], 0)  // lookaheadCount = 0
	binary.BigEndian.PutUint16(data[24:], 1)  // substCount = 1
	binary.BigEndian.PutUint16(data[26:], 1)  // coverage format 1? Wait: put substGlyph at 26, cov at 28
	// Rewrite offset 18 -> 12 (abs 28), 26 -> substGlyph 1, 28..34 -> coverage.
	data = make([]byte, 34)
	binary.BigEndian.PutUint16(data[0:], GSUBTypeExtension)
	binary.BigEndian.PutUint16(data[4:], 1)
	binary.BigEndian.PutUint16(data[6:], 8)
	binary.BigEndian.PutUint16(data[8:], 1)
	binary.BigEndian.PutUint16(data[10:], GSUBTypeReverseChainSingle)
	binary.BigEndian.PutUint32(data[12:], 8)
	binary.BigEndian.PutUint16(data[16:], 1)  // format
	binary.BigEndian.PutUint16(data[18:], 12) // coverageOffset -> abs 28
	binary.BigEndian.PutUint16(data[20:], 0)  // backtrackCount
	binary.BigEndian.PutUint16(data[22:], 0)  // lookaheadCount
	binary.BigEndian.PutUint16(data[24:], 1)  // substCount
	binary.BigEndian.PutUint16(data[26:], 1)  // substitute[0] = glyph 1 (identity!)
	binary.BigEndian.PutUint16(data[28:], 1)  // coverage format 1
	binary.BigEndian.PutUint16(data[30:], 1)  // glyphCount = 1
	binary.BigEndian.PutUint16(data[32:], 1)  // glyph[0] = 1

	gsub := &GSUB{}
	lookup, err := parseGSUBLookup(data, 0, gsub)
	if err != nil {
		t.Fatalf("parseGSUBLookup: %v", err)
	}
	if lookup.Type != GSUBTypeReverseChainSingle {
		t.Fatalf("lookup.Type = %d, want %d", lookup.Type, GSUBTypeReverseChainSingle)
	}
	gsub.lookups = []*GSUBLookup{lookup}

	// Applying identity ReverseChainSingleSubst must terminate cleanly.
	buf := NewBuffer()
	buf.Info = []GlyphInfo{{GlyphID: 1, Mask: MaskGlobal}}
	buf.Pos = make([]GlyphPos, 1)
	gsub.applyLookupWithMap(0, buf, nil, nil, &LookupMap{Mask: MaskGlobal})
}

func TestDEP02ExponentialRecursiveContextLookupBounded(t *testing.T) {
	// Self-recursive GPOS ContextPos calling itself twice per invocation.
	// Without opsLeft budget this would run 2^64 iterations.
	buf := NewBuffer()
	buf.Info = []GlyphInfo{{GlyphID: 1, Mask: MaskGlobal}}
	buf.Pos = make([]GlyphPos, 1)

	calls := 0
	ctx := NewOTApplyContext(TableGPOS, buf, nil, nil)
	ctx.MatchPositions = []int{0}
	records := []GPOSLookupRecord{{SequenceIndex: 0, LookupIndex: 0}, {SequenceIndex: 0, LookupIndex: 0}}
	ctx.RecurseFunc = func(c *OTApplyContext, _ int) bool {
		calls++
		c.MatchPositions = []int{0}
		c.applyLookupGPOS(records, 1)
		return true
	}
	ctx.applyLookupGPOS(records, 1)
	if calls == 0 || calls > 20000 {
		t.Fatalf("unexpected recursive call count = %d (want bounded <= 20000)", calls)
	}
}
