package theme

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// packNames lists the files that make a pack, sorted: the manifest, fonts/
// and images/.
func (p *Pack) packNames() ([]string, error) {
	var names []string
	roots := []string{ManifestName, "fonts", "images"}
	for _, r := range []string{"pdf", "docx", "html"} {
		if f, ok := p.Manifest.Files[r]; ok {
			roots = append(roots, f)
		}
	}
	for _, root := range roots {
		err := fs.WalkDir(p.FS, root, func(name string, d fs.DirEntry, err error) error {
			if err != nil {
				if (root == "fonts" || root == "images") && os.IsNotExist(err) {
					return fs.SkipDir
				}
				return err
			}
			if !d.IsDir() {
				if !d.Type().IsRegular() {
					return fmt.Errorf("%s is not a regular file", name)
				}
				names = append(names, name)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Path, err)
		}
	}
	sort.Strings(names)
	return names, nil
}

// epoch is the time of every file of a zip: the same pack gives the same bytes.
var epoch = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

// WriteZip writes the pack as a zip archive: theme.yaml, fonts/ and
// images/, and nothing else, in a fixed order with a fixed time.
func (p *Pack) WriteZip(w io.Writer) error {
	names, err := p.packNames()
	if err != nil {
		return err
	}
	zw := zip.NewWriter(w)
	var total int64
	for _, n := range names {
		b, err := readBounded(p.FS, n, maxPackBytes-total)
		if err != nil {
			return err
		}
		total += int64(len(b))
		fw, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: epoch})
		if err != nil {
			return err
		}
		if _, err := fw.Write(b); err != nil {
			return err
		}
	}
	return zw.Close()
}

// Extract writes the files of the pack under dir, which must not exist.
func (p *Pack) Extract(dir string) error {
	names, err := p.packNames()
	if err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o750); err != nil {
		return err
	}
	var total int64
	for _, n := range names {
		b, err := readBounded(p.FS, n, maxPackBytes-total)
		if err != nil {
			return err
		}
		total += int64(len(b))
		dest := filepath.Join(dir, filepath.FromSlash(n))
		if !strings.HasPrefix(dest, filepath.Clean(dir)+string(filepath.Separator)) {
			return fmt.Errorf("%s leaves the directory", n)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(dest, b, 0o600); err != nil {
			return err
		}
	}
	return nil
}
