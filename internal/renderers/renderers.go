// Package renderers builds the registry of the renderers built into the
// command.
package renderers

import (
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/docx"
	"github.com/dihedron/aldvs/pkg/render/epub"
	"github.com/dihedron/aldvs/pkg/render/html"
	"github.com/dihedron/aldvs/pkg/render/pdf"
	"github.com/dihedron/aldvs/pkg/render/text"
)

// New returns a registry with every built-in renderer.
func New() (*render.Registry, error) {
	reg := render.NewRegistry()
	for _, r := range []render.Renderer{text.New(), pdf.New(), docx.New(), html.New(), epub.New()} {
		if err := reg.Register(r); err != nil {
			return nil, err
		}
	}
	return reg, nil
}
