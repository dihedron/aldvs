package epub

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
)

func TestEPUBSignatureRendering(t *testing.T) {
	src := `= Signed Book
:doctype: book

== Approvals

[signatures,cols=2]
--
signature::author[label="Author",name="Jane Doe",role="Writer",date=true]
signature::editor[label="Editor",name="John Smith",digital=false]
--
`
	_, files, diags := convert(t, src, nil, "")
	for _, d := range diags {
		if d.Severity == render.SeverityError {
			t.Errorf("unexpected error diagnostic: %+v", d)
		}
	}
	var foundMarkup, foundCSS bool
	for name, content := range files {
		if strings.HasSuffix(name, ".xhtml") && strings.Contains(content, `class="signatures"`) && strings.Contains(content, `data-signature-id="author"`) && strings.Contains(content, `signature-ink`) {
			foundMarkup = true
		}
		if strings.HasSuffix(name, ".css") && strings.Contains(content, `.signature-box`) && strings.Contains(content, `.signatures`) {
			foundCSS = true
		}
	}
	if !foundMarkup {
		t.Error("expected signature markup in EPUB chapter XHTML")
	}
	if !foundCSS {
		t.Error("expected signature styles in EPUB stylesheet")
	}
}
