package theme

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPackRoundTrip(t *testing.T) {
	p := packOf(t, "t", map[string][]byte{
		"theme.yaml": []byte("name: t\nversion: 1.0.0\n"), "fonts/a.ttf": []byte("f"), "images/x.png": []byte("i"), "README": []byte("stray"),
	})
	var a, b bytes.Buffer
	if err := p.WriteZip(&a); err != nil {
		t.Fatal(err)
	}
	_ = p.WriteZip(&b)
	if !bytes.Equal(a.Bytes(), b.Bytes()) {
		t.Error("the zip is not reproducible")
	}
	zp := filepath.Join(t.TempDir(), "t-1.0.0.zip")
	if err := os.WriteFile(zp, a.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	q, err := OpenPack(zp)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "out")
	if err := q.Extract(dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "fonts", "a.ttf")); string(got) != "f" {
		t.Errorf("font = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "README")); err == nil {
		t.Error("a stray file was packed")
	}
	if err := q.Extract(dir); err == nil {
		t.Error("an existing directory was written over")
	}
}
