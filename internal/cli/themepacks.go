package cli

import (
	"fmt"

	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/theme"
	defaulttheme "github.com/dihedron/galley/pkg/theme/builtin/default"
)

// ThemePacks returns the packs of a resolved theme as plain data for a
// request, from the root parent to the theme. The built-in default theme is
// left out: every renderer has it.
func ThemePacks(res *theme.Resolved) ([]render.ThemePack, error) {
	builtin := defaulttheme.Pack()
	var out []render.ThemePack
	for _, p := range res.Chain {
		if p == builtin {
			continue
		}
		files, err := p.Files()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Path, err)
		}
		out = append(out, render.ThemePack{Path: p.Path, Files: files})
	}
	return out, nil
}
