package theme

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// readBounded reads name from fsys, failing if it exceeds limit bytes.
func readBounded(fsys fs.FS, name string, limit int64) ([]byte, error) {
	if limit < 0 {
		return nil, fmt.Errorf("%s exceeds the pack size limit", name)
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", name, limit)
	}
	return b, nil
}

// checkZipUncompressed sums entry sizes without uint64 overflow and rejects
// totals above limit.
func checkZipUncompressed(sizes []uint64, limit int64) error {
	if limit < 0 {
		return errors.New("invalid pack size limit")
	}
	capBytes := uint64(limit)
	var total uint64
	for _, s := range sizes {
		if s > capBytes-total {
			return errors.New("the files are larger than " + fmt.Sprint(limit) + " bytes unpacked")
		}
		total += s
	}
	return nil
}

// limitedFS wraps an fs.FS so every opened file refuses to yield more than
// limit bytes, guarding against zip entries with spoofed uncompressed sizes.
type limitedFS struct {
	fs    fs.FS
	limit int64
}

func (l *limitedFS) Open(name string) (fs.File, error) {
	f, err := l.fs.Open(name)
	if err != nil {
		return nil, err
	}
	return &limitedFile{File: f, rem: l.limit, limit: l.limit, name: name}, nil
}

func (l *limitedFS) Stat(name string) (fs.FileInfo, error) {
	return fs.Stat(l.fs, name)
}

func (l *limitedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return fs.ReadDir(l.fs, name)
}

type limitedFile struct {
	fs.File
	rem   int64
	limit int64
	name  string
}

func (f *limitedFile) Read(p []byte) (int, error) {
	if f.rem <= 0 {
		var probe [1]byte
		n, err := f.File.Read(probe[:])
		if n > 0 {
			return 0, fmt.Errorf("%s is larger than %d bytes", f.name, f.limit)
		}
		if err != nil {
			return 0, err
		}
		return 0, io.EOF
	}
	if int64(len(p)) > f.rem {
		p = p[:f.rem]
	}
	n, err := f.File.Read(p)
	f.rem -= int64(n)
	return n, err
}

// openDir loads a directory theme pack through os.Root, rejecting symlinks and
// enforcing maxPackFiles and maxPackBytes without keeping handles open.
func openDir(dirPath string) (fs.FS, error) {
	root, err := os.OpenRoot(filepath.Clean(dirPath))
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	files := map[string][]byte{}
	var total int64
	var walk func(rel string) error
	walk = func(rel string) error {
		var entries []fs.DirEntry
		var f *os.File
		if rel == "." {
			f, err = root.Open(".")
		} else {
			f, err = root.Open(rel)
		}
		if err != nil {
			return err
		}
		entries, err = f.ReadDir(-1)
		_ = f.Close()
		if err != nil {
			return err
		}
		for _, e := range entries {
			name := e.Name()
			if rel != "." {
				name = rel + "/" + name
			}
			info, err := root.Lstat(name)
			if err != nil {
				return err
			}
			if info.Mode()&fs.ModeSymlink != 0 {
				return fmt.Errorf("%q is a link: links are not allowed", name)
			}
			if info.IsDir() {
				if err := walk(name); err != nil {
					return err
				}
				continue
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("%q is not a regular file", name)
			}
			if len(files) >= maxPackFiles {
				return fmt.Errorf("the directory has more than %d files", maxPackFiles)
			}
			rf, err := root.Open(name)
			if err != nil {
				return err
			}
			rem := maxPackBytes - total
			b, err := io.ReadAll(io.LimitReader(rf, rem+1))
			_ = rf.Close()
			if err != nil {
				return err
			}
			if int64(len(b)) > rem {
				return fmt.Errorf("the files are larger than %d bytes", maxPackBytes)
			}
			total += int64(len(b))
			files[name] = b
		}
		return nil
	}
	if err := walk("."); err != nil {
		return nil, err
	}
	return memFS(files), nil
}

// memFS is an immutable in-memory fs.FS for theme packs.
type memFS map[string][]byte

func (m memFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if b, ok := m[name]; ok {
		return &memFile{name: path.Base(name), data: b, r: bytes.NewReader(b)}, nil
	}
	if name == "." || m.hasDir(name) {
		ents, _ := m.ReadDir(name)
		return &memDir{name: path.Base(name), entries: ents}, nil
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

func (m memFS) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	if b, ok := m[name]; ok {
		return memInfo{name: path.Base(name), size: int64(len(b))}, nil
	}
	if name == "." || m.hasDir(name) {
		return memInfo{name: path.Base(name), dir: true}, nil
	}
	return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
}

func (m memFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	if _, isFile := m[name]; isFile {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	prefix := ""
	if name != "." {
		prefix = name + "/"
	}
	seen := map[string]memInfo{}
	for k, b := range m {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		rest := strings.TrimPrefix(k, prefix)
		if elem, _, nested := strings.Cut(rest, "/"); nested {
			seen[elem] = memInfo{name: elem, dir: true}
		} else {
			seen[elem] = memInfo{name: elem, size: int64(len(b))}
		}
	}
	if name != "." && len(seen) == 0 {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]fs.DirEntry, len(names))
	for i, n := range names {
		out[i] = fs.FileInfoToDirEntry(seen[n])
	}
	return out, nil
}

func (m memFS) hasDir(dir string) bool {
	prefix := dir + "/"
	for k := range m {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

type memInfo struct {
	name string
	size int64
	dir  bool
}

func (i memInfo) Name() string       { return i.name }
func (i memInfo) Size() int64        { return i.size }
func (i memInfo) ModTime() time.Time { return time.Time{} }
func (i memInfo) IsDir() bool        { return i.dir }
func (i memInfo) Sys() any           { return nil }
func (i memInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}

type memFile struct {
	name string
	data []byte
	r    *bytes.Reader
}

func (f *memFile) Stat() (fs.FileInfo, error) {
	return memInfo{name: f.name, size: int64(len(f.data))}, nil
}
func (f *memFile) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *memFile) Close() error               { return nil }

type memDir struct {
	name    string
	entries []fs.DirEntry
	off     int
}

func (d *memDir) Stat() (fs.FileInfo, error) { return memInfo{name: d.name, dir: true}, nil }
func (d *memDir) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.name, Err: fs.ErrInvalid}
}
func (d *memDir) Close() error { return nil }
func (d *memDir) ReadDir(n int) ([]fs.DirEntry, error) {
	if n <= 0 {
		out := d.entries[d.off:]
		d.off = len(d.entries)
		return out, nil
	}
	if d.off >= len(d.entries) {
		return nil, io.EOF
	}
	end := min(d.off+n, len(d.entries))
	out := d.entries[d.off:end]
	d.off = end
	return out, nil
}
