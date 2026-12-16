package render

import (
	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
)

// Diagram makes a diagram type's renderer from its parser, for the types
// mermaid draws with its unified renderer (flowchart, class, state, ...).
func Diagram(parse func(code string, cfg *config.Config) (*Data, error)) func(string, *diagram.Context) (*scene.Scene, error) {
	return func(code string, ctx *diagram.Context) (*scene.Scene, error) {
		d, err := parse(code, ctx.Config)
		if err != nil {
			return nil, err
		}
		if d.Title == "" {
			d.Title = ctx.Title
		}
		return Render(d, ctx, Options{})
	}
}
