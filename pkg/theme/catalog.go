package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Catalog is the themes that can be named: those built into the program, the
// packs of a theme directory, and packs given by path.
type Catalog struct {
	builtin []*Pack
	dir     []*Pack
	used    []*Pack
}

// ScanDir reads the zip archives of a theme directory, and adds the built-in
// themes. It does not stop at the first bad file: it returns the catalogue of
// the good ones and an error for each bad one. A directory that does not exist
// holds no themes.
//
// A file is named after the manifest in it, NAME-VERSION.zip; one that is not
// is an error, and so is a pack with the name of a built-in theme.
func ScanDir(dir string, builtins ...*Pack) (*Catalog, []error) {
	c := &Catalog{builtin: builtins}
	var errs []error
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !os.IsNotExist(err) {
			errs = append(errs, err)
		}
		return c, errs
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		p, err := OpenPack(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if want := p.Manifest.FileName(); e.Name() != want {
			errs = append(errs, fmt.Errorf("%s: the manifest says %s", path, want))
			continue
		}
		if slices.ContainsFunc(builtins, func(b *Pack) bool { return b.Manifest.Name == p.Manifest.Name }) {
			errs = append(errs, fmt.Errorf("%s: the name %s is a built-in theme", path, p.Manifest.Name))
			continue
		}
		c.dir = append(c.dir, p)
	}
	return c, errs
}

// Use adds a pack given by path. It is found before the packs of the
// directory and the built-in themes of its name.
func (c *Catalog) Use(p *Pack) { c.used = append(c.used, p) }

// Packs returns every pack the catalogue can find: the packs given by path,
// those of the directory, and the built-in themes.
func (c *Catalog) Packs() []*Pack {
	all := append([]*Pack(nil), c.used...)
	all = append(all, c.dir...)
	return append(all, c.builtin...)
}

// Find returns the pack a reference names: the exact version if it has one,
// else the highest release.
func (c *Catalog) Find(r Ref) (*Pack, error) {
	var named []*Pack
	for _, p := range c.Packs() {
		if p.Manifest.Name == r.Name {
			named = append(named, p)
		}
	}
	if len(named) == 0 {
		return nil, fmt.Errorf("no theme %q", r.Name)
	}
	if r.Version != nil {
		for _, p := range named {
			if p.Manifest.Version.String() == r.Version.String() {
				return p, nil
			}
		}
		return nil, fmt.Errorf("theme %s not found; found %s", r, versions(named))
	}
	// a pack given by path stands for its name, whatever its version
	if len(c.used) > 0 {
		for _, p := range c.used {
			if p.Manifest.Name == r.Name {
				return p, nil
			}
		}
	}
	var best *Pack
	for _, p := range named {
		if p.Manifest.Version.IsRelease() && (best == nil || p.Manifest.Version.Compare(best.Manifest.Version) > 0) {
			best = p
		}
	}
	if best == nil {
		return nil, fmt.Errorf("theme %s has only pre-releases (%s): ask for one by its version, like %s@%s",
			r.Name, versions(named), r.Name, named[0].Manifest.Version)
	}
	return best, nil
}

// versions lists the versions of packs, lowest first.
func versions(ps []*Pack) string {
	vs := make([]Version, len(ps))
	for i, p := range ps {
		vs[i] = p.Manifest.Version
	}
	slices.SortFunc(vs, Version.Compare)
	s := make([]string, len(vs))
	for i, v := range vs {
		s[i] = v.String()
	}
	return strings.Join(s, ", ")
}

// NewCatalog returns a catalogue of the built-in themes alone.
func NewCatalog(builtins ...*Pack) *Catalog { return &Catalog{builtin: builtins} }
