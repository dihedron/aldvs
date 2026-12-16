package class

import (
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/render"
)

func init() { diagram.Register("classDiagram", render.Diagram(Parse)) }
