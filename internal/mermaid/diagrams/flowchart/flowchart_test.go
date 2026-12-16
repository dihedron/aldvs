package flowchart

import (
	"testing"

	"github.com/dihedron/aldvs/internal/mermaid/diagrams/internal/datatest"
)

// allowed are the accepted differences from mermaid, by case.
var allowed = map[string][]string{}

func TestGetData(t *testing.T) {
	cases := datatest.Cases([]string{"testdata/flowchart", "testdata/examples", "testdata/nested",
		datatest.Data("mermaid-port/corpus-real/real")}, "flowchart", "graph", "flowchart-elk")
	datatest.Run(t, Parse, cases, allowed)
}
