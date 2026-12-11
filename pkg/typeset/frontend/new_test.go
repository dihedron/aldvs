package frontend

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestNewClosesItsFile(t *testing.T) {
	fn := filepath.Join(t.TempDir(), "out.pdf")
	fe, err := New(fn)
	if err != nil {
		t.Fatal(err)
	}
	fe.Doc.NewPage().Shipout()
	if err := fe.Finish(); err != nil {
		t.Fatal(err)
	}
	if fe.file != nil {
		t.Fatal("Finish leaves the file open")
	}
	b, err := os.ReadFile(fn)
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF")) || !bytes.Contains(b, []byte("%%EOF")) {
		t.Fatalf("not a whole PDF: %v %q", err, b[:min(len(b), 8)])
	}
	if _, err := New(filepath.Join(t.TempDir(), "no", "dir.pdf")); err == nil {
		t.Fatal("a file that cannot be created is an error")
	}
}
