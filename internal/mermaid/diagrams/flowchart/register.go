package flowchart

import (
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
)

func init() {
	draw := render.Diagram(Parse)
	diagram.Register("flowchart-v2", draw)
	// flowchart-elk is a flowchart that always uses ELK.
	diagram.Register("flowchart-elk", func(code string, ctx *diagram.Context) (*scene.Scene, error) {
		c := *ctx
		c.Layout = "elk"
		return draw(code, &c)
	})
}
