// Package diagrams registers every diagram type; import it for its effect.
package diagrams

import (
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/architecture"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/c4"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/class"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/cynefin"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/er"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/flowchart"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/gantt"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/gitgraph"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/info"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/journey"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/kanban"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/mindmap"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/packet"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/pie"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/quadrant"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/radar"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/requirement"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/sankey"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/sequence"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/state"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/timeline"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/treemap"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/treeview"
	_ "github.com/dihedron/aldvs/internal/mermaid/diagrams/xychart"
)
