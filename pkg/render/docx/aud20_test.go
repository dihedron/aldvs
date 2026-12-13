package docx

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"
)

func TestMtextZeroAllocs(t *testing.T) {
	node := &mnode{name: "mi", text: "x"}
	if got := mtext(node); got != "x" {
		t.Fatalf("mtext = %q, want x", got)
	}
	if got := mtext(&mnode{name: "mtext", text: "a\u2061b\u200b"}); got != "ab" {
		t.Fatalf("mtext stripped = %q, want ab", got)
	}
	allocs := testing.AllocsPerRun(100, func() {
		_ = mtext(node)
	})
	if allocs != 0 {
		t.Fatalf("mtext allocated %.1f times per run, want 0", allocs)
	}
}

func TestPackBinaryPart(t *testing.T) {
	raw := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	var buf bytes.Buffer
	if err := pack(&buf, []part{{name: "word/media/img.png", data: raw}}, time.Unix(0, 0).UTC()); err != nil {
		t.Fatalf("pack: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("zip.NewReader: %v (files=%d)", err, len(zr.File))
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = rc.Close() }()
	var got bytes.Buffer
	if _, err := got.ReadFrom(rc); err != nil {
		t.Fatalf("ReadFrom: %v", err)
	}
	if !bytes.Equal(got.Bytes(), raw) {
		t.Fatalf("zipped bytes = %x, want %x", got.Bytes(), raw)
	}
}
