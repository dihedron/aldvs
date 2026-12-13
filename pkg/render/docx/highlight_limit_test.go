package docx

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/render/common"
)

// A listing past a highlighting limit is set plain, and one note says so.
func TestHighlightLimitIsReported(t *testing.T) {
	big := "[source,go]\n----\n" + strings.Repeat("x := 1 // padding padding padding\n", common.MaxHighlightBytes/30) + "----\n\n"
	_, diags := convert(t, adoc(t, big+big), nil, "")
	n := 0
	for _, x := range diags {
		if x.Message == common.HighlightLimitMessage {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d notes about the highlighting limit, want 1: %+v", n, diags)
	}
}
