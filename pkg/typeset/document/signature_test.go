package document

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

func TestSignatureWidgetShipoutAndPDFUA(t *testing.T) {
	var buf bytes.Buffer
	doc := NewDocument(&buf)
	doc.Format = FormatPDFUA
	doc.Title = "Sign-off"
	doc.RootStructureElement = &StructureElement{Role: "Document"}

	page := doc.NewPage()
	vl := node.NewVList()
	vl.Width = bag.MustSP("60mm")
	vl.Height = bag.MustSP("20mm")
	vl.Attributes = node.H{
		SignatureWidgetAttr: &SignatureWidget{
			Name:        "approver",
			Description: "Signature field: Technical Approver",
			Required:    true,
			LockAll:     true,
		},
	}
	page.OutputAt(bag.MustSP("25mm"), bag.MustSP("200mm"), vl)
	page.Shipout()
	if err := doc.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	raw := buf.String()
	for _, want := range []string{
		"/FT /Sig",
		"/T (approver)",
		"/TU (Signature field: Technical Approver)",
		"/Ff 2",
		"/SigFieldLock",
		"/AcroForm",
		"/S /Form",
		"/Type /OBJR",
		"/StructParent ",
		"/Tabs /S",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("PDF/UA signature output missing %q", want)
		}
	}
}
