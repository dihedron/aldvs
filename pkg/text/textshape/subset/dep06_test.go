package subset

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

func TestDEP06LayoutAliasingAndLookupListBounds(t *testing.T) {
	// GSUB v1.0 with 500 Script records all pointing to the same Script table
	// (with 500 LangSys records all pointing to the same LangSys table with
	// 500 feature indices), plus a truncated LookupList declaring 65535 lookups.
	// Without offset memoization this would allocate 500*500*500 entries (~250 MB).
	const n = 500
	scriptListOff := 10
	scriptListSize := 2 + n*6
	scriptOff := scriptListOff + scriptListSize
	scriptSize := 4 + n*6
	langSysOff := scriptOff + scriptSize
	langSysSize := 6 + n*2
	lookupListOff := langSysOff + langSysSize
	data := make([]byte, lookupListOff+2) // truncated LookupList (only count, no offsets)

	binary.BigEndian.PutUint32(data[0:], 0x00010000)
	binary.BigEndian.PutUint16(data[4:], uint16(scriptListOff))
	binary.BigEndian.PutUint16(data[6:], 0)
	binary.BigEndian.PutUint16(data[8:], uint16(lookupListOff))

	binary.BigEndian.PutUint16(data[scriptListOff:], n)
	for i := range n {
		rec := scriptListOff + 2 + i*6
		binary.BigEndian.PutUint32(data[rec:], uint32(ot.MakeTag('l', 'a', 't', 'n')))
		binary.BigEndian.PutUint16(data[rec+4:], uint16(scriptOff-scriptListOff))
	}
	binary.BigEndian.PutUint16(data[scriptOff:], 0)
	binary.BigEndian.PutUint16(data[scriptOff+2:], n)
	for i := range n {
		rec := scriptOff + 4 + i*6
		binary.BigEndian.PutUint32(data[rec:], uint32(ot.MakeTag('d', 'f', 'l', 't')))
		binary.BigEndian.PutUint16(data[rec+4:], uint16(langSysOff-scriptOff))
	}
	binary.BigEndian.PutUint16(data[langSysOff+2:], 0xFFFF)
	binary.BigEndian.PutUint16(data[langSysOff+4:], n)
	binary.BigEndian.PutUint16(data[lookupListOff:], 65535) // truncated

	tbl := parseLayoutTable(ot.TagGSUB, data)
	if tbl == nil {
		t.Fatal("expected memoized layout table to parse without blowing budget")
	}
	if tbl.lookupCount != 0 {
		t.Fatalf("expected truncated LookupList to be ignored, got lookupCount=%d", tbl.lookupCount)
	}
}

func TestDEP06ZeroAxisFvarWithAvarNoPanic(t *testing.T) {
	// fvar with 0 axes + avar with 1 axis segment.
	fvarData := make([]byte, 16)
	binary.BigEndian.PutUint16(fvarData[0:], 1)   // major
	binary.BigEndian.PutUint16(fvarData[4:], 16)  // axesArrayOffset
	binary.BigEndian.PutUint16(fvarData[6:], 2)   // reserved
	binary.BigEndian.PutUint16(fvarData[8:], 0)   // axisCount = 0
	binary.BigEndian.PutUint16(fvarData[10:], 20) // axisSize = 20
	binary.BigEndian.PutUint16(fvarData[12:], 0)  // instanceCount = 0
	binary.BigEndian.PutUint16(fvarData[14:], 4)  // instanceSize = 4
	fvar, err := ot.ParseFvar(fvarData)
	if err != nil {
		t.Fatalf("ParseFvar: %v", err)
	}

	avarData := make([]byte, 12)
	binary.BigEndian.PutUint16(avarData[0:], 1) // major
	binary.BigEndian.PutUint16(avarData[6:], 1) // axisCount = 1
	avar, err := ot.ParseAvar(avarData)
	if err != nil {
		t.Fatalf("ParseAvar: %v", err)
	}

	p := &Plan{
		input: NewInput(),
		fvar:  fvar,
		avar:  avar,
	}
	p.input.axesLocation[ot.MakeTag('w', 'g', 'h', 't')] = AxisRange{Min: 500, Default: 500, Max: 500}
	if err := p.normalizeAxesLocation(); err != nil {
		t.Fatalf("normalizeAxesLocation: %v", err)
	}
}

func TestDEP06CFF2BlendFloatOverflowNoPanic(t *testing.T) {
	// Private DICT operator (StdHW=10) containing BCD float 1e30 followed by blend (op 23).
	// BCD opcode 30: nibbles 1, E(0xB), 3, 0, end(0xF) -> 0x1B, 0x30, 0xFF.
	ops := []ot.DictOp{{Op: 10, Data: []byte{139, 30, 0x1B, 0x30, 0xFF, cff2OpBlend, 10}}}
	if _, err := instanceCFF2PrivateDict(ops, nil, nil, false, nil); err == nil {
		t.Fatal("expected error for overflow BCD float in CFF2 Private DICT blend")
	}

	// CharString processBlend with NaN and huge float on stack.
	for _, bad := range []float64{math.NaN(), math.Inf(1), 1e30} {
		fl := &cff2Flattener{
			c:     &ot.CFF2{},
			stack: []float64{1, 2, bad},
			blend: make([]cff2BlendArg, 3),
		}
		if err := fl.processBlend(); err == nil {
			t.Fatalf("expected error from processBlend for %v", bad)
		}
	}
}

func TestDEP06CIDCFFEmptyFDArrayNoPanic(t *testing.T) {
	p := &Plan{
		input:           NewInput(),
		cff:             &ot.CFF{IsCID: true},
		glyphSet:        map[ot.GlyphID]bool{},
		numOutputGlyphs: 0,
	}
	if _, err := p.subsetCFF(); err == nil {
		t.Fatal("expected error for CID CFF with empty FDArray")
	}
}
