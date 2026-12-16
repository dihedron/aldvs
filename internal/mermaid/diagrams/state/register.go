package state

import (
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
)

func init() { diagram.Register("stateDiagram", render.Diagram(Parse)) }
