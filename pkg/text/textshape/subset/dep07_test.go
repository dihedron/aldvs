package subset

import (
	"encoding/binary"
	"testing"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

func TestDEP07VarStoreTruncatedAndInvalidBounds(t *testing.T) {
	// 8-byte ItemVariationStore claiming 100 VarData subtables must report 0.
	store := make([]byte, 8)
	binary.BigEndian.PutUint16(store[0:], 1)
	binary.BigEndian.PutUint16(store[6:], 100)
	if got := varStoreSubtableCount(store); got != 0 {
		t.Fatalf("varStoreSubtableCount(truncated) = %d, want 0", got)
	}
	if varStoreHasDeltaSet(store, 0) {
		t.Fatal("expected varStoreHasDeltaSet to be false on truncated store")
	}

	// Store with 1 VarData offset pointing to a 4-byte truncated VarData (itemCount=5,
	// missing regionIndexCount): varStoreHasDeltaSet must return false.
	store2 := make([]byte, 16)
	binary.BigEndian.PutUint16(store2[0:], 1)
	binary.BigEndian.PutUint16(store2[6:], 1)  // 1 VarData
	binary.BigEndian.PutUint32(store2[8:], 12) // offset 12 (only 4 bytes left)
	binary.BigEndian.PutUint16(store2[12:], 5) // itemCount = 5
	if varStoreHasDeltaSet(store2, 0) {
		t.Fatal("expected varStoreHasDeltaSet to reject truncated VarData")
	}

	// addTuple with itemCount == 0 must not panic.
	iv := &itemVariations{vars: make([]tupleVariations, 1)}
	iv.addTuple(0, nil, 0, 10, 0)
	iv.addTuple(-1, nil, 0, 10, 1)
	iv.addTuple(0, nil, -1, 10, 1)
	if len(iv.vars[0].tupleVars) != 0 {
		t.Fatalf("expected invalid addTuple calls to be ignored")
	}
}

func TestDEP07GvarZeroSharedTuplesOffsetNoOOM(t *testing.T) {
	// 24-byte gvar with sharedTuplesOffset == 0, axisCount = 65535,
	// sharedTupleCount = 65535. Previously attempted an 8.5 GB allocation.
	gvar := make([]byte, 24)
	binary.BigEndian.PutUint16(gvar[0:], 1)     // major
	binary.BigEndian.PutUint16(gvar[4:], 65535) // axisCount
	binary.BigEndian.PutUint16(gvar[6:], 65535) // sharedTupleCount
	binary.BigEndian.PutUint32(gvar[8:], 0)     // sharedTuplesOffset = 0
	binary.BigEndian.PutUint16(gvar[12:], 1)    // glyphCount = 1
	binary.BigEndian.PutUint16(gvar[14:], 0)    // short offsets
	binary.BigEndian.PutUint32(gvar[16:], 24)   // glyphVariationDataArrayOffset
	binary.BigEndian.PutUint16(gvar[20:], 0)
	binary.BigEndian.PutUint16(gvar[22:], 0)

	// Minimal font stub with 1 glyph.
	p := &Plan{
		input:  NewInput(),
		source: &ot.Font{},
	}
	// instantiateGvar returns nil cleanly (no glyphs/glyf) without allocating 8.5 GB.
	_ = p.instantiateGvar(gvar)
}

func TestDEP07CompositeClosureLinearWorklist(t *testing.T) {
	// Build a chain of 500 nested composites: glyph i -> glyph i+1.
	const n = 500
	glyfData := make([]byte, n*16)
	locaData := make([]byte, (n+1)*4)
	for i := range n {
		off := i * 16
		binary.BigEndian.PutUint32(locaData[i*4:], uint32(off))
		if i+1 < n {
			binary.BigEndian.PutUint16(glyfData[off:], 0xFFFF) // composite
			binary.BigEndian.PutUint16(glyfData[off+10:], 0)   // flags
			binary.BigEndian.PutUint16(glyfData[off+12:], uint16(i+1))
		}
	}
	binary.BigEndian.PutUint32(locaData[n*4:], uint32(len(glyfData)))
	loca, err := ot.ParseLoca(locaData, n, 1)
	if err != nil {
		t.Fatalf("ParseLoca: %v", err)
	}
	glyf, err := ot.ParseGlyf(glyfData, loca)
	if err != nil {
		t.Fatalf("ParseGlyf: %v", err)
	}
	p := &Plan{
		glyf:     glyf,
		glyphSet: map[ot.GlyphID]bool{0: true},
	}
	p.computeCompositeGlyphClosure()
	if len(p.glyphSet) != n {
		t.Fatalf("closure size = %d, want %d", len(p.glyphSet), n)
	}
}
