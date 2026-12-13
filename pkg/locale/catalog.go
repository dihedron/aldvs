package locale

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"
)

// Catalog finds language packs: those of a directory, then the embedded ones.
type Catalog struct {
	dir, builtin source
}

// source is a set of packs by tag, and the tags that answer for another.
type source struct {
	packs   map[string]*Pack
	aliases map[string]string
}

func (s *source) add(p *Pack) {
	if s.packs == nil {
		s.packs, s.aliases = map[string]*Pack{}, map[string]string{}
	}
	s.packs[p.Tag] = p
	for _, a := range p.Aliases {
		if _, own := s.packs[a]; !own {
			s.aliases[a] = p.Tag
		}
	}
}

func (s *source) find(tag string) *Pack {
	if p, ok := s.packs[tag]; ok {
		return p
	}
	return s.packs[s.aliases[tag]]
}

// NotFoundError says there is no pack for a tag, nor for the language it
// falls back to. Labels returns it with the English labels.
type NotFoundError struct{ Tag string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("no language pack for %s: the labels are in English", e.Tag)
}

// NewCatalog reads the language files of dir (nil for none), the *.yaml files
// at its root, and the embedded packs. A file that has an error is left out
// and reported; the others are kept.
func NewCatalog(dir fs.FS) (*Catalog, []error) {
	c := &Catalog{}
	var errs []error
	read := func(fsys fs.FS, into *source, where string) {
		entries, err := fs.ReadDir(fsys, ".")
		if err != nil {
			errs = append(errs, err)
			return
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
				continue
			}
			b, err := readBoundedLocale(fsys, e.Name())
			if err != nil {
				errs = append(errs, fmt.Errorf("%s%s: %w", where, e.Name(), err))
				continue
			}
			p, ps := Parse(b, e.Name())
			if p == nil {
				for _, pr := range ps {
					if pr.Severity == Error {
						errs = append(errs, fmt.Errorf("%s%s: %s", where, e.Name(), pr))
					}
				}
				continue
			}
			into.add(p)
		}
	}
	sub, _ := fs.Sub(builtinFS, "builtin")
	read(sub, &c.builtin, "")
	if dir != nil {
		read(dir, &c.dir, "")
	}
	return c, errs
}

// Tags returns the tags of the packs, sorted.
func (c *Catalog) Tags() []string {
	seen := map[string]bool{}
	for _, s := range []source{c.dir, c.builtin} {
		for t := range s.packs {
			seen[t] = true
		}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// Labels returns the labels of a language. A label is the first of: the pack
// of the full tag, in the directory then embedded; the pack of the language
// alone; English. With no pack at all for the tag it returns the English
// labels and a *NotFoundError.
func (c *Catalog) Labels(tag string) (*Labels, error) {
	norm, err := NormalizeTag(tag)
	if err != nil {
		return nil, err
	}
	l := &Labels{tag: norm, m: map[string]string{}, from: map[string]string{}}
	base := chain(norm)
	found := false
	for i, t := range append(base, "en") {
		for _, s := range []*source{&c.dir, &c.builtin} {
			p := s.find(t)
			if p == nil {
				continue
			}
			if i < len(base) {
				found = true
			}
			for _, k := range keys {
				if text, ok := p.Labels[k.Key]; ok && l.m[k.Key] == "" {
					l.m[k.Key], l.from[k.Key] = text, p.Tag
				}
			}
		}
	}
	for _, k := range keys { // en is embedded and whole; this is for a directory's broken copy
		if l.m[k.Key] == "" {
			l.m[k.Key], l.from[k.Key] = k.English, "en"
		}
	}
	if !found {
		return l, &NotFoundError{Tag: norm}
	}
	return l, nil
}

// Labels are the words of one language, with where each came from.
type Labels struct {
	tag  string
	m    map[string]string
	from map[string]string
}

// Tag is the language asked for.
func (l *Labels) Tag() string { return l.tag }

// Get returns a label, "" for a key that is not one.
func (l *Labels) Get(key string) string { return l.m[key] }

// Has reports whether the key is a label.
func (l *Labels) Has(key string) bool { _, ok := l.m[key]; return ok }

// Source returns the tag of the pack a label came from, or "document" for
// an attribute of the document.
func (l *Labels) Source(key string) string { return l.from[key] }

// All returns a copy of the labels.
func (l *Labels) All() map[string]string {
	out := make(map[string]string, len(l.m))
	for k, v := range l.m {
		out[k] = v
	}
	return out
}

// WithAttributes returns the labels with the document's attributes laid over
// them: note-caption, figure-caption, toc-title and the other attributes of
// the table of keys win over any pack. The receiver does not change.
func (l *Labels) WithAttributes(attrs map[string]string) *Labels {
	out := &Labels{tag: l.tag, m: l.All(), from: map[string]string{}}
	for k, v := range l.from {
		out.from[k] = v
	}
	for attr, v := range attrs {
		if key, ok := KeyOf(attr); ok && v != "" {
			out.m[key], out.from[key] = v, "document"
		}
	}
	return out
}

// Entry describes a language of a catalog.
type Entry struct {
	Tag, Name      string
	InDir, Builtin bool
}

// Describe lists the languages of the catalog, sorted by tag, with where each
// is found. The name is the directory's when it has one.
func (c *Catalog) Describe() []Entry {
	tags := c.Tags()
	out := make([]Entry, 0, len(tags))
	for _, t := range tags {
		e := Entry{Tag: t}
		if p := c.dir.packs[t]; p != nil {
			e.InDir, e.Name = true, p.Name
		}
		if p := c.builtin.packs[t]; p != nil {
			e.Builtin = true
			if e.Name == "" {
				e.Name = p.Name
			}
		}
		out = append(out, e)
	}
	return out
}
