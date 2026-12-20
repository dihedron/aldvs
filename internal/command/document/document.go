// Package document is the "document" command: compile documents to an output
// format and print their syntax tree.
package document

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/cli/ui"
	"github.com/dihedron/aldvs/internal/preprocessor"
	"github.com/dihedron/aldvs/internal/remotetheme"
	"github.com/dihedron/aldvs/pkg/asciidoc/asg"
	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/locale"
	"github.com/dihedron/aldvs/pkg/metadata"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
)

// maxInput is the largest document or theme read.
const maxInput = 64 << 20

// Document groups the commands on documents. There is no option to load Ruby
// code, such as -r (conformance: R-11).
type Document struct {
	Compile Compile `command:"compile" description:"Compile documents to an output format."`
	Parse   Parse   `command:"parse" description:"Print the syntax tree of a document."`
}

// Reading is what the commands that read a document share: how it is read.
type Reading struct {
	Strict        bool     `long:"strict" description:"Refuse the extensions of aldvs in a .adoc file; an .adox file is meant to use them."`
	AssumeVersion string   `long:"assume-version" hidden:"true" description:"Compare :aldvs-min-version: with this version (builds from a checkout only; also ALDVS_ASSUME_VERSION)."`
	Attributes    []string `short:"a" long:"attribute" description:"A document attribute: name, name=value or name! to unset; repeatable."`
	Safe          string   `short:"S" long:"safe-mode" default:"safe" description:"The safe mode: unsafe, safe, server or secure."`
	Parents       int      `long:"allow-parents" default:"0" description:"Let includes and images climb up to this many directories above the document's with .. (0 to 8)."`
}

// Compile compiles documents to an output format.
type Compile struct {
	cli.Holder
	Reading
	Format   string   `short:"f" long:"format" default:"pdf" description:"The output format (aldvs renderer list)."`
	Output   string   `short:"o" long:"output" description:"The output file; - is standard output."`
	Dir      string   `short:"d" long:"output-dir" description:"The directory of the output files; created if missing."`
	Options  []string `short:"O" long:"option" description:"A renderer option: name=value (aldvs renderer list); repeatable."`
	Quiet    bool     `short:"q" long:"quiet" description:"Show errors only."`
	Verbose  bool     `short:"v" long:"verbose" description:"Show the information diagnostics, with their codes."`
	Progress string   `long:"progress" default:"auto" description:"The spinner and the bar: auto, always or never; auto shows them on a terminal."`
	Theme    string   `long:"theme" description:"The theme: NAME or NAME@VERSION, looked up in --theme-dir; default is the built-in theme."`
	cli.ThemeDirOptions
	Lang string `long:"lang" description:"The language of the labels (aldvs lang list); the document's lang if not given, then en."`
	cli.LangDirOption
	Args struct {
		Files []string `positional-arg-name:"FILE" description:"The documents; - is standard input."`
	} `positional-args:"yes"`
}

// Parse prints the syntax tree.
type Parse struct {
	cli.Holder
	Representation string `short:"r" long:"representation" default:"ast" description:"The tree representation: ast or asg."`
	Reading
	Args struct {
		File string `positional-arg-name:"FILE" required:"1" description:"The document; - is standard input."`
	} `positional-args:"yes"`
}

func safeMode(s string) (preprocessor.Mode, error) {
	switch s {
	case "unsafe":
		return preprocessor.Unsafe, nil
	case "safe", "":
		return preprocessor.Safe, nil
	case "server":
		return preprocessor.Server, nil
	case "secure":
		return preprocessor.Secure, nil
	}
	return 0, fmt.Errorf("unknown safe mode %q: use unsafe, safe, server or secure", s)
}

func attributes(list []string) (map[string]string, error) {
	m := map[string]string{}
	for _, a := range list {
		name, value, _ := strings.Cut(a, "=")
		if p, ok := strings.CutPrefix(name, "!"); ok {
			name, value = p+"!", ""
		}
		if strings.TrimSuffix(name, "!") == "" {
			return nil, fmt.Errorf("attribute %q has no name", a)
		}
		name = strings.ToLower(name)
		base := strings.TrimSuffix(name, "!")
		delete(m, base)
		delete(m, base+"!")
		m[name] = value
	}
	return m, nil
}

// load reads and parses one document, and prints the diagnostics.
func load(ctx context.Context, env *cli.Env, u *ui.UI, file string, attrs map[string]string, mode preprocessor.Mode, lang languageOptions) (*ast.Document, error) {
	var src []byte
	var err error
	name, dir := "<stdin>", ""
	if file == "-" {
		src, err = readAll(env.Stdin)
	} else {
		name, dir = filepath.Base(file), filepath.Dir(file)
		var f *os.File
		if f, err = os.Open(file); err == nil {
			src, err = readAll(f)
			_ = f.Close()
		}
	}
	if err != nil {
		return nil, err
	}
	o := parser.Options{Mode: mode, Attributes: attrs, Strict: lang.strict, Version: lang.version}
	if lang.strict && strings.EqualFold(filepath.Ext(file), ".adox") {
		// an .adox file is meant to use the extensions: the option does not apply to it
		o.Strict = false
		_, _ = fmt.Fprintf(env.Stderr, "warning: --strict is ignored for %s: an .adox file is meant to use extensions\n", name)
	}
	if dir != "" {
		var root *os.Root
		dir, o.Dir, err = base(file, lang.parents)
		if err != nil {
			return nil, err
		}
		root, err = os.OpenRoot(dir)
		if err != nil {
			return nil, err
		}
		defer func() { _ = root.Close() }()
		o.Root = root
	}
	doc, diags := parser.Parse(ctx, name, src, o)
	for _, d := range diags {
		if d.Fatal() {
			return nil, fmt.Errorf("line %d: %s: %s", d.Span.Start.Line, d.Code, d.Message)
		}
		u.Diagnostic(diagnostic(name, d.Span, "", d.Code, d.Message))
	}
	for _, d := range resolve.Document(doc) {
		u.Diagnostic(diagnostic(name, d.Span, "", d.Code, d.Message))
	}
	return doc, nil
}

// languageOptions are what the command line says about the extensions of
// aldvs: whether a .adoc file may use them, and the version that a
// document's :aldvs-min-version: is compared with ("" for none).
type languageOptions struct {
	strict  bool
	version string
	parents int // --allow-parents
}

// maxParents bounds --allow-parents (B-44, T-01).
const maxParents = 8

func parents(n int) (int, error) {
	if n < 0 || n > maxParents {
		return 0, fmt.Errorf("--allow-parents: 0 to %d levels", maxParents)
	}
	return n, nil
}

// base gives the directory that the reads of a document are confined to,
// n levels above the document's, and the document's directory inside it
// (slash-separated, "" when n is 0).
func base(file string, n int) (dir, sub string, err error) {
	dir = filepath.Dir(file)
	if n == 0 {
		return dir, "", nil
	}
	if dir, err = filepath.Abs(dir); err != nil {
		return "", "", err
	}
	var parts []string
	for range n {
		up := filepath.Dir(dir)
		if up == dir {
			return "", "", fmt.Errorf("--allow-parents %d: %s has fewer directories above it", n, filepath.Dir(file))
		}
		parts = append([]string{filepath.Base(dir)}, parts...)
		dir = up
	}
	return dir, path.Join(parts...), nil
}

// language reads --strict and the version to compare with: the version of
// the build; on a build from a checkout, --assume-version or the variable
// ALDVS_ASSUME_VERSION (the option wins). A release build refuses the option
// and ignores the variable, with a warning.
func language(strict bool, assumeFlag string, stderr io.Writer) (languageOptions, error) {
	assumed, fromFlag := assumeFlag, assumeFlag != ""
	if !fromFlag {
		assumed = os.Getenv("ALDVS_ASSUME_VERSION")
	}
	if assumed != "" {
		if _, err := metadata.ParseVersion(assumed); err != nil {
			return languageOptions{}, fmt.Errorf("the assumed version: %w", err)
		}
	}
	v, ok := metadata.Effective(assumed)
	if !ok {
		if fromFlag {
			return languageOptions{}, errors.New("--assume-version is not available in a release build")
		}
		_, _ = fmt.Fprintln(stderr, "warning: ALDVS_ASSUME_VERSION is ignored in a release build")
		v = metadata.Version
	}
	return languageOptions{strict: strict, version: v}, nil
}

// diagnostic is a diagnostic of the parser, the resolver or a renderer as the
// command line shows it.
func diagnostic(file string, sp ast.Span, severity, code, msg string) ui.Diag {
	if sp.Start.File != "" {
		file = sp.Start.File
	}
	return ui.Diag{File: file, Line: sp.Start.Line, Col: sp.Start.Col, Severity: severity, Code: code, Message: msg}
}

func readAll(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, errors.New("no input")
	}
	b, err := io.ReadAll(io.LimitReader(r, maxInput+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxInput {
		return nil, fmt.Errorf("the input is larger than %d bytes", maxInput)
	}
	return b, nil
}

// Execute implements flags.Commander.
func (c *Parse) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	if c.Representation != "ast" && c.Representation != "asg" {
		return fmt.Errorf("the tree representation %q is not available: ast or asg", c.Representation)
	}
	mode, err := safeMode(c.Safe)
	if err != nil {
		return err
	}
	attrs, err := attributes(c.Attributes)
	if err != nil {
		return err
	}
	lang, err := language(c.Strict, c.AssumeVersion, env.Stderr)
	if err != nil {
		return err
	}
	if lang.parents, err = parents(c.Parents); err != nil {
		return err
	}
	doc, err := load(context.Background(), env, ui.New(env.Stderr, ui.Options{Progress: "never"}), c.Args.File, attrs, mode, lang)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(env.Stdout)
	enc.SetIndent("", "  ")
	if c.Representation == "asg" {
		node, notes := asg.Document(doc)
		for _, n := range notes {
			_, _ = fmt.Fprintln(env.Stderr, n)
		}
		return enc.Encode(node)
	}
	return enc.Encode(doc)
}

func (c *Compile) target(file string, info render.Info) string {
	var dest, name string

	switch {
	case c.Output == "-" || (c.Output == "" && c.Dir == "" && file == "-"):
		return ""
	case c.Output != "":
		dest, name = filepath.Dir(c.Output), filepath.Base(c.Output)
	default:
		dest = c.Dir
		if dest == "" {
			dest = filepath.Dir(file)
		}
		stem := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
		ext := ""
		if len(info.Extensions) > 0 {
			ext = info.Extensions[0]
		}
		name = stem + ext
	}

	return filepath.Join(dest, name)
}

func (c *Compile) targets(info render.Info) ([]string, error) {
	var inputs []os.FileInfo
	for _, file := range c.Args.Files {
		if file != "-" {
			if st, err := os.Stat(file); err == nil {
				inputs = append(inputs, st)
			}
		}
	}
	seen := map[string]string{}
	targets := make([]string, len(c.Args.Files))
	for i, file := range c.Args.Files {
		target := c.target(file, info)
		targets[i] = target
		if target == "" {
			continue
		}
		key, err := filepath.Abs(target)
		if err != nil {
			return nil, err
		}
		if dir, e := filepath.EvalSymlinks(filepath.Dir(key)); e == nil {
			key = filepath.Join(dir, filepath.Base(key))
		}
		if prev, ok := seen[key]; ok {
			return nil, fmt.Errorf("%q and %q share output %q", prev, file, target)
		}
		seen[key] = file
		st, err := os.Stat(target)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, in := range inputs {
			if os.SameFile(in, st) {
				return nil, fmt.Errorf("output %q would overwrite an input", target)
			}
		}
	}
	return targets, nil
}

// Execute implements flags.Commander.
func (c *Compile) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	switch {
	case len(c.Args.Files) == 0:
		return errors.New("no input files given")
	case c.Output != "" && c.Dir != "":
		return errors.New("use -o or -d, not both")
	case c.Output != "" && len(c.Args.Files) > 1:
		return errors.New("-o takes one input: use -d for several")
	}
	opts := map[string]string{}
	for _, o := range c.Options {
		k, v, ok := strings.Cut(o, "=")
		if !ok || k == "" {
			return fmt.Errorf("option %q: write name=value", o)
		}
		opts[k] = v
	}
	r, err := env.Renderer(c.Format)
	if err != nil {
		return err
	}
	mode, err := safeMode(c.Safe)
	if err != nil {
		return err
	}
	attrs, err := attributes(c.Attributes)
	if err != nil {
		return err
	}
	lang, err := language(c.Strict, c.AssumeVersion, env.Stderr)
	if err != nil {
		return err
	}
	if lang.parents, err = parents(c.Parents); err != nil {
		return err
	}
	if !slices.Contains([]string{"auto", "always", "never"}, c.Progress) && c.Progress != "" {
		return fmt.Errorf("--progress %q: use auto, always or never", c.Progress)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	u := ui.New(env.Stderr, ui.Options{Quiet: c.Quiet, Verbose: c.Verbose, Progress: c.Progress})
	info, err := r.Info(ctx)
	if err != nil {
		return err
	}
	targets, err := c.targets(info)
	if err != nil {
		return err
	}
	packs, err := c.themePacks(ctx, env, mode, u.Fetched)
	if err != nil {
		return err
	}
	cat, err := c.catalog(env)
	if err != nil {
		return err
	}
	failed := 0
	var last error
	for i, file := range c.Args.Files {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		u.File(file)
		out := ""
		err := c.one(ctx, env, u, &out, r, file, targets[i], attrs, opts, mode, lang, packs, cat)
		u.Done(out, err)
		if err != nil {
			failed++
			last = fmt.Errorf("%s: %w", file, err)
			if len(c.Args.Files) > 1 {
				_, _ = fmt.Fprintf(env.Stderr, "aldvs: %v\n", last)
			}
		}
	}
	u.Summary(len(c.Args.Files)-failed, failed)
	switch {
	case failed == 0:
		return nil
	case len(c.Args.Files) == 1:
		return last
	}
	return fmt.Errorf("%d of %d documents failed", failed, len(c.Args.Files))
}

// one converts one document.
func (c *Compile) one(ctx context.Context, env *cli.Env, u *ui.UI, shown *string, r render.Renderer, file, target string, attrs, options map[string]string, mode preprocessor.Mode, lang languageOptions, packs []render.ThemePack, cat *locale.Catalog) error {
	doc, err := load(ctx, env, u, file, attrs, mode, lang)
	if err != nil {
		return err
	}
	// where the output goes: a directory, the name in it, and whether to copy it to standard output
	toStdout := target == ""
	dest, name := filepath.Split(target)
	if dest == "" {
		dest = "."
	}
	if toStdout {
		if dest, err = os.MkdirTemp("", "aldvs-"); err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(dest) }()
		name = "stdout"
	} else if c.Dir != "" {
		if err := os.MkdirAll(dest, 0o750); err != nil {
			return err
		}
	}
	// assets (images) are read from the directory of the source, confined to
	// it; the secure mode reads none
	assets, assetDir := "", ""
	if mode != preprocessor.Secure && file != "-" {
		if assets, assetDir, err = base(file, lang.parents); err != nil {
			return err
		}
	}
	host, err := render.NewDirHost(dest, assets)
	if err != nil {
		return err
	}
	host.AssetDir = assetDir
	host.Watch = &watcher{u, file, map[string]bool{}}
	*shown = "stdout"
	if !toStdout {
		*shown = filepath.Join(dest, name)
	}
	defer func() { _ = host.Close() }()
	opts := maps.Clone(options)
	opts["output"] = name
	labels, labelLang, err := c.labels(env, cat, doc.Attributes["lang"])
	if err != nil {
		return err
	}
	req := render.Request{Document: doc, Options: opts, ThemeRef: c.Theme, ThemePacks: packs, Labels: labels, LabelLang: labelLang}
	err = render.Run(ctx, r, req, host)
	if err != nil {
		return err
	}
	if toStdout {
		entries, err := os.ReadDir(dest)
		if err != nil {
			return err
		}
		if len(entries) != 1 || entries[0].Name() != name {
			return errors.New("stdout requires one output file: use -d for additional assets")
		}
		f, err := os.Open(filepath.Join(dest, name))
		if err != nil {
			return err
		}
		_, err = io.Copy(env.Stdout, f)
		return errors.Join(err, f.Close())
	}
	return nil
}

// watcher gives what a renderer reports to the command line.
type watcher struct {
	*ui.UI
	file string
	seen map[string]bool
}

// Diagnostic shows a diagnostic once: the renderer says it when the block is
// built, and the host says it again when the work is done.
func (w *watcher) Diagnostic(d render.Diagnostic) {
	k := fmt.Sprint(d.Span, d.Severity, d.Code, d.Message)
	if w.seen[k] {
		return
	}
	w.seen[k] = true
	w.UI.Diagnostic(diagnostic(w.file, d.Span, d.Severity.String(), d.Code, d.Message))
}

// catalog reads the language files of --lang-dir; the embedded ones are always there.
func (c *Compile) catalog(env *cli.Env) (*locale.Catalog, error) {
	if c.LangDir == "" {
		cat, _ := locale.NewCatalog(nil)
		return cat, nil
	}
	if st, err := os.Stat(c.LangDir); err != nil || !st.IsDir() {
		if err == nil {
			err = fmt.Errorf("%s is not a directory", c.LangDir)
		}
		return nil, fmt.Errorf("--lang-dir: %w", err)
	}
	cat, errs := locale.NewCatalog(os.DirFS(c.LangDir))
	for _, e := range errs {
		_, _ = fmt.Fprintf(env.Stderr, "aldvs: %s: %v\n", c.LangDir, e)
	}
	return cat, nil
}

// labels returns the labels of --lang, else of the document's lang, else of
// en. A language asked for on the command line must exist; the document's own
// only gives a warning and English labels.
func (c *Compile) labels(env *cli.Env, cat *locale.Catalog, docLang string) (map[string]string, string, error) {
	tag, fromFlag := c.Lang, c.Lang != ""
	if !fromFlag {
		tag = docLang
	}
	if tag == "" {
		tag = "en"
	}
	l, err := cat.Labels(tag)
	var missing *locale.NotFoundError
	switch {
	case err == nil:
	case fromFlag:
		return nil, "", fmt.Errorf("--lang: %w", err)
	case errors.As(err, &missing):
		_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: %v\n", err)
	default:
		_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: lang %q is not a language tag: the labels are in English\n", tag)
		l, _ = cat.Labels("en")
	}
	return l.All(), l.Tag(), nil
}

// themePacks finds the packs of --theme in --theme-dir: the theme and what it
// extends, but the built-in default theme, which the renderer has.
func (c *Compile) themePacks(ctx context.Context, env *cli.Env, mode preprocessor.Mode, onPack func(key string, cached bool)) ([]render.ThemePack, error) {
	if mode == preprocessor.Secure && remotetheme.IsRemote(c.ThemeDir) {
		return nil, fmt.Errorf("--theme-dir: remote themes are forbidden in secure safe mode")
	}
	if c.Theme == "" {
		return nil, nil
	}
	ref, err := theme.ParseRef(c.Theme)
	if err != nil {
		return nil, fmt.Errorf("--theme: %w", err)
	}
	res, err := cli.ResolveTheme(ctx, env, c.ThemeDirOptions, ref, onPack)
	if err != nil {
		return nil, fmt.Errorf("--theme: %w", err)
	}
	packs, err := cli.ThemePacks(res)
	if err != nil {
		return nil, fmt.Errorf("--theme: %w", err)
	}
	return packs, nil
}
