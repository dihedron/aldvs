package theme

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/remotetheme"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// Index groups the subcommands that manage themes.json repository indexes.
type Index struct {
	Init   IndexInit   `command:"init" description:"Create a new empty themes.json index file."`
	Build  IndexBuild  `command:"build" description:"Scan a directory of NAME-VERSION.zip packs and write themes.json."`
	Add    IndexAdd    `command:"add" description:"Add or update a theme pack zip in themes.json."`
	Remove IndexRemove `command:"remove" description:"Remove a NAME@VERSION entry from themes.json."`
	List   IndexList   `command:"list" description:"List entries in a local or remote themes.json index."`
	Check  IndexCheck  `command:"check" description:"Validate a local or remote themes.json index and its extends closure."`
}

// IndexInit creates a new empty themes.json file.
type IndexInit struct {
	cli.Holder
	Output string `short:"o" long:"output" default:"themes.json" description:"The index file to write."`
	Force  bool   `short:"F" long:"force" description:"Overwrite the index file if it exists."`
}

// Execute implements flags.Commander.
func (c *IndexInit) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	out := c.Output
	if out == "" {
		out = theme.IndexFileName
	}
	if err := writeIndexFile(out, theme.NewIndex(), c.Force); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(env.Stdout, out)
	return nil
}

// IndexBuild scans a directory of NAME-VERSION.zip packs and writes themes.json.
type IndexBuild struct {
	cli.Holder
	Output  string `short:"o" long:"output" description:"The index file to write; DIR/themes.json if omitted."`
	BaseURL string `long:"base-url" description:"Optional HTTP(S) base URL prefix joined with each zip filename."`
	Force   bool   `short:"F" long:"force" description:"Overwrite the index file if it exists."`
	Args    struct {
		Dir string `positional-arg-name:"DIR" required:"1" description:"The directory of NAME-VERSION.zip theme packs."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *IndexBuild) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	if err := validateBaseURL(c.BaseURL); err != nil {
		return err
	}
	entries, err := os.ReadDir(c.Args.Dir)
	if err != nil {
		return err
	}
	idx := theme.NewIndex()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".zip") {
			continue
		}
		full := filepath.Join(c.Args.Dir, e.Name())
		entry, err := entryFromPackFile(full, "", c.BaseURL)
		if err != nil {
			return err
		}
		if err := idx.Add(entry, false); err != nil {
			return fmt.Errorf("%s: %w", full, err)
		}
	}
	if errs := idx.CheckClosure(); len(errs) > 0 {
		for _, e := range errs {
			_, _ = fmt.Fprintf(env.Stderr, "aldvs: %v\n", e)
		}
		return fmt.Errorf("index extends closure failed with %d error(s)", len(errs))
	}
	out := c.Output
	if out == "" {
		out = filepath.Join(c.Args.Dir, theme.IndexFileName)
	}
	if err := writeIndexFile(out, idx, c.Force); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(env.Stdout, out)
	return nil
}

// IndexAdd adds (or updates with --force) a theme pack zip in themes.json.
type IndexAdd struct {
	cli.Holder
	Index   string `short:"i" long:"index" default:"themes.json" description:"The themes.json index file to update."`
	URL     string `long:"url" description:"Explicit URL for this pack in themes.json (relative or absolute)."`
	BaseURL string `long:"base-url" description:"Base URL prefix joined with the zip filename when --url is omitted."`
	Force   bool   `short:"F" long:"force" description:"Replace an existing entry with the same name and version."`
	Args    struct {
		Pack string `positional-arg-name:"PACK" required:"1" description:"The theme pack zip file (NAME-VERSION.zip)."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *IndexAdd) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	if c.URL != "" && c.BaseURL != "" {
		return errors.New("--url and --base-url cannot be used together")
	}
	if err := validateBaseURL(c.BaseURL); err != nil {
		return err
	}
	indexPath := c.Index
	if indexPath == "" {
		indexPath = theme.IndexFileName
	}
	idx, err := readLocalIndex(indexPath)
	if err != nil {
		return err
	}
	entry, err := entryFromPackFile(c.Args.Pack, c.URL, c.BaseURL)
	if err != nil {
		return err
	}
	if err := idx.Add(entry, c.Force); err != nil {
		return err
	}
	if entry.Extends != "" && entry.ExtendsRef().Name != "default" {
		if _, err := idx.Find(entry.ExtendsRef()); err != nil {
			_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: %s extends %s, which is not yet in %s\n", entry.Key(), entry.Extends, indexPath)
		}
	}
	if err := writeIndexFile(indexPath, idx, true); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(env.Stdout, "%s\t%s\n", entry.Key(), entry.SHA256)
	return nil
}

// IndexRemove removes an exact NAME@VERSION entry from themes.json.
type IndexRemove struct {
	cli.Holder
	Index string `short:"i" long:"index" default:"themes.json" description:"The themes.json index file to update."`
	Force bool   `short:"F" long:"force" description:"Remove even if another entry in the index extends this theme."`
	Args  struct {
		Theme string `positional-arg-name:"NAME@VERSION" required:"1" description:"The exact theme entry to remove."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *IndexRemove) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	ref, err := theme.ParseRef(c.Args.Theme)
	if err != nil {
		return err
	}
	indexPath := c.Index
	if indexPath == "" {
		indexPath = theme.IndexFileName
	}
	idx, err := readLocalIndex(indexPath)
	if err != nil {
		return err
	}
	if err := idx.Remove(ref, c.Force); err != nil {
		return err
	}
	if err := writeIndexFile(indexPath, idx, true); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(env.Stdout, "removed %s\n", ref)
	return nil
}

// IndexList lists entries in a local or remote themes.json index.
type IndexList struct {
	cli.Holder
	Index             string `short:"i" long:"index" default:"themes.json" description:"Local themes.json path or remote HTTP(S) URL."`
	Verbose           bool   `short:"v" long:"verbose" description:"Show full SHA-256 checksums."`
	ThemeRefresh      bool   `long:"theme-refresh" description:"Bypass the remote cache when --index is a URL."`
	ThemeOffline      bool   `long:"theme-offline" description:"Use only cached remote index when --index is a URL."`
	AllowInsecureHTTP bool   `long:"allow-insecure-http" description:"Allow cleartext http:// URLs for non-loopback remote indexes."`
}

// Execute implements flags.Commander.
func (c *IndexList) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	idx, _, err := loadIndexArg(context.Background(), env, c.Index, cli.ThemeDirOptions{
		ThemeDir:          c.Index,
		ThemeRefresh:      c.ThemeRefresh,
		ThemeOffline:      c.ThemeOffline,
		AllowInsecureHTTP: c.AllowInsecureHTTP,
	})
	if err != nil {
		return err
	}
	idx.Sort()
	for _, e := range idx.Themes {
		sum := e.SHA256[:12]
		if c.Verbose {
			sum = e.SHA256
		}
		ext := e.Extends
		if ext == "" {
			ext = "default"
		}
		_, _ = fmt.Fprintf(env.Stdout, "%s\t%s\t%s\t%s\t%s\n", e.Key(), sum, e.URL, ext, e.Description)
	}
	return nil
}

// IndexCheck validates a local or remote themes.json index and optionally
// verifies local or remote pack archives.
type IndexCheck struct {
	cli.Holder
	Index             string `short:"i" long:"index" default:"themes.json" description:"Local themes.json path or remote HTTP(S) URL."`
	VerifyFiles       bool   `long:"verify-files" description:"Verify SHA-256 and manifests of local zip files referenced by relative URLs."`
	VerifyRemote      bool   `long:"verify-remote" description:"Fetch and verify SHA-256 and manifests of all packs from a remote index."`
	ThemeRefresh      bool   `long:"theme-refresh" description:"Bypass the remote cache when --index is a URL."`
	ThemeOffline      bool   `long:"theme-offline" description:"Use only cached remote data when --index is a URL."`
	AllowInsecureHTTP bool   `long:"allow-insecure-http" description:"Allow cleartext http:// URLs for non-loopback remote indexes."`
}

// Execute implements flags.Commander.
func (c *IndexCheck) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	opts := cli.ThemeDirOptions{
		ThemeDir:          c.Index,
		ThemeRefresh:      c.ThemeRefresh,
		ThemeOffline:      c.ThemeOffline,
		AllowInsecureHTTP: c.AllowInsecureHTTP,
	}
	idx, baseURL, err := loadIndexArg(context.Background(), env, c.Index, opts)
	if err != nil {
		return err
	}
	var errs []error
	errs = append(errs, idx.CheckClosure()...)

	if c.VerifyFiles {
		if baseURL != nil {
			errs = append(errs, errors.New("--verify-files applies only to a local themes.json file (use --verify-remote for URLs)"))
		} else {
			errs = append(errs, verifyLocalIndexFiles(filepath.Dir(filepath.Clean(c.Index)), idx)...)
		}
	}
	if c.VerifyRemote {
		if baseURL == nil {
			errs = append(errs, errors.New("--verify-remote requires --index to be an HTTP(S) URL"))
		} else {
			errs = append(errs, verifyRemoteIndexPacks(context.Background(), env, baseURL, idx, opts)...)
		}
	}

	if len(errs) > 0 {
		for _, e := range errs {
			_, _ = fmt.Fprintf(env.Stderr, "%s: error: %v\n", c.Index, e)
		}
		return fmt.Errorf("%s: %d problem(s) found", c.Index, len(errs))
	}
	_, _ = fmt.Fprintf(env.Stdout, "%s: ok (%d themes)\n", c.Index, len(idx.Themes))
	return nil
}

func loadIndexArg(ctx context.Context, env *cli.Env, target string, opts cli.ThemeDirOptions) (*theme.Index, *url.URL, error) {
	if target == "" {
		target = theme.IndexFileName
	}
	if remotetheme.IsRemote(target) {
		return remotetheme.FetchIndex(ctx, target, cli.RemoteOptions(env, opts, nil))
	}
	idx, err := readLocalIndex(target)
	return idx, nil, err
}

func readLocalIndex(path string) (*theme.Index, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return theme.ParseIndex(f)
}

func writeIndexFile(path string, idx *theme.Index, force bool) error {
	clean := filepath.Clean(path)
	if !force {
		if _, err := os.Stat(clean); err == nil {
			return fmt.Errorf("%s exists: use --force to overwrite it", clean)
		}
	}
	var buf bytes.Buffer
	if err := idx.Write(&buf); err != nil {
		return err
	}
	dir := filepath.Dir(clean)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".themes-index-*")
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
	// themes.json is published by a web server, which must be able to read it.
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, clean); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func validateBaseURL(base string) error {
	if base == "" {
		return nil
	}
	u, err := url.Parse(base)
	if err != nil {
		return fmt.Errorf("invalid --base-url %q: %w", base, err)
	}
	if u.User != nil {
		return errors.New("--base-url must not contain credentials")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("invalid --base-url %q: use http:// or https://", base)
	}
	if u.Host == "" {
		return fmt.Errorf("invalid --base-url %q: missing host", base)
	}
	return nil
}

func entryFromPackFile(packPath, explicitURL, baseURL string) (theme.IndexEntry, error) {
	clean := filepath.Clean(packPath)
	st, err := os.Stat(clean)
	if err != nil {
		return theme.IndexEntry{}, err
	}
	if st.IsDir() || !strings.HasSuffix(clean, ".zip") {
		return theme.IndexEntry{}, fmt.Errorf("%s is not a .zip theme pack", clean)
	}
	data, err := readPackBytes(clean)
	if err != nil {
		return theme.IndexEntry{}, err
	}
	p, err := theme.OpenPackBytes(data, clean)
	if err != nil {
		return theme.IndexEntry{}, err
	}
	base := filepath.Base(clean)
	if want := p.Manifest.FileName(); base != want {
		return theme.IndexEntry{}, fmt.Errorf("%s: the manifest says %s", clean, want)
	}
	if p.Manifest.Name == defaulttheme.Pack().Manifest.Name {
		return theme.IndexEntry{}, fmt.Errorf("%s: the name %s is a built-in theme", clean, p.Manifest.Name)
	}
	sum := sha256.Sum256(data)
	entryURL := base
	switch {
	case explicitURL != "":
		entryURL = explicitURL
	case baseURL != "":
		entryURL = strings.TrimRight(baseURL, "/") + "/" + base
	}
	ext := ""
	if p.Manifest.Extends != (theme.Ref{}) && p.Manifest.Extends.Name != "default" {
		ext = p.Manifest.Extends.String()
	}
	return theme.IndexEntry{
		Name:        p.Manifest.Name,
		Version:     p.Manifest.Version.String(),
		Description: p.Manifest.Description,
		Extends:     ext,
		URL:         entryURL,
		SHA256:      hex.EncodeToString(sum[:]),
	}, nil
}

func readPackBytes(path string) ([]byte, error) {
	const maxBytes = 256 << 20
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%s exceeds %d bytes", path, maxBytes)
	}
	return data, nil
}

func verifyLocalIndexFiles(dir string, idx *theme.Index) []error {
	var errs []error
	root, err := os.OpenRoot(dir)
	if err != nil {
		return []error{err}
	}
	defer func() { _ = root.Close() }()

	for _, e := range idx.Themes {
		if remotetheme.IsRemote(e.URL) {
			continue
		}
		f, err := root.Open(e.URL)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: open %q: %w", e.Key(), e.URL, err))
			continue
		}
		const maxBytes = 256 << 20
		data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
		_ = f.Close()
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: read %q: %w", e.Key(), e.URL, err))
			continue
		}
		if err := theme.VerifySHA256(data, e.SHA256); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Key(), err))
			continue
		}
		p, err := theme.OpenPackBytes(data, e.URL)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", e.Key(), err))
			continue
		}
		errs = append(errs, checkManifestMatchesEntry(e, p)...)
	}
	return errs
}

func verifyRemoteIndexPacks(ctx context.Context, env *cli.Env, baseURL *url.URL, idx *theme.Index, opts cli.ThemeDirOptions) []error {
	var errs []error
	ropts := cli.RemoteOptions(env, opts, nil)
	for _, e := range idx.Themes {
		p, _, err := remotetheme.FetchPack(ctx, baseURL, e, ropts)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		errs = append(errs, checkManifestMatchesEntry(e, p)...)
	}
	return errs
}

func checkManifestMatchesEntry(e theme.IndexEntry, p *theme.Pack) []error {
	var errs []error
	if p.Manifest.Name != e.Name || p.Manifest.Version.String() != e.Version {
		errs = append(errs, fmt.Errorf("%s: manifest declares %s", e.Key(), p.Manifest.Key()))
	}
	actualExt := ""
	if p.Manifest.Extends != (theme.Ref{}) && p.Manifest.Extends.Name != "default" {
		actualExt = p.Manifest.Extends.String()
	}
	if e.Extends != "" && e.Extends != actualExt {
		errs = append(errs, fmt.Errorf("%s: index declares extends %q but manifest declares %q", e.Key(), e.Extends, actualExt))
	}
	return errs
}
