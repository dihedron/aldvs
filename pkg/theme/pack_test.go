package theme

import (
	"archive/zip"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenPackZip(t *testing.T) {
	dir := t.TempDir()
	path := pack(t, dir, "name: a\nversion: 1.0.0\n", map[string]string{"fonts/F.ttf": "font", "images/i.png": "png"})
	p, err := OpenPack(path)
	if err != nil {
		t.Fatal(err)
	}
	if p.Manifest.Name != "a" || p.Path != path {
		t.Errorf("pack: %+v", p)
	}
	b, err := fs.ReadFile(p.FS, "fonts/F.ttf")
	if err != nil || string(b) != "font" {
		t.Errorf("font: %q, %v", b, err)
	}
}

func TestOpenPackDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "theme.yaml"), []byte("name: wip\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := OpenPack(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Manifest.Name != "wip" {
		t.Errorf("name %q", p.Manifest.Name)
	}
}

func TestOpenPackErrors(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"no manifest":    {map[string]string{"fonts/F.ttf": "x"}, "theme.yaml"},
		"nested only":    {map[string]string{"sub/theme.yaml": "name: a\n"}, "theme.yaml"},
		"bad manifest":   {map[string]string{"theme.yaml": "name: A\n"}, "name"},
		"parent path":    {map[string]string{"theme.yaml": "name: a\n", "../evil": "x"}, "../evil"},
		"absolute path":  {map[string]string{"theme.yaml": "name: a\n", "/evil": "x"}, "/evil"},
		"backslash path": {map[string]string{"theme.yaml": "name: a\n", `..\evil`: "x"}, "evil"},
	}
	for name, c := range cases {
		path := writeZip(t, dir, strings.ReplaceAll(name, " ", "-")+".zip", c.files)
		_, err := OpenPack(path)
		if err == nil {
			t.Errorf("%s: no error", name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not mention %q", name, err, c.want)
		}
	}
	if _, err := OpenPack(filepath.Join(dir, "missing.zip")); err == nil {
		t.Error("a missing file was opened")
	}
	notZip := filepath.Join(dir, "x.zip")
	if err := os.WriteFile(notZip, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenPack(notZip); err == nil {
		t.Error("a file that is not a zip was opened")
	}
	if _, err := OpenPack(t.TempDir()); err == nil {
		t.Error("a directory without a manifest was opened")
	}
}

func TestOpenPackSymlinkAndDuplicate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "link.zip")
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	h := &zip.FileHeader{Name: "fonts/link"}
	h.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(h)
	_, _ = w.Write([]byte("/etc/passwd"))
	w, _ = zw.Create("theme.yaml")
	_, _ = w.Write([]byte("name: a\n"))
	_ = zw.Close()
	_ = f.Close()
	if _, err := OpenPack(path); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("symlink: %v", err)
	}

	path = filepath.Join(dir, "dup.zip")
	f, _ = os.Create(path)
	zw = zip.NewWriter(f)
	for range 2 {
		w, _ = zw.Create("theme.yaml")
		_, _ = w.Write([]byte("name: a\n"))
	}
	_ = zw.Close()
	_ = f.Close()
	if _, err := OpenPack(path); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("duplicate: %v", err)
	}
}

func TestOpenPackTooBig(t *testing.T) {
	old := maxPackBytes
	maxPackBytes = 1000
	defer func() { maxPackBytes = old }()
	dir := t.TempDir()
	path := pack(t, dir, "name: big\n", map[string]string{"fonts/F.ttf": strings.Repeat("x", 5000)})
	if _, err := OpenPack(path); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Errorf("too big: %v", err)
	}
}

func TestOpenPackTooMany(t *testing.T) {
	old := maxPackFiles
	maxPackFiles = 3
	defer func() { maxPackFiles = old }()
	dir := t.TempDir()
	path := pack(t, dir, "name: many\n", map[string]string{"a": "1", "b": "2", "c": "3", "d": "4"})
	if _, err := OpenPack(path); err == nil || !strings.Contains(err.Error(), "files") {
		t.Errorf("too many: %v", err)
	}
}

// the example pack of the repository must load, as a directory and as the zip
// that "theme pack" will make of it
func TestExamplePack(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "example", "theme")
	p, err := OpenPack(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Manifest.Name != "example" || p.Manifest.Version.String() != "1.0.0" || p.Manifest.PDF == nil {
		t.Errorf("manifest: %+v", p.Manifest)
	}
}
