// Package defaulttheme is the default theme of galley, the root of every
// theme (one section for each output format, pdf for now), in the
// layout of a theme pack: theme.yaml here, and the fonts it names in the
// fonts directory (a package of its own, which embeds them).
package defaulttheme

import (
	_ "embed"
	"io/fs"
	"strings"
	"sync"

	"github.com/dihedron/galley/pkg/theme"
	"github.com/dihedron/galley/pkg/theme/builtin/default/fonts"
)

// YAML is the manifest of the default theme.
//
//go:embed theme.yaml
var YAML []byte

// pack is the file system of the pack: theme.yaml at the root and the font
// files under fonts/, which are embedded once, by the fonts package.
type pack struct{ fonts fs.FS }

// Open implements fs.FS.
func (p pack) Open(name string) (fs.File, error) {
	if name == theme.ManifestName {
		return openBytes(name, YAML), nil
	}
	if rest, ok := strings.CutPrefix(name, "fonts/"); ok {
		return p.fonts.Open(rest)
	}
	if name == "." || name == "fonts" {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid} // no listing
	}
	return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
}

// Pack returns the default theme as a theme pack.
var Pack = sync.OnceValue(func() *theme.Pack {
	m, err := theme.ParseManifest(YAML)
	if err != nil {
		panic("the default theme is broken: " + err.Error())
	}
	return &theme.Pack{Manifest: m, FS: pack{fonts.FS()}, Path: "built-in default"}
})
