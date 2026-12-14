package theme

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
)

// Index constants shared by index parsing, management, and remote fetching.
const (
	IndexSchemaVersion = 1
	IndexFileName      = "themes.json"
	MaxIndexEntries    = 4096
)

// MaxIndexBytes is the largest themes.json document accepted. Variable so tests
// can lower it.
var MaxIndexBytes int64 = 4 << 20

// Index represents a themes.json repository index.
type Index struct {
	SchemaVersion int          `json:"schemaVersion"`
	Themes        []IndexEntry `json:"themes"`
}

// IndexEntry describes one versioned theme pack in themes.json.
type IndexEntry struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description,omitempty"`
	Extends     string `json:"extends,omitempty"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`

	parsedVersion Version
	parsedExtends Ref
}

// Key returns "name@version".
func (e IndexEntry) Key() string { return e.Name + "@" + e.Version }

// SemVer returns the parsed semantic version of the entry.
func (e IndexEntry) SemVer() Version { return e.parsedVersion }

// ExtendsRef returns the parsed extends reference declared in the index, or
// the zero Ref when omitted.
func (e IndexEntry) ExtendsRef() Ref { return e.parsedExtends }

// NewIndex returns an empty schema v1 theme index.
func NewIndex() *Index {
	return &Index{
		SchemaVersion: IndexSchemaVersion,
		Themes:        []IndexEntry{},
	}
}

// ParseIndex reads and validates a themes.json document from r.
func ParseIndex(r io.Reader) (*Index, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxIndexBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", IndexFileName, err)
	}
	if int64(len(b)) > MaxIndexBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", IndexFileName, MaxIndexBytes)
	}
	var idx Index
	if err := json.Unmarshal(b, &idx); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", IndexFileName, err)
	}
	if idx.SchemaVersion != IndexSchemaVersion {
		return nil, fmt.Errorf("%s: unsupported schemaVersion %d (expected %d)", IndexFileName, idx.SchemaVersion, IndexSchemaVersion)
	}
	if idx.Themes == nil {
		return nil, fmt.Errorf("%s: missing required \"themes\" array", IndexFileName)
	}
	if len(idx.Themes) > MaxIndexEntries {
		return nil, fmt.Errorf("%s: %d entries exceed maximum %d", IndexFileName, len(idx.Themes), MaxIndexEntries)
	}
	seen := make(map[string]bool, len(idx.Themes))
	for i := range idx.Themes {
		if err := validateIndexEntry(&idx.Themes[i]); err != nil {
			return nil, fmt.Errorf("%s: entry %d: %w", IndexFileName, i, err)
		}
		key := idx.Themes[i].Key()
		if seen[key] {
			return nil, fmt.Errorf("%s: duplicate theme entry %s", IndexFileName, key)
		}
		seen[key] = true
	}
	return &idx, nil
}

func validateIndexEntry(e *IndexEntry) error {
	if !nameRx.MatchString(e.Name) {
		return fmt.Errorf("invalid theme name %q", e.Name)
	}
	if e.Name == "default" {
		return fmt.Errorf("theme name %q is reserved for the built-in theme", e.Name)
	}
	v, err := ParseVersion(e.Version)
	if err != nil {
		return fmt.Errorf("theme %q: invalid version %q: %w", e.Name, e.Version, err)
	}
	e.parsedVersion = v
	e.Version = v.String()

	if strings.TrimSpace(e.URL) == "" {
		return fmt.Errorf("theme %s: missing url", e.Key())
	}
	u, err := url.Parse(e.URL)
	if err != nil {
		return fmt.Errorf("theme %s: invalid url %q: %w", e.Key(), e.URL, err)
	}
	if u.User != nil {
		return fmt.Errorf("theme %s: url must not contain credentials", e.Key())
	}
	if u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("theme %s: unsupported url scheme %q", e.Key(), u.Scheme)
	}

	normHash, err := normalizeSHA256(e.SHA256)
	if err != nil {
		return fmt.Errorf("theme %s: %w", e.Key(), err)
	}
	e.SHA256 = normHash

	if e.Extends != "" {
		ref, err := ParseRef(e.Extends)
		if err != nil {
			return fmt.Errorf("theme %s: invalid extends %q: %w", e.Key(), e.Extends, err)
		}
		e.parsedExtends = ref
	} else {
		e.parsedExtends = Ref{}
	}
	return nil
}

func normalizeSHA256(s string) (string, error) {
	if len(s) != 64 {
		return "", fmt.Errorf("invalid sha256 %q: must be 64 hex characters", s)
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", fmt.Errorf("invalid sha256 %q: %w", s, err)
	}
	return strings.ToLower(s), nil
}

// VerifySHA256 checks that data hashes to expectedHex using constant-time comparison.
func VerifySHA256(data []byte, expectedHex string) error {
	norm, err := normalizeSHA256(expectedHex)
	if err != nil {
		return err
	}
	want, _ := hex.DecodeString(norm)
	got := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(got[:], want) != 1 {
		return fmt.Errorf("sha256 mismatch: expected %s, got %s", norm, hex.EncodeToString(got[:]))
	}
	return nil
}

// Find looks up r in the index: an exact version when r.Version is set, or the
// highest SemVer release (non-prerelease) when r.Version is nil.
func (idx *Index) Find(r Ref) (IndexEntry, error) {
	var named []IndexEntry
	for _, e := range idx.Themes {
		if e.Name == r.Name {
			named = append(named, e)
		}
	}
	if len(named) == 0 {
		return IndexEntry{}, fmt.Errorf("no theme %q in %s", r.Name, IndexFileName)
	}
	if r.Version != nil {
		want := r.Version.String()
		for _, e := range named {
			if e.Version == want {
				return e, nil
			}
		}
		return IndexEntry{}, fmt.Errorf("theme %s not found; found %s", r, indexVersions(named))
	}
	var best *IndexEntry
	for i := range named {
		e := &named[i]
		if e.parsedVersion.IsRelease() && (best == nil || e.parsedVersion.Compare(best.parsedVersion) > 0) {
			best = e
		}
	}
	if best == nil {
		return IndexEntry{}, fmt.Errorf("theme %s has only pre-releases (%s): ask for one by its version, like %s@%s",
			r.Name, indexVersions(named), r.Name, named[0].Version)
	}
	return *best, nil
}

func indexVersions(entries []IndexEntry) string {
	vs := make([]Version, len(entries))
	for i, e := range entries {
		vs[i] = e.parsedVersion
	}
	slices.SortFunc(vs, Version.Compare)
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = v.String()
	}
	return strings.Join(out, ", ")
}

// Sort orders entries deterministically by name ascending, then SemVer ascending.
func (idx *Index) Sort() {
	slices.SortFunc(idx.Themes, func(a, b IndexEntry) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return a.parsedVersion.Compare(b.parsedVersion)
	})
}

// Add validates and inserts entry into the index. If an entry with the same
// name and version already exists, Add fails unless force is true.
func (idx *Index) Add(entry IndexEntry, force bool) error {
	if err := validateIndexEntry(&entry); err != nil {
		return err
	}
	key := entry.Key()
	for i, existing := range idx.Themes {
		if existing.Key() == key {
			if !force {
				return fmt.Errorf("theme %s already exists in index: use --force to replace it", key)
			}
			idx.Themes[i] = entry
			idx.Sort()
			return nil
		}
	}
	if len(idx.Themes) >= MaxIndexEntries {
		return fmt.Errorf("index already has %d entries (maximum %d)", len(idx.Themes), MaxIndexEntries)
	}
	idx.Themes = append(idx.Themes, entry)
	idx.Sort()
	return nil
}

// Remove deletes the exact NAME@VERSION entry from the index. Unless force is
// true, Remove refuses if another entry in the index declares extends
// resolving to the target entry.
func (idx *Index) Remove(r Ref, force bool) error {
	if r.Version == nil {
		return fmt.Errorf("remove requires an explicit version, like %s@1.0.0", r.Name)
	}
	targetKey := r.String()
	pos := -1
	for i, e := range idx.Themes {
		if e.Key() == targetKey {
			pos = i
			break
		}
	}
	if pos < 0 {
		return fmt.Errorf("theme %s not found in index", targetKey)
	}
	if !force {
		var dependents []string
		for _, e := range idx.Themes {
			if e.Key() == targetKey || e.Extends == "" || e.parsedExtends.Name == "default" {
				continue
			}
			parent, err := idx.Find(e.parsedExtends)
			if err == nil && parent.Key() == targetKey {
				dependents = append(dependents, e.Key())
			}
		}
		if len(dependents) > 0 {
			return fmt.Errorf("cannot remove %s: extended by %s (use --force to remove anyway)", targetKey, strings.Join(dependents, ", "))
		}
	}
	idx.Themes = append(idx.Themes[:pos], idx.Themes[pos+1:]...)
	return nil
}

// CheckClosure validates that every entry's declared extends reference resolves
// within this index (or to built-in default), with no cycles and depth <= MaxChain.
func (idx *Index) CheckClosure() []error {
	var errs []error
	for _, start := range idx.Themes {
		cur := start
		visited := []string{cur.Key()}
		for cur.Extends != "" && cur.parsedExtends.Name != "default" {
			parent, err := idx.Find(cur.parsedExtends)
			if err != nil {
				errs = append(errs, fmt.Errorf("theme %q extends %q: %w", cur.Key(), cur.Extends, err))
				break
			}
			key := parent.Key()
			if slices.Contains(visited, key) {
				errs = append(errs, fmt.Errorf("theme cycle: %s", strings.Join(append(visited, key), " -> ")))
				break
			}
			if len(visited) >= MaxChain {
				errs = append(errs, fmt.Errorf("theme %s extends more than %d themes", start.Key(), MaxChain))
				break
			}
			visited = append(visited, key)
			cur = parent
		}
	}
	return errs
}

// Write serializes the index deterministically with 2-space indentation.
func (idx *Index) Write(w io.Writer) error {
	cp := *idx
	cp.SchemaVersion = IndexSchemaVersion
	cp.Themes = make([]IndexEntry, len(idx.Themes))
	copy(cp.Themes, idx.Themes)
	cp.Sort()
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(&cp)
}
