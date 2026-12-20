package render

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"sync"
)

const stagingSuffix = ".aldvs-partial"

// DirHost is a Host that writes into a destination directory and reads assets
// from an asset directory. Both are opened with os.Root, so no name, link or
// ".." reaches outside them (INV-3, INV-4). Output is staged: it becomes
// visible at Commit, and Abort removes it (INV-7).
type DirHost struct {
	out    *os.Root
	assets *os.Root // nil: no assets

	// AssetDir is the document's directory inside the asset directory, when
	// that is wider (--allow-parents): asset references are relative to it.
	AssetDir string

	// Watch, if set, is told how the conversion goes (see Watcher).
	Watch Watcher

	mu    sync.Mutex
	files []*stagedFile
	names map[string]bool
	diags []Diagnostic
}

type stagedFile struct {
	name   string // final name
	staged string // unique temporary name in h.out
	f      *os.File
}

// NewDirHost opens the destination directory, which must exist, and the
// asset directory, "" for none.
func NewDirHost(dest, assets string) (*DirHost, error) {
	out, err := os.OpenRoot(dest)
	if err != nil {
		return nil, fmt.Errorf("render: destination: %w", err)
	}
	h := &DirHost{out: out, names: make(map[string]bool)}
	if assets != "" {
		if h.assets, err = os.OpenRoot(assets); err != nil {
			_ = out.Close()
			return nil, fmt.Errorf("render: assets: %w", err)
		}
	}
	return h, nil
}

// validName reports whether name is a clean relative path inside a directory.
func validName(name string) bool {
	return fs.ValidPath(name) && name != "." && path.Clean(name) == name
}

// Asset implements Host.
func (h *DirHost) Asset(_ context.Context, ref string) (io.ReadCloser, error) {
	if h.assets == nil {
		return nil, errors.New("render: this conversion has no asset directory")
	}
	if !path.IsAbs(ref) {
		if h.AssetDir != "" {
			ref = path.Join(h.AssetDir, ref)
		} else if ref != "" {
			ref = path.Clean(ref)
		}
	}
	if !validName(ref) {
		return nil, fmt.Errorf("render: asset %q is not a relative path inside the asset directory", ref)
	}
	f, err := h.assets.Open(ref)
	if err != nil {
		return nil, fmt.Errorf("render: asset %q: %w", ref, err)
	}
	return f, nil
}

// Create implements Host.
func (h *DirHost) Create(_ context.Context, name string) (io.WriteCloser, error) {
	if !validName(name) {
		return nil, fmt.Errorf("render: output %q is not a relative path inside the destination", name)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.names[name] {
		return nil, fmt.Errorf("render: output %q is created twice", name)
	}
	if dir := path.Dir(name); dir != "." {
		if err := h.out.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("render: output %q: %w", name, err)
		}
	}
	var (
		staged string
		f      *os.File
		err    error
	)
	for range 8 {
		var rnd [8]byte
		_, _ = rand.Read(rnd[:])
		staged = name + stagingSuffix + "-" + hex.EncodeToString(rnd[:])
		f, err = h.out.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if !errors.Is(err, os.ErrExist) {
			break
		}
	}
	if err != nil {
		return nil, fmt.Errorf("render: output %q: %w", name, err)
	}
	h.names[name] = true
	h.files = append(h.files, &stagedFile{name: name, staged: staged, f: f})
	return f, nil
}

// Report implements Host.
func (h *DirHost) Report(d Diagnostic) {
	h.mu.Lock()
	h.diags = append(h.diags, d)
	h.mu.Unlock()
	if h.Watch != nil {
		h.Watch.Diagnostic(d)
	}
}

// Theme, Begin, Step and Phase make the host an Observer: they go to Watch.
func (h *DirHost) Theme(name string, err error) {
	if h.Watch != nil {
		h.Watch.Theme(name, err)
	}
}
func (h *DirHost) Begin(total int) {
	if h.Watch != nil {
		h.Watch.Begin(total)
	}
}
func (h *DirHost) Step(done int) {
	if h.Watch != nil {
		h.Watch.Step(done)
	}
}
func (h *DirHost) Phase(name string) {
	if h.Watch != nil {
		h.Watch.Phase(name)
	}
}

// Diagnostic is the Observer form: shown at once, kept when Report comes.
func (h *DirHost) Diagnostic(d Diagnostic) {
	if h.Watch != nil {
		h.Watch.Diagnostic(d)
	}
}

func (h *DirHost) Pages(n int) {
	if h.Watch != nil {
		h.Watch.Pages(n)
	}
}

// Diagnostics returns a copy of the diagnostics reported so far.
func (h *DirHost) Diagnostics() []Diagnostic {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.diags)
}

// Commit makes the staged files visible, under their names.
func (h *DirHost) Commit() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	var first error
	for _, s := range h.files {
		if err := s.f.Close(); err != nil && !errors.Is(err, os.ErrClosed) && first == nil {
			first = fmt.Errorf("render: output %q: %w", s.name, err)
		}
	}
	if first != nil {
		h.abortLocked()
		return first
	}
	// Keep prior contents accessible until the last rename succeeds.
	backups := make(map[string]string)
	for i, s := range h.files {
		st, err := h.out.Lstat(s.name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			err = nil
		case err != nil:
		case st.IsDir():
			err = errors.New("destination is a directory")
		case i < len(h.files)-1:
			backup := s.staged + ".old"
			if err = h.out.Link(s.name, backup); err == nil {
				backups[s.name] = backup
			}
		}
		if err != nil {
			first = fmt.Errorf("render: output %q: %w", s.name, err)
			break
		}
	}
	if first == nil {
		for i, s := range h.files {
			if err := h.out.Rename(s.staged, s.name); err != nil {
				first = fmt.Errorf("render: output %q: %w", s.name, err)
				for j := i - 1; j >= 0; j-- {
					name := h.files[j].name
					if backup, ok := backups[name]; ok {
						delete(backups, name) // Leave the backup for recovery if restoration fails.
						first = errors.Join(first, h.out.Rename(backup, name))
					} else {
						first = errors.Join(first, h.out.Remove(name))
					}
				}
				h.files = h.files[i:]
				break
			}
		}
	}
	if first != nil {
		h.abortLocked()
	} else {
		clear(h.names)
		h.files = nil
	}
	for _, backup := range backups {
		first = errors.Join(first, h.out.Remove(backup))
	}
	return first
}

// Abort removes the staged files. It is safe to call at any time, and again.
func (h *DirHost) Abort() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.abortLocked()
}

func (h *DirHost) abortLocked() {
	clear(h.names)
	for _, s := range h.files {
		_ = s.f.Close()
		_ = h.out.Remove(s.staged)
	}
	h.files = nil
}

// Close releases the directories. Call it after Commit or Abort.
func (h *DirHost) Close() error {
	h.Abort()
	err := h.out.Close()
	if h.assets != nil {
		if e := h.assets.Close(); err == nil {
			err = e
		}
	}
	return err
}
