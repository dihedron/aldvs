package class

import (
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
)

func TestGetData(t *testing.T) {
	cases := datatest.Cases([]string{"testdata/classDiagram", "testdata/nested", datatest.Data("mermaid-port/corpus-real/real")}, "classDiagram", "classDiagram-v2")
	datatest.Run(t, Parse, cases, allowed)
}

// allowed are the differences from mermaid accepted, by case.
var allowed = map[string][]string{
	// The front matter sets class.hierarchicalNamespaces false, which the
	// dumper (getDiagramFromText, not render) does not apply.
	"classDiagram/22": {"nodes", "node label", "node parentId"},
}
