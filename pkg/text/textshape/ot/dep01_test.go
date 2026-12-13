package ot

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"testing"
)

func TestDEP01PairPosFormat2ZeroValueFormatNoOOM(t *testing.T) {
	// Craft a minimal 28-byte PairPos Format 2 subtable with valueFormat1=0,
	// valueFormat2=0, class1Count=65535, class2Count=65535. Previously this
	// passed matrixSize==0 and tried to allocate 65535*65535*32B (~137 GB).
	data := make([]byte, 28)
	binary.BigEndian.PutUint16(data[0:], 2)      // format = 2
	binary.BigEndian.PutUint16(data[2:], 16)     // coverageOffset
	binary.BigEndian.PutUint16(data[4:], 0)      // valueFormat1 = 0
	binary.BigEndian.PutUint16(data[6:], 0)      // valueFormat2 = 0
	binary.BigEndian.PutUint16(data[8:], 22)     // classDef1Offset
	binary.BigEndian.PutUint16(data[10:], 22)    // classDef2Offset
	binary.BigEndian.PutUint16(data[12:], 65535) // class1Count
	binary.BigEndian.PutUint16(data[14:], 65535) // class2Count
	// Coverage format 1 covering glyph 1 at offset 16 (6 bytes)
	binary.BigEndian.PutUint16(data[16:], 1)
	binary.BigEndian.PutUint16(data[18:], 1)
	binary.BigEndian.PutUint16(data[20:], 1)
	// ClassDef format 2 (0 ranges) at offset 22 (4 bytes)
	binary.BigEndian.PutUint16(data[22:], 2)
	binary.BigEndian.PutUint16(data[24:], 0)

	pp, err := parsePairPos(data, 0)
	if err != nil {
		t.Fatalf("parsePairPos returned unexpected error: %v", err)
	}
	if len(pp.classMatrix) != 0 {
		t.Fatalf("expected empty classMatrix when valueFormats are 0, got %d rows", len(pp.classMatrix))
	}

	buf := NewBuffer()
	buf.Info = []GlyphInfo{{GlyphID: 1, Mask: MaskGlobal}, {GlyphID: 2, Mask: MaskGlobal}}
	buf.Pos = make([]GlyphPos, 2)
	ctx := NewOTApplyContext(TableGPOS, buf, nil, nil)
	ctx.FeatureMask = 0
	if !pp.Apply(ctx) {
		t.Fatal("expected PairPos.Apply to succeed without panicking")
	}
}

func TestDEP01SVGGzipBombBounded(t *testing.T) {
	// Compress 17 MiB of zeros (exceeds 16 MiB cap).
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	chunk := make([]byte, 1<<20)
	for range 17 {
		if _, err := gw.Write(chunk); err != nil {
			t.Fatalf("gzip write: %v", err)
		}
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip close: %v", err)
	}
	blob := gzBuf.Bytes()

	// Build SVG table: header (10B) + docList (2B + 12B) + blob.
	table := make([]byte, 10+14+len(blob))
	binary.BigEndian.PutUint16(table[0:], 0)   // version
	binary.BigEndian.PutUint32(table[2:], 10)  // svgDocListOffset
	binary.BigEndian.PutUint16(table[10:], 1)  // numEntries
	binary.BigEndian.PutUint16(table[12:], 1)  // startGlyphID
	binary.BigEndian.PutUint16(table[14:], 1)  // endGlyphID
	binary.BigEndian.PutUint32(table[16:], 14) // docOffset relative to docList
	binary.BigEndian.PutUint32(table[20:], uint32(len(blob)))
	copy(table[24:], blob)

	svg, err := ParseSVG(table)
	if err != nil {
		t.Fatalf("ParseSVG: %v", err)
	}
	if got := svg.GlyphSVG(1); got != nil {
		t.Fatalf("expected nil for oversized gzipped SVG, got %d bytes", len(got))
	}
}

func TestDEP01WOFFReadExactlyNoUpfrontAlloc(t *testing.T) {
	// Claim 64 MiB from a 3-byte reader: must fail fast without allocating 64 MiB.
	if _, err := readExactly(bytes.NewReader([]byte("abc")), maxWOFFSfntSize); err == nil {
		t.Fatal("expected error for truncated stream")
	}
	// Stream longer than declared must fail.
	if _, err := readExactly(bytes.NewReader([]byte("abcd")), 3); err == nil {
		t.Fatal("expected error for oversized stream")
	}
	// Exact length succeeds.
	got, err := readExactly(bytes.NewReader([]byte("abc")), 3)
	if err != nil || string(got) != "abc" {
		t.Fatalf("readExactly = %q, %v", got, err)
	}
}

func TestDEP01CmapFormat13ClampedToUnicode(t *testing.T) {
	f := &cmapFormat13{
		groups: []cmapGroup12{
			{startCharCode: 0x10FFFE, endCharCode: 0xFFFFFFFE, startGlyphID: 5},
		},
	}
	m := map[rune]GlyphID{}
	f.collectMapping(m)
	if len(m) != 2 || m[0x10FFFE] != 5 || m[0x10FFFF] != 5 {
		t.Fatalf("unexpected cmap13 mapping size=%d: %v", len(m), m)
	}
}

func TestDEP01KernShortLengthStopsLoop(t *testing.T) {
	// Microsoft kern with nTables=1000 and subtable length=1 must stop immediately.
	data := make([]byte, 32)
	binary.BigEndian.PutUint16(data[0:], 0)    // version 0
	binary.BigEndian.PutUint16(data[2:], 1000) // nTables
	binary.BigEndian.PutUint16(data[6:], 1)    // length = 1 (< header size 6)
	sts, err := parseKernMicrosoft(data, 100)
	if err != nil {
		t.Fatalf("parseKernMicrosoft: %v", err)
	}
	if len(sts) != 0 {
		t.Fatalf("expected 0 subtables on invalid length < 6, got %d", len(sts))
	}
}

func TestDEP01BufferMaxLenCapsExpansion(t *testing.T) {
	buf := NewBuffer()
	buf.AddCodepoints([]Codepoint{'a'})
	buf.maxLen = 10
	buf.clearOutput()
	for range 100 {
		buf.outputGlyph(1)
	}
	if !buf.lenExceeded || buf.outLen != 10 {
		t.Fatalf("lenExceeded=%v outLen=%d, want true, 10", buf.lenExceeded, buf.outLen)
	}
}
