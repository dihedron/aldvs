package remotetheme

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/dihedron/aldvs/pkg/theme"
)

var (
	errCacheMiss    = errors.New("cache miss")
	errCacheCorrupt = errors.New("cached blob failed integrity check")
)

type indexMeta struct {
	URL          string    `json:"url"`
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"lastModified,omitempty"`
	FetchedAt    time.Time `json:"fetchedAt"`
}

type diskCache struct {
	dir string
}

// DefaultCacheDir returns ALDVS_THEME_CACHE if set, or
// os.UserCacheDir()/aldvs/themes.
func DefaultCacheDir() (string, error) {
	if env := os.Getenv("ALDVS_THEME_CACHE"); env != "" {
		return env, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "aldvs", "themes"), nil
}

func openCache(dir string) *diskCache {
	if dir == "" {
		d, err := DefaultCacheDir()
		if err != nil || d == "" {
			return nil
		}
		dir = d
	}
	return &diskCache{dir: dir}
}

func (c *diskCache) blobsDir() string   { return filepath.Join(c.dir, "blobs") }
func (c *diskCache) indexesDir() string { return filepath.Join(c.dir, "indexes") }

func indexKey(indexURL string) string {
	sum := sha256.Sum256([]byte(indexURL))
	return hex.EncodeToString(sum[:])
}

func readRootFile(dir, name string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errCacheMiss
		}
		return nil, err
	}
	defer func() { _ = root.Close() }()

	info, err := root.Lstat(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, errCacheMiss
		}
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("refusing non-regular cache file %q", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("cached file %q exceeds %d bytes", name, limit)
	}
	return b, nil
}

func writeAtomic(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (c *diskCache) readBlob(sha256Hex string) ([]byte, error) {
	if c == nil {
		return nil, errCacheMiss
	}
	name := sha256Hex + ".zip"
	data, err := readRootFile(c.blobsDir(), name, maxPackDownload)
	if err != nil {
		return nil, err
	}
	if err := theme.VerifySHA256(data, sha256Hex); err != nil {
		_ = os.Remove(filepath.Join(c.blobsDir(), name))
		return nil, fmt.Errorf("%w: %w", errCacheCorrupt, err)
	}
	return data, nil
}

func (c *diskCache) writeBlob(sha256Hex string, data []byte) error {
	if c == nil {
		return nil
	}
	return writeAtomic(c.blobsDir(), sha256Hex+".zip", data)
}

func (c *diskCache) readIndex(indexURL string) ([]byte, indexMeta, error) {
	if c == nil {
		return nil, indexMeta{}, errCacheMiss
	}
	key := indexKey(indexURL)
	body, err := readRootFile(c.indexesDir(), key+".json", theme.MaxIndexBytes)
	if err != nil {
		return nil, indexMeta{}, err
	}
	var meta indexMeta
	if mb, err := readRootFile(c.indexesDir(), key+".meta.json", 64<<10); err == nil {
		_ = json.Unmarshal(mb, &meta)
	}
	return body, meta, nil
}

func (c *diskCache) writeIndex(indexURL string, body []byte, etag, lastModified string) error {
	if c == nil {
		return nil
	}
	key := indexKey(indexURL)
	if err := writeAtomic(c.indexesDir(), key+".json", body); err != nil {
		return err
	}
	meta := indexMeta{
		URL:          indexURL,
		ETag:         etag,
		LastModified: lastModified,
		FetchedAt:    time.Now().UTC(),
	}
	mb, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return writeAtomic(c.indexesDir(), key+".meta.json", mb)
}
