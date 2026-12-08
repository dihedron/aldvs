// Package lang is the "lang" command: list the language packs, show the
// labels of one, and check language files.
package lang

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dihedron/galley/internal/cli"
	"github.com/dihedron/galley/pkg/locale"
)

// Lang groups the commands on language packs.
type Lang struct {
	List  List  `command:"list" description:"List the languages found: embedded and in a directory."`
	Dump  Dump  `command:"dump" description:"Write the effective labels of a language and where each came from."`
	Check Check `command:"check" description:"Check language files."`
}

func catalog(env *cli.Env, dir string) (*locale.Catalog, error) {
	if dir == "" {
		c, _ := locale.NewCatalog(nil)
		return c, nil
	}
	st, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	c, errs := locale.NewCatalog(os.DirFS(dir))
	for _, e := range errs {
		_, _ = fmt.Fprintf(env.Stderr, "galley: %s: %v\n", dir, e)
	}
	return c, nil
}

// List lists the languages.
type List struct {
	cli.Holder
	LangDir string `long:"lang-dir" description:"A directory of language files, which answer before the embedded ones."`
}

// Execute implements flags.Commander.
func (c *List) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	cat, err := catalog(env, c.LangDir)
	if err != nil {
		return err
	}
	for _, e := range cat.Describe() {
		var where []string
		if e.InDir {
			where = append(where, "directory")
		}
		if e.Builtin {
			where = append(where, "built-in")
		}
		_, _ = fmt.Fprintf(env.Stdout, "%s\t%s\t%s\n", e.Tag, e.Name, strings.Join(where, ", "))
	}
	return nil
}

// Dump writes the labels of a language.
type Dump struct {
	cli.Holder
	LangDir string `long:"lang-dir" description:"A directory of language files, which answer before the embedded ones."`
	Args    struct {
		Lang string `positional-arg-name:"LANG" required:"1" description:"The language tag, such as it or pt-BR."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *Dump) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	cat, err := catalog(env, c.LangDir)
	if err != nil {
		return err
	}
	l, err := cat.Labels(c.Args.Lang)
	if err != nil {
		return err
	}
	for _, k := range locale.Keys() {
		_, _ = fmt.Fprintf(env.Stdout, "%s: %s  # %s\n", k.Key, l.Get(k.Key), l.Source(k.Key))
	}
	return nil
}

// Check checks language files.
type Check struct {
	cli.Holder
	Args struct {
		Files []string `positional-arg-name:"FILE" required:"1" description:"The language files, named TAG.yaml."`
	} `positional-args:"yes"`
}

// maxFile is the largest language file read.
const maxFile = 1 << 20

// Execute implements flags.Commander.
func (c *Check) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	failed := 0
	for _, file := range c.Args.Files {
		if !c.one(env, file) {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d language files do not pass", failed, len(c.Args.Files))
	}
	return nil
}

func (c *Check) one(env *cli.Env, file string) bool {
	b, err := os.ReadFile(file)
	if err == nil && len(b) > maxFile {
		err = fmt.Errorf("larger than %d bytes", maxFile)
	}
	if err != nil {
		_, _ = fmt.Fprintf(env.Stderr, "%s: %v\n", file, err)
		return false
	}
	_, probs := locale.Parse(b, filepath.Base(file))
	good := true
	for _, p := range probs {
		pos := file
		if p.Line > 0 {
			pos = fmt.Sprintf("%s:%d", file, p.Line)
		}
		_, _ = fmt.Fprintf(env.Stderr, "%s: %s: %s\n", pos, p.Severity, p.Message)
		if p.Severity == locale.Error {
			good = false
		}
	}
	if good {
		_, _ = fmt.Fprintf(env.Stdout, "%s: ok\n", file)
	}
	return good
}
