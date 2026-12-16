package er

import (
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
)

func init() { diagram.Register("er", render.Diagram(Parse)) }
