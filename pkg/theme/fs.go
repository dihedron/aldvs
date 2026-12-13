package theme

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing/fstest"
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
	out := fstest.MapFS{}
	for name, b := range files {
		out[name] = &fstest.MapFile{Data: b, Mode: 0o444}
	}
	return out, nil
}
