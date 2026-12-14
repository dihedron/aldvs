// Package theme is the "theme" command: dump the default theme of a renderer,
// a file the user edits, and compile (check) a theme the user wrote.
package theme

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/remotetheme"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
)

// maxTheme is the largest theme file read.
const maxTheme = 16 << 20

// Theme groups the commands on themes.
type Theme struct {
	List   List   `command:"list" description:"List themes available in a directory or remote themes.json repository."`
	Index  Index  `command:"index" description:"Manage a themes.json repository index: init, build, add, remove, list, check."`
	Dump   Dump   `command:"dump" description:"Write the default theme of an output format: the file to copy and edit."`
	Check  Check  `command:"check" description:"Check theme packs (a zip, directory, or remote ref) in depth, or compile theme files."`
	Show   Show   `command:"show" description:"Write the effective theme, each value with the theme it comes from."`
	Pack   Pack   `command:"pack" description:"Make the zip of a theme directory: NAME-VERSION.zip."`
	Unpack Unpack `command:"unpack" description:"Write the files of a theme zip to a directory."`
	Init   Init   `command:"init" description:"Start a theme: a directory with a manifest, fonts/ and images/."`
}

func themer(env *cli.Env, format string) (render.Themer, error) {
	r, err := env.Renderer(format)
	if err != nil {
		return nil, err
	}
	s, ok := r.(render.Themer)
	if !ok {
		return nil, fmt.Errorf("the %s format has no theme", format)
	}
	return s, nil
}

// Dump writes the default theme.
type Dump struct {
	cli.Holder
	Format string `short:"f" long:"format" default:"pdf" description:"The output format (aldvs renderer list)."`
	Output string `short:"o" long:"output" description:"The file to write; standard output if not given."`
	Force  bool   `short:"F" long:"force" description:"Overwrite the output file if it exists."`
}

// Execute implements flags.Commander.
func (c *Dump) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	s, err := themer(env, c.Format)
	if err != nil {
		return err
	}
	b, err := s.DefaultTheme(context.Background())
	if err != nil {
		return fmt.Errorf("the default theme of %s: %w", c.Format, err)
	}
	if c.Output == "" || c.Output == "-" {
		_, err = env.Stdout.Write(b)
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if c.Force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(c.Output, flags, 0o600)
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("%s exists: use --force to overwrite it", c.Output)
		}
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// Check compiles themes.
type Check struct {
	cli.Holder
	cli.ThemeDirOptions
	Format string `short:"f" long:"format" default:"pdf" description:"The output format (aldvs renderer list)."`
	Args   struct {
		Files []string `positional-arg-name:"PACK" required:"1" description:"The theme packs (a zip, directory, or NAME[@VERSION] in --theme-dir), or theme files."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *Check) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	s, err := themer(env, c.Format)
	if err != nil {
		return err
	}
	failed := 0
	for _, file := range c.Args.Files {
		if !c.checkOne(env, s, file) {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d themes do not compile", failed, len(c.Args.Files))
	}
	return nil
}

// checkOne compiles one file or remote theme ref, prints its diagnostics and reports whether it is good.
func (c *Check) checkOne(env *cli.Env, s render.Themer, file string) bool {
	if st, err := os.Stat(file); err == nil {
		if st.IsDir() || strings.HasSuffix(file, ".zip") {
			return checkPack(env, s, file)
		}
	} else if remotetheme.IsRemote(c.ThemeDir) {
		ref, parseErr := theme.ParseRef(file)
		if parseErr != nil {
			_, _ = fmt.Fprintf(env.Stderr, "%s: error: %v\n", file, parseErr)
			return false
		}
		return checkRemoteRef(env, s, c.ThemeDirOptions, ref)
	}
	b, err := readLimited(file)
	if err != nil {
		_, _ = fmt.Fprintf(env.Stderr, "%s: %v\n", file, err)
		return false
	}
	diags, err := s.CheckTheme(context.Background(), b)
	if err != nil {
		_, _ = fmt.Fprintf(env.Stderr, "%s: %v\n", file, err)
		return false
	}
	good := true
	for _, d := range diags {
		_, _ = fmt.Fprintf(env.Stderr, "%s:%d:%d: %s: %s [%s]\n", file, d.Span.Start.Line, d.Span.Start.Col, d.Severity, d.Message, d.Code)
		if d.Severity == render.SeverityError {
			good = false
		}
	}
	if good {
		_, _ = fmt.Fprintf(env.Stdout, "%s: ok\n", file)
	}
	return good
}

func readLimited(file string) ([]byte, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxTheme+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxTheme {
		return nil, fmt.Errorf("the theme is larger than %d bytes", maxTheme)
	}
	return b, nil
}
