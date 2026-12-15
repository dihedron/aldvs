package pdf

import (
	"bytes"
	"strings"
	"testing"
)

func TestSignatureWidgetAndAcroForm(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPDFWriter(&buf)
	pw.DefaultPageWidth = 595
	pw.DefaultPageHeight = 842

	cs := pw.NewObject()
	page := pw.AddPage(cs, 0)
	apObj, err := pw.NewEmptyAppearanceForm(180, 60)
	if err != nil {
		t.Fatalf("NewEmptyAppearanceForm: %v", err)
	}
	sigObj := pw.NextObject()
	page.Annotations = append(page.Annotations, Annotation{
		Objectnumber: sigObj,
		Subtype:      "Widget",
		Rect:         [4]float64{50, 600, 230, 660},
		Dictionary: Dict{
			"FT": "/Sig",
			"T":  Serialize(String("approver")),
			"TU": Serialize(String("Signature field: Approver (Alice)")),
			"F":  "4",
			"AP": Dict{"N": apObj.Ref()},
			"Lock": Dict{
				"Type":   "/SigFieldLock",
				"Action": "/All",
			},
		},
	})
	pw.AcroFormFields = append(pw.AcroFormFields, sigObj)

	if err := pw.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	raw := buf.String()
	for _, want := range []string{
		"/Subtype /Widget",
		"/FT /Sig",
		"/T (approver)",
		"/TU (Signature field: Approver \\(Alice\\))",
		"/F 4",
		"/P " + page.Objnum.Ref(),
		"/N " + apObj.Ref(),
		"/Subtype /Form",
		"/BBox [0 0 180 60]",
		"/SigFieldLock",
		"/Action /All",
		"/AcroForm",
		"/Fields [" + sigObj.Ref() + "]",
		"/SigFlags 0",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("PDF output missing %q", want)
		}
	}
	for _, forbid := range []string{
		"/NeedAppearances",
		"/A ",
		"/AA ",
		"/V ",
	} {
		if strings.Contains(raw, forbid) {
			t.Errorf("PDF output contains forbidden entry %q", forbid)
		}
	}
}
