package theme

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// checkPack checks a pack in depth: its files, the themes it extends (looked
// for beside it), and its section for the renderer.
func checkPack(env *cli.Env, s render.Themer, file string) bool {
	p, err := theme.OpenPack(file)
	if err != nil {
		_, _ = fmt.Fprintf(env.Stderr, "%s: error: %v\n", file, err)
		return false
	}
	builtin := defaulttheme.Pack()
	cat, errs := theme.ScanDir(filepath.Dir(filepath.Clean(file)), builtin)
	for _, e := range errs {
		_, _ = fmt.Fprintf(env.Stderr, "%s: warning: %v\n", file, e)
	}
	good := true
	for _, pr := range cat.Check(p) {
		_, _ = fmt.Fprintf(env.Stderr, "%s: %s\n", file, pr)
		good = good && !pr.Error
	}
	if pc, ok := s.(render.PackChecker); ok && good {
		cat.Use(p)
		v := p.Manifest.Version
		res, err := cat.Resolve(theme.Ref{Name: p.Manifest.Name, Version: &v})
		if err == nil {
			var packs []render.ThemePack
			if packs, err = cli.ThemePacks(res); err == nil {
				err = pc.CheckPack(context.Background(), theme.Ref{Name: p.Manifest.Name, Version: &v}.String(), packs)
			}
		}
		if err != nil {
			_, _ = fmt.Fprintf(env.Stderr, "%s: error: %v\n", file, err)
			good = false
		}
	}
	if good {
		_, _ = fmt.Fprintf(env.Stdout, "%s: ok\n", file)
	}
	return good
}

// checkRemoteRef resolves ref from a remote --theme-dir and checks every pack
// in its inheritance chain in depth.
func checkRemoteRef(env *cli.Env, s render.Themer, opts cli.ThemeDirOptions, ref theme.Ref) bool {
	res, err := cli.ResolveTheme(context.Background(), env, opts, ref, nil)
	if err != nil {
		_, _ = fmt.Fprintf(env.Stderr, "%s: error: %v\n", ref, err)
		return false
	}
	builtin := defaulttheme.Pack()
	cat := theme.NewCatalog(builtin)
	for _, p := range res.Chain {
		if p != builtin {
			cat.Use(p)
		}
	}
	leaf := res.Chain[len(res.Chain)-1]
	good := true
	for _, pr := range cat.Check(leaf) {
		_, _ = fmt.Fprintf(env.Stderr, "%s: %s\n", ref, pr)
		good = good && !pr.Error
	}
	if pc, ok := s.(render.PackChecker); ok && good {
		packs, err := cli.ThemePacks(res)
		if err == nil {
			err = pc.CheckPack(context.Background(), leaf.Manifest.Key(), packs)
		}
		if err != nil {
			_, _ = fmt.Fprintf(env.Stderr, "%s: error: %v\n", ref, err)
			good = false
		}
	}
	if good {
		_, _ = fmt.Fprintf(env.Stdout, "%s: ok\n", ref)
	}
	return good
}

// Pack makes the zip of a theme directory.
type Pack struct {
	cli.Holder
	Output string `short:"d" long:"output-dir" default:"." description:"The directory the zip is written to."`
	Force  bool   `short:"F" long:"force" description:"Overwrite the zip if it exists."`
	Args   struct {
		Dir string `positional-arg-name:"DIR" required:"1" description:"The theme directory: theme.yaml, fonts/, images/."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *Pack) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	if st, err := os.Stat(c.Args.Dir); err != nil || !st.IsDir() {
		return fmt.Errorf("%s is not a directory", c.Args.Dir)
	}
	p, err := theme.OpenPack(c.Args.Dir)
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := p.WriteZip(&buf); err != nil {
		return err
	}
	if err := os.MkdirAll(c.Output, 0o750); err != nil {
		return err
	}
	dest := filepath.Join(c.Output, p.Manifest.FileName())
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if c.Force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(dest, flags, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists: use --force to overwrite it", dest)
		}
		return err
	}
	if _, err := f.Write(buf.Bytes()); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(env.Stdout, dest)
	return nil
}

// Unpack writes the files of a zip.
type Unpack struct {
	cli.Holder
	Output string `short:"d" long:"output-dir" description:"The directory to write; NAME-VERSION in the current directory if not given."`
	Args   struct {
		Zip string `positional-arg-name:"ZIP" required:"1" description:"The theme pack."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *Unpack) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	p, err := theme.OpenPack(c.Args.Zip)
	if err != nil {
		return err
	}
	dir := c.Output
	if dir == "" {
		dir = p.Manifest.Name + "-" + p.Manifest.Version.String()
	}
	if err := p.Extract(dir); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists: unpack to another directory with -o", dir)
		}
		return err
	}
	_, _ = fmt.Fprintln(env.Stdout, dir)
	return nil
}

// Init starts a theme.
type Init struct {
	cli.Holder
	Version     string `long:"version" default:"0.1.0" description:"The version of the theme."`
	Description string `long:"description" description:"What the theme is for."`
	Extends     string `long:"extends" default:"default" description:"The theme it extends: NAME or NAME@VERSION."`
	Args        struct {
		Name string `positional-arg-name:"NAME" required:"1" description:"The name of the theme; the directory made is NAME."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *Init) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	if _, err := theme.ParseRef(c.Args.Name); err != nil || strings.Contains(c.Args.Name, "@") {
		return fmt.Errorf("%q is not a theme name: use lower case letters, digits and -", c.Args.Name)
	}
	if _, err := theme.ParseVersion(c.Version); err != nil {
		return err
	}
	if _, err := theme.ParseRef(c.Extends); err != nil {
		return err
	}
	desc := c.Description
	if desc == "" {
		desc = "The " + c.Args.Name + " theme."
	}
	manifest := fmt.Sprintf(`name: %s
version: %s
description: %q
# author: Your Name <you@example.org>
extends: %s

# Named fonts: a key, and files in fonts/. See "aldvs theme dump" for what the
# default theme names.
fonts: {}

# Named colours, "#rrggbb"; the rest of the theme uses the name.
colours: {}

# What the theme changes for the PDF; what it leaves out is inherited.
pdf: {}
`, c.Args.Name, c.Version, desc, c.Extends)
	if err := os.Mkdir(c.Args.Name, 0o750); err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists", c.Args.Name)
		}
		return err
	}
	for _, d := range []string{"fonts", "images"} {
		if err := os.Mkdir(filepath.Join(c.Args.Name, d), 0o750); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(c.Args.Name, theme.ManifestName), []byte(manifest), 0o600); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(env.Stdout, c.Args.Name)
	return nil
}
