package theme

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ManifestName is the file at the root of a pack.
const ManifestName = "theme.yaml"

// The limits of what a pack may hold. They are variables so tests can lower
// them.
var (
	maxPackBytes int64 = 256 << 20 // the files of a pack, unpacked
	maxPackFiles       = 4096
)

const maxManifestBytes = 1 << 20

// Pack is a theme as written on disk: a manifest, and the fonts and images it
// names.
type Pack struct {
	Manifest *Manifest
	// FS holds theme.yaml, fonts/ and images/.
	FS fs.FS
	// Path is where the pack came from, for messages.
	Path string
}

// OpenPack opens a zip archive, or a directory of the same layout.
func OpenPack(path string) (*Pack, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	var fsys fs.FS
	if st.IsDir() {
		fsys = os.DirFS(path)
	} else if fsys, err = openZip(path, st.Size()); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return packFromFS(fsys, path)
}

// PackFromFS reads a pack from a file system: theme.yaml at its root, then
// fonts/ and images/. path is for messages.
func PackFromFS(fsys fs.FS, path string) (*Pack, error) { return packFromFS(fsys, path) }

// Files reads every file of the pack into memory, by path.
func (p *Pack) Files() (map[string][]byte, error) {
	out := map[string][]byte{}
	err := fs.WalkDir(p.FS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(p.FS, name)
		out[name] = b
		return err
	})
	return out, err
}

func packFromFS(fsys fs.FS, path string) (*Pack, error) {
	f, err := fsys.Open(ManifestName)
	if err != nil {
		return nil, fmt.Errorf("%s: no %s at the root of the pack", path, ManifestName)
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxManifestBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(b) > maxManifestBytes {
		return nil, fmt.Errorf("%s: %s is larger than %d bytes", path, ManifestName, maxManifestBytes)
	}
	m, err := ParseManifest(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := m.LoadFiles(fsys); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Pack{Manifest: m, FS: fsys, Path: path}, nil
}

// openZip reads an archive into memory, so that no file stays open, and
// refuses what could escape or exhaust a machine: paths that leave the pack,
// links, repeated names, too many files, or too many bytes unpacked.
func openZip(path string, size int64) (fs.FS, error) {
	if size > maxPackBytes {
		return nil, fmt.Errorf("the archive is larger than %d bytes", maxPackBytes)
	}
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(zr.File) > maxPackFiles {
		return nil, fmt.Errorf("the archive has more than %d files", maxPackFiles)
	}
	seen := map[string]bool{}
	var total uint64
	for _, f := range zr.File {
		name := f.Name
		if n := len(name); n > 0 && name[n-1] == '/' {
			name = name[:n-1]
		}
		for _, r := range name {
			if r == '\\' {
				return nil, fmt.Errorf("%q: a name with a backslash is not allowed", f.Name)
			}
		}
		if !fs.ValidPath(name) || name == "." {
			return nil, fmt.Errorf("%q leaves the pack: only plain relative paths are allowed", f.Name)
		}
		if f.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("%q is a link: links are not allowed", f.Name)
		}
		if seen[name] {
			return nil, fmt.Errorf("%q is in the archive twice", f.Name)
		}
		seen[name] = true
		total += f.UncompressedSize64
		if total > uint64(maxPackBytes) {
			return nil, errors.New("the files are larger than " + fmt.Sprint(maxPackBytes) + " bytes unpacked")
		}
	}
	return zr, nil
}
