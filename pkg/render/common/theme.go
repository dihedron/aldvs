package common

import (
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// ThemeCatalog builds a theme catalog seeded with the built-in default theme
// and every pack from packs, and parses ref (defaulting to "default").
func ThemeCatalog(ref string, packs []render.ThemePack) (*theme.Catalog, theme.Ref, error) {
	cat := theme.NewCatalog(defaulttheme.Pack())
	root := theme.Ref{Name: "default"}
	if ref != "" {
		r, err := theme.ParseRef(ref)
		if err != nil {
			return nil, theme.Ref{}, err
		}
		root = r
	}
	for _, tp := range packs {
		p, err := theme.PackFromFiles(tp.Files, tp.Path)
		if err != nil {
			return nil, theme.Ref{}, err
		}
		cat.Use(p)
	}
	return cat, root, nil
}

// ResolveTheme loads the theme named by ref using the built-in default theme
// and the packs supplied on a render request.
func ResolveTheme(ref string, packs []render.ThemePack) (*theme.Resolved, error) {
	cat, root, err := ThemeCatalog(ref, packs)
	if err != nil {
		return nil, err
	}
	return cat.Resolve(root)
}
