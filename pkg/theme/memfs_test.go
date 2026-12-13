package theme

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestMapFS(t *testing.T) {
	files := map[string][]byte{
		"theme.yaml":       []byte("name: demo\n"),
		"styles/main.css":  []byte("body{}"),
		"images/a/pic.png": []byte("png"),
	}
	fsys := MapFS(files)
	if err := fstest.TestFS(fsys, "theme.yaml", "styles/main.css", "images/a/pic.png"); err != nil {
		t.Fatalf("fstest.TestFS: %v", err)
	}

	b, err := fs.ReadFile(fsys, "styles/main.css")
	if err != nil || string(b) != "body{}" {
		t.Fatalf("ReadFile = %q, %v", b, err)
	}
	// Mutating the returned slice must not mutate the map entry.
	b[0] = 'X'
	if string(files["styles/main.css"]) != "body{}" {
		t.Fatal("ReadFile returned aliased slice")
	}

	if _, err := fsys.Open("../escape"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("Open(../escape) = %v, want ErrInvalid", err)
	}
	if _, err := fs.Stat(fsys, "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Stat(missing) = %v, want ErrNotExist", err)
	}
	if _, err := fs.ReadDir(fsys, "theme.yaml"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("ReadDir(file) = %v, want ErrInvalid", err)
	}
	if _, err := fs.ReadFile(fsys, "styles"); !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("ReadFile(dir) = %v, want ErrInvalid", err)
	}
}

func TestMapFSEmpty(t *testing.T) {
	fsys := MapFS(nil)
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil || len(entries) != 0 {
		t.Fatalf("ReadDir(.) on empty MapFS = %v, %v", entries, err)
	}
	if _, err := fsys.Open("theme.yaml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open(theme.yaml) = %v, want ErrNotExist", err)
	}
}

func TestPackFromFiles(t *testing.T) {
	p, err := PackFromFiles(map[string][]byte{
		"theme.yaml": []byte("name: minimal\nversion: 1.0.0\n"),
	}, "in-memory")
	if err != nil {
		t.Fatalf("PackFromFiles: %v", err)
	}
	if p.Manifest.Name != "minimal" || p.Path != "in-memory" {
		t.Fatalf("unexpected pack: name=%q path=%q", p.Manifest.Name, p.Path)
	}
	got, err := p.Files()
	if err != nil || len(got) != 1 || string(got["theme.yaml"]) == "" {
		t.Fatalf("Pack.Files() = %v, %v", got, err)
	}
}
