package html

import (
	"fmt"

	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
	"github.com/dihedron/aldvs/pkg/theme"
)

// resolveTheme loads the theme a request names with the packs it brings.
func resolveTheme(req render.Request) (*theme.Resolved, error) {
	res, err := common.ResolveTheme(req.ThemeRef, req.ThemePacks)
	if err != nil {
		return nil, fmt.Errorf("html5: the theme is not valid: %w", err)
	}
	return res, nil
}
