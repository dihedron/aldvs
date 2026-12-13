package pdfdisassembler

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"testing"
)

func TestAUD06XrefStreamWOverflowDoesNotPanic(t *testing.T) {
	var z bytes.Buffer
	zw := zlib.NewWriter(&z)
	_, _ = zw.Write([]byte{1, 0, 0})
	_ = zw.Close()

	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.5\n")
	off := pdf.Len()
	fmt.Fprintf(&pdf, "1 0 obj\n<< /Type /XRef /Size 2 /W [ 1 9223372036854775807 9223372036854775807 ] /Filter /FlateDecode /Length %d >>\nstream\n", z.Len())
	pdf.Write(z.Bytes())
	pdf.WriteString("\nendstream\nendobj\n")
	fmt.Fprintf(&pdf, "startxref\n%d\n%%%%EOF\n", off)

	r := &Reader{buf: pdf.Bytes(), MaxStreamSize: DefaultMaxStreamSize, xref: map[Reference]xrefEntry{}}
	if _, err := r.readXrefStreamAt(int64(off)); err == nil {
		t.Fatal("expected error for overflowing xref /W array")
	}
	// Open may fall back to rebuilding xref, and must not panic.
	_, _ = Open(bytes.NewReader(pdf.Bytes()))
}
