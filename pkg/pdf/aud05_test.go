package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
	"testing"
)

func pngChunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(data)))
	b.WriteString(typ)
	b.Write(data)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(typ))
	_, _ = crc.Write(data)
	_ = binary.Write(&b, binary.BigEndian, crc.Sum32())
	return b.Bytes()
}

func TestAUD05PNGZlibBombRejected(t *testing.T) {
	// 1x1 8-bit RGBA PNG expects exactly (1 + 4*1) * 1 = 5 inflated bytes,
	// but IDAT inflates to 256 KiB of zeros.
	var ihdr bytes.Buffer
	_ = binary.Write(&ihdr, binary.BigEndian, uint32(1)) // width
	_ = binary.Write(&ihdr, binary.BigEndian, uint32(1)) // height
	ihdr.Write([]byte{8, 6, 0, 0, 0})                    // 8-bit RGBA

	var zbuf bytes.Buffer
	zw := zlib.NewWriter(&zbuf)
	_, _ = zw.Write(make([]byte, 256*1024))
	_ = zw.Close()

	var png bytes.Buffer
	png.Write([]byte{137, 'P', 'N', 'G', 13, 10, 26, 10})
	png.Write(pngChunk("IHDR", ihdr.Bytes()))
	png.Write(pngChunk("IDAT", zbuf.Bytes()))
	png.Write(pngChunk("IEND", nil))

	var out bytes.Buffer
	pw := NewPDFWriter(&out)
	if _, err := pw.LoadImageFromReader(bytes.NewReader(png.Bytes()), "/MediaBox", 1); err == nil {
		t.Fatal("expected error for PNG with oversized inflated IDAT stream")
	}
}
