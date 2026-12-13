package theme

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// MapFS returns a read-only in-memory fs.FS backed by files (keyed by
// slash-separated relative paths). It is safe for concurrent reads as long as
// callers do not mutate the underlying map or byte slices.
func MapFS(files map[string][]byte) fs.FS {
	return memFS(files)
}

// PackFromFiles builds a theme pack from an in-memory map of relative paths to
// file contents. path is used in error messages.
func PackFromFiles(files map[string][]byte, path string) (*Pack, error) {
	return packFromFS(MapFS(files), path)
}

type memFS map[string][]byte

func (m memFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if data, ok := m[name]; ok {
		return &memFile{Reader: bytes.NewReader(data), name: path.Base(name), size: int64(len(data))}, nil
	}
	entries := m.dirEntries(name)
	if name == "." || len(entries) > 0 {
		dirName := path.Base(name)
		if name == "." {
			dirName = "."
		}
		return &memDir{name: dirName, entries: entries}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (m memFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if data, ok := m[name]; ok {
		out := make([]byte, len(data))
		copy(out, data)
		return out, nil
	}
	if name == "." || len(m.dirEntries(name)) > 0 {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrInvalid}
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (m memFS) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	if data, ok := m[name]; ok {
		return memFileInfo{name: path.Base(name), size: int64(len(data))}, nil
	}
	if name == "." || len(m.dirEntries(name)) > 0 {
		dirName := path.Base(name)
		if name == "." {
			dirName = "."
		}
		return memFileInfo{name: dirName, dir: true}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

func (m memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	if _, ok := m[name]; ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	entries := m.dirEntries(name)
	if name != "." && len(entries) == 0 {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	return entries, nil
}

func (m memFS) dirEntries(dir string) []fs.DirEntry {
	prefix := ""
	if dir != "." {
		prefix = dir + "/"
	}
	seen := map[string]memFileInfo{}
	for k, data := range m {
		if !fs.ValidPath(k) {
			continue
		}
		rest, ok := strings.CutPrefix(k, prefix)
		if !ok || rest == "" {
			continue
		}
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			sub := rest[:i]
			if _, exists := seen[sub]; !exists {
				seen[sub] = memFileInfo{name: sub, dir: true}
			}
			continue
		}
		seen[rest] = memFileInfo{name: rest, size: int64(len(data))}
	}
	if len(seen) == 0 {
		return nil
	}
	names := make([]string, 0, len(seen))
	for k := range seen {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]fs.DirEntry, len(names))
	for i, n := range names {
		out[i] = fs.FileInfoToDirEntry(seen[n])
	}
	return out
}

type memFile struct {
	*bytes.Reader
	name string
	size int64
}

func (f *memFile) Stat() (fs.FileInfo, error) {
	return memFileInfo{name: f.name, size: f.size}, nil
}

func (f *memFile) Close() error { return nil }

type memDir struct {
	name    string
	entries []fs.DirEntry
	offset  int
}

func (d *memDir) Stat() (fs.FileInfo, error) {
	return memFileInfo{name: d.name, dir: true}, nil
}

func (d *memDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: fs.ErrInvalid}
}

func (d *memDir) Close() error { return nil }

func (d *memDir) ReadDir(n int) ([]fs.DirEntry, error) {
	rem := len(d.entries) - d.offset
	if n <= 0 {
		out := make([]fs.DirEntry, rem)
		copy(out, d.entries[d.offset:])
		d.offset = len(d.entries)
		return out, nil
	}
	if rem == 0 {
		return nil, io.EOF
	}
	if n > rem {
		n = rem
	}
	out := make([]fs.DirEntry, n)
	copy(out, d.entries[d.offset:d.offset+n])
	d.offset += n
	return out, nil
}

type memFileInfo struct {
	name string
	size int64
	dir  bool
}

func (fi memFileInfo) Name() string { return fi.name }
func (fi memFileInfo) Size() int64  { return fi.size }
func (fi memFileInfo) Mode() fs.FileMode {
	if fi.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (fi memFileInfo) ModTime() time.Time { return time.Time{} }
func (fi memFileInfo) IsDir() bool        { return fi.dir }
func (fi memFileInfo) Sys() any           { return nil }
