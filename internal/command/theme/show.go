package theme

import (
	"fmt"
	"os"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// Show writes the effective theme.
type Show struct {
	cli.Holder
	ThemeDir string `long:"theme-dir" default:"." description:"The directory of theme packs, NAME-VERSION.zip."`
	NoColour bool   `long:"no-colour" description:"No colour, even on a terminal; the comments stay."`
	NoColor  bool   `long:"no-color" hidden:"true" description:"Alias of --no-colour."`
	Args     struct {
		Theme string `positional-arg-name:"THEME" required:"1" description:"NAME or NAME@VERSION; default is the built-in theme."`
	} `positional-args:"yes"`
}

// Execute implements flags.Commander.
func (c *Show) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	ref, err := theme.ParseRef(c.Args.Theme)
	if err != nil {
		return err
	}
	cat, errs := theme.ScanDir(c.ThemeDir, defaulttheme.Pack())
	for _, e := range errs {
		_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: %v\n", e)
	}
	res, err := cat.Resolve(ref)
	if err != nil {
		return err
	}
	return res.Show(env.Stdout, !c.NoColour && !c.NoColor && isTerminal(env.Stdout))
}

// isTerminal reports whether w is a terminal.
func isTerminal(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	st, err := f.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0 && os.Getenv("NO_COLOR") == ""
}
