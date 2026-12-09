package html

import (
	"fmt"
	"testing/fstest"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/theme"
	defaulttheme "github.com/dihedron/aldvs/pkg/theme/builtin/default"
)

// resolveTheme loads the theme a request names with the packs it brings.
func resolveTheme(req render.Request) (*theme.Resolved, error) {
	cat := theme.NewCatalog(defaulttheme.Pack())
	root := theme.Ref{Name: "default"}
	if req.ThemeRef != "" {
		r, err := theme.ParseRef(req.ThemeRef)
		if err != nil {
			return nil, err
		}
		root = r
	}
	for _, tp := range req.ThemePacks {
		fsys := make(fstest.MapFS, len(tp.Files))
		for n, b := range tp.Files {
			fsys[n] = &fstest.MapFile{Data: b}
		}
		p, err := theme.PackFromFS(fsys, tp.Path)
		if err != nil {
			return nil, err
		}
		cat.Use(p)
	}
	res, err := cat.Resolve(root)
	if err != nil {
		return nil, fmt.Errorf("html5: the theme is not valid: %w", err)
	}
	return res, nil
}
