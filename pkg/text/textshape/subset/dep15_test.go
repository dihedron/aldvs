package subset

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/dihedron/aldvs/pkg/text/textshape/ot"
)

func TestDEP15PlanExecuteConcurrentRace(t *testing.T) {
	fontPath := filepath.Join("..", "..", "..", "..", "testdata", "fonts", "NotoSans-Regular.ttf")
	data, err := os.ReadFile(fontPath)
	if err != nil {
		t.Fatalf("read test font: %v", err)
	}
	font, err := ot.ParseFont(data, 0)
	if err != nil {
		t.Fatalf("parse test font: %v", err)
	}
	input := NewInput()
	input.AddString("Hello, concurrent subsetting!")
	plan, err := CreatePlan(font, input)
	if err != nil {
		t.Fatalf("CreatePlan: %v", err)
	}

	want, err := plan.Execute()
	if err != nil {
		t.Fatalf("initial Execute: %v", err)
	}

	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := plan.Execute()
			if err != nil {
				errs <- err
				return
			}
			if !bytes.Equal(got, want) {
				errs <- errMismatch
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent Execute failed: %v", err)
	}
}

var errMismatch = &mismatchErr{}

type mismatchErr struct{}

func (*mismatchErr) Error() string { return "concurrent Execute output differed" }

func TestDEP15CmapFormat4OverflowFallsBackToFormat12(t *testing.T) {
	// 8500 non-contiguous BMP codepoints -> 8501 segments -> format 4 length > 65535.
	p := &Plan{
		cmap:       &ot.Cmap{},
		unicodeMap: make(map[rune]ot.GlyphID, 8500),
	}
	mappings := make([]cmapMapping, 0, 8500)
	for i := 0; i < 8500; i++ {
		cp := rune(0x0100 + i*2)
		gid := ot.GlyphID(i + 1)
		p.unicodeMap[cp] = gid
		mappings = append(mappings, cmapMapping{cp: cp, gid: gid})
	}
	if got := p.buildCmapFormat4(mappings); got != nil {
		t.Fatalf("expected nil from buildCmapFormat4 on overflow, got %d bytes", len(got))
	}

	builder := NewFontBuilder()
	if err := p.subsetCmap(builder); err != nil {
		t.Fatalf("subsetCmap: %v", err)
	}
	cmapBytes, ok := builder.tables[ot.TagCmap]
	if !ok || len(cmapBytes) == 0 {
		t.Fatalf("subsetCmap produced no cmap table")
	}
	parsed, err := ot.ParseCmap(cmapBytes)
	if err != nil {
		t.Fatalf("ParseCmap on fallback format 12: %v", err)
	}
	for _, cp := range []rune{0x0100, 0x0100 + 4000*2, 0x0100 + 8499*2} {
		gid, found := parsed.Lookup(ot.Codepoint(cp))
		if !found || gid != p.unicodeMap[cp] {
			t.Fatalf("Lookup(U+%04X) = (%d, %v), want (%d, true)", cp, gid, found, p.unicodeMap[cp])
		}
	}
}

func TestDEP15PrivateDictOver32767(t *testing.T) {
	// Small size stays 3-byte int2; > 32767 promotes to 5-byte int4.
	small := appendCFFDictSize(nil, 100)
	if len(small) != 3 || small[0] != 28 {
		t.Fatalf("small size encoding = %x, want 3-byte int2", small)
	}
	large := appendCFFDictSize(nil, 40000)
	if len(large) != 5 || large[0] != 29 {
		t.Fatalf("large size encoding = %x, want 5-byte int4", large)
	}
	v, n, ok := parseDictNumber(large)
	if !ok || n != 5 || int(v) != 40000 {
		t.Fatalf("parseDictNumber(large) = (%v, %d, %v), want (40000, 5, true)", v, n, ok)
	}

	// Private DICT > 32767 bytes with Subrs op encodes exact positive self-length.
	bigOp := ot.DictOp{Op: 10, Data: bytes.Repeat([]byte{0x8B}, 33000)}
	subrsOp := ot.DictOp{Op: cffOpSubrs}

	pl := &cff1Plan{
		fds: []cff1FD{{
			private:    []ot.DictOp{bigOp, subrsOp},
			localSubrs: [][]byte{{0x0B}},
		}},
	}
	d1 := pl.privateDictBytes(0)
	if len(d1) != 33006 {
		t.Fatalf("cff1 privateDictBytes len = %d, want 33006", len(d1))
	}
	subOff1, _, ok := parseDictNumber(d1[33000:])
	if !ok || int(subOff1) != len(d1) {
		t.Fatalf("cff1 Subrs offset = %v (ok=%v), want %d", subOff1, ok, len(d1))
	}

	d2 := cff2PrivateDictBytes([]ot.DictOp{bigOp, {Op: cff2OpSubrs}}, true)
	if len(d2) != 33006 {
		t.Fatalf("cff2PrivateDictBytes len = %d, want 33006", len(d2))
	}
	subOff2, _, ok := parseDictNumber(d2[33000:])
	if !ok || int(subOff2) != len(d2) {
		t.Fatalf("cff2 Subrs offset = %v (ok=%v), want %d", subOff2, ok, len(d2))
	}
}

func TestDEP15CFF2DowngradeLimits(t *testing.T) {
	p := &Plan{
		cff2:            &ot.CFF2{},
		numOutputGlyphs: 10,
	}
	// > 255 Font DICTs cannot fit in CFF1 FDSelect format 3.
	tooManyFDs := make([]int, 256)
	if _, err := p.serializeCFF2ToCFF1(tooManyFDs, []byte{4}, nil, nil, nil); err == nil {
		t.Fatalf("expected error for > 255 Font DICTs on CFF2->CFF1 downgrade")
	}
	// > 65535 glyphs cannot fit in CFF1.
	p.numOutputGlyphs = 0x10000
	if _, err := p.serializeCFF2ToCFF1([]int{0}, nil, nil, nil, nil); err == nil {
		t.Fatalf("expected error for > 65535 glyphs on CFF2->CFF1 downgrade")
	}
}

func TestDEP15Composite24BitGID(t *testing.T) {
	// 10-byte glyph header (numContours = -1) + 1 composite record with 24-bit GID
	// (0x001234 -> 3 bytes [0x00, 0x12, 0x34]; a broken 16-bit read would yield 0x0012)
	// and byte XY offsets (tx=12, ty=-7).
	flags := uint16(compositeGIDIs24Bit | compositeArgsAreXYValues)
	gid24 := uint32(0x001234)
	glyph := make([]byte, glyphHeaderSize+7)
	binary.BigEndian.PutUint16(glyph[0:], 0xFFFF) // numContours = -1
	binary.BigEndian.PutUint16(glyph[glyphHeaderSize:], flags)
	glyph[glyphHeaderSize+2] = byte(gid24 >> 16)
	glyph[glyphHeaderSize+3] = byte(gid24 >> 8)
	glyph[glyphHeaderSize+4] = byte(gid24)
	ty := int8(-7)
	glyph[glyphHeaderSize+5] = 12
	glyph[glyphHeaderSize+6] = byte(ty)

	rec := compositeRecord{b: glyph, off: glyphHeaderSize}
	if got := rec.gid(); uint32(got) != gid24 {
		t.Fatalf("gid() = 0x%x, want 0x%x", uint32(got), gid24)
	}
	if got := rec.argsOffset(); got != glyphHeaderSize+5 {
		t.Fatalf("argsOffset() = %d, want %d", got, glyphHeaderSize+5)
	}
	_, trans := rec.transformation()
	if trans.X != 12 || trans.Y != -7 {
		t.Fatalf("transformation() = (%v, %v), want (12, -7)", trans.X, trans.Y)
	}

	// Recompile with deltas that require promoting int8 args to int16 words.
	pts := []ot.ContourPoint{
		{X: 300, Y: -400},
		{}, {}, {}, {}, // 4 phantom points
	}
	compiled, ok := compileCompositeWithDeltas(glyph, pts)
	if !ok {
		t.Fatalf("compileCompositeWithDeltas returned false")
	}
	outRec := compositeRecord{b: compiled, off: 0}
	if uint32(outRec.gid()) != gid24 {
		t.Fatalf("compiled 24-bit gid = 0x%x, want 0x%x", uint32(outRec.gid()), gid24)
	}
	_, outTrans := outRec.transformation()
	if outTrans.X != 300 || outTrans.Y != -400 {
		t.Fatalf("compiled transformation = (%v, %v), want (300, -400)", outTrans.X, outTrans.Y)
	}
}

func TestDEP15STATOffsetOverflow(t *testing.T) {
	// Input STAT has 2 records with valid uint16 offsets (4 and 16):
	// record 0 is 12 bytes (format 1), record 1 is 65532 bytes (format 4).
	// subsetSTAT packs unique values in reverse order, placing record 1 at
	// offset 4 and record 0 at 4+65532 = 65536 (> 0xFFFF), which must return
	// nil instead of truncating the uint16 offset to 0.
	const bigAxisCount = 10921
	bigRecSize := 8 + bigAxisCount*6 // 65534 bytes -> offset 4+65534 = 65538 > 0xFFFF
	smallRecSize := 12               // format 1
	stat2 := make([]byte, 20+8+4+smallRecSize+bigRecSize)
	binary.BigEndian.PutUint16(stat2[0:], 1)
	binary.BigEndian.PutUint16(stat2[2:], 2)
	binary.BigEndian.PutUint16(stat2[4:], 8)
	binary.BigEndian.PutUint16(stat2[6:], 1)
	binary.BigEndian.PutUint32(stat2[8:], 20)
	binary.BigEndian.PutUint16(stat2[12:], 2) // axisValueCount = 2
	binary.BigEndian.PutUint32(stat2[14:], 28)
	binary.BigEndian.PutUint16(stat2[18:], 2)
	copy(stat2[20:24], "wght")
	// Offsets relative to 28: record 0 at 4, record 1 at 4+12=16 (both valid uint16).
	binary.BigEndian.PutUint16(stat2[28:], 4)
	binary.BigEndian.PutUint16(stat2[30:], 4+uint16(smallRecSize))
	// Record 0: format 1 (12 bytes)
	binary.BigEndian.PutUint16(stat2[32:], 1)
	binary.BigEndian.PutUint16(stat2[34:], 0)
	// Record 1: format 4 (65532 bytes)
	rec1 := stat2[32+smallRecSize:]
	binary.BigEndian.PutUint16(rec1[0:], 4)
	binary.BigEndian.PutUint16(rec1[2:], bigAxisCount)

	fb := NewFontBuilder()
	fb.AddTable(ot.TagSTAT, stat2)
	sfnt, err := fb.Build()
	if err != nil {
		t.Fatalf("build synthetic font: %v", err)
	}
	font, err := ot.ParseFont(sfnt, 0)
	if err != nil {
		t.Fatalf("parse synthetic font: %v", err)
	}
	p := &Plan{source: font}
	if out := p.subsetSTAT(); out != nil {
		t.Fatalf("expected nil from subsetSTAT on > 0xFFFF offset, got %d bytes", len(out))
	}
}
