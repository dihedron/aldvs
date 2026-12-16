package requirement

import (
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
)

func init() { diagram.Register("requirement", render.Diagram(Parse)) }
