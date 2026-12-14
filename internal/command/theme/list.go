package theme

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/remotetheme"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// List lists the themes available in --theme-dir (local directory or remote
// themes.json repository) along with the built-in default theme.
type List struct {
	cli.Holder
	cli.ThemeDirOptions
}

type listRow struct {
	name        string
	ver         theme.Version
	key         string
	source      string
	extends     string
	description string
}

// Execute implements flags.Commander.
func (c *List) Execute([]string) error {
	env, err := c.Env()
	if err != nil {
		return err
	}
	builtin := defaulttheme.Pack()
	rows := []listRow{{
		name:        builtin.Manifest.Name,
		ver:         builtin.Manifest.Version,
		key:         builtin.Manifest.Key(),
		source:      "built-in",
		extends:     "-",
		description: builtin.Manifest.Description,
	}}

	dir := c.ThemeDir
	if dir == "" {
		dir = "."
	}
	if remotetheme.IsRemote(dir) {
		idx, _, err := remotetheme.FetchIndex(context.Background(), dir, cli.RemoteOptions(env, c.ThemeDirOptions, nil))
		if err != nil {
			return err
		}
		for _, e := range idx.Themes {
			ext := e.Extends
			if ext == "" {
				ext = "default"
			}
			rows = append(rows, listRow{
				name:        e.Name,
				ver:         e.SemVer(),
				key:         e.Key(),
				source:      "remote",
				extends:     ext,
				description: e.Description,
			})
		}
	} else {
		cat, errs := theme.ScanDir(dir, builtin)
		for _, e := range errs {
			_, _ = fmt.Fprintf(env.Stderr, "aldvs: warning: %v\n", e)
		}
		for _, p := range cat.Packs() {
			if p == builtin {
				continue
			}
			ext := p.Manifest.Extends.String()
			if ext == "" {
				ext = "-"
			}
			rows = append(rows, listRow{
				name:        p.Manifest.Name,
				ver:         p.Manifest.Version,
				key:         p.Manifest.Key(),
				source:      "directory",
				extends:     ext,
				description: p.Manifest.Description,
			})
		}
	}

	slices.SortFunc(rows, func(a, b listRow) int {
		if c := strings.Compare(a.name, b.name); c != 0 {
			return c
		}
		return a.ver.Compare(b.ver)
	})

	for _, r := range rows {
		_, _ = fmt.Fprintf(env.Stdout, "%s\t%s\t%s\t%s\n", r.key, r.source, r.extends, r.description)
	}
	return nil
}
