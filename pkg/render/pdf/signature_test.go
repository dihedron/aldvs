package pdf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/render"
	"github.com/dihedron/aldvs/pkg/render/common"
)

func renderAdocPDF(t *testing.T, src string, opts map[string]string) ([]byte, []render.Diagnostic, error) {
	t.Helper()
	doc, pdiags := parser.Parse(context.Background(), "sig.adoc", []byte(src), parser.Options{})
	for _, d := range pdiags {
		if d.Fatal() {
			t.Fatalf("parse failed: %s", d)
		}
	}
	if opts == nil {
		opts = map[string]string{}
	}
	opts["compress"] = "false"
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	err = render.Run(context.Background(), New(), render.Request{Document: doc, Options: opts}, h)
	if err != nil {
		return nil, h.Diagnostics(), err
	}
	b, rerr := os.ReadFile(filepath.Join(dest, "document.pdf"))
	return b, h.Diagnostics(), rerr
}

func TestPDFSignatureStandaloneAndMultiGrid(t *testing.T) {
	src := `= Contract
:toc:

== Sign-off

signature::solo[label="Author",name="Alice Smith",role="Lead Engineer",date=true,location="Rome",width=60%,align=center,required=true]

[signatures,cols=2,gap=10mm]
--
signature::rev1[label="Reviewer 1",name="Bob Jones",role="Security"]
signature::rev2[label="Reviewer 2",name="Carol Lee",role="Legal"]
signature::final[label="Final Approver",name="Dan Kim",role="VP",lock=all]
--
`
	rawBytes, diags, err := renderAdocPDF(t, src, nil)
	if err != nil {
		t.Fatalf("render PDF: %v (diags=%v)", err, diags)
	}
	raw := string(rawBytes)
	// Must have exactly 4 /FT /Sig widgets (not duplicated across ToC pass 1 and pass 2!).
	if got := strings.Count(raw, "/FT /Sig"); got != 4 {
		t.Fatalf("expected 4 /FT /Sig widgets, got %d", got)
	}
	for _, want := range []string{
		"/T (solo)",
		"/T (rev1)",
		"/T (rev2)",
		"/T (final)",
		"/Ff 2",
		"/SigFieldLock",
		"/Action /All",
		"/AcroForm",
		"/SigFlags 0",
		"/F 4",
		"/Subtype /Form",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("PDF missing %q", want)
		}
	}
	for _, forbid := range []string{"/NeedAppearances", "/AA "} {
		if strings.Contains(raw, forbid) {
			t.Errorf("PDF contains forbidden %q", forbid)
		}
	}
}

func TestPDFSignatureInkOnlyAndTableCellsAndRTL(t *testing.T) {
	// 1. Ink-only (digital=false) emits NO AcroForm or /FT /Sig.
	inkSrc := "= Ink\n\nsignature::ink[label=\"Sign here\",digital=false,date=true]\n"
	rawBytes, _, err := renderAdocPDF(t, inkSrc, nil)
	if err != nil {
		t.Fatalf("ink render: %v", err)
	}
	if strings.Contains(string(rawBytes), "/AcroForm") || strings.Contains(string(rawBytes), "/FT /Sig") {
		t.Fatal("digital=false unexpectedly emitted /AcroForm or /FT /Sig")
	}

	// 2. Table cells (a|) emit interactive signature widgets cleanly.
	tblSrc := `= Approvals

[cols="2,3",options="header"]
|===
| Approver | Signature

| Alice
a| signature::t_alice[label="",height=16mm,date=true]

| Bob
a| signature::t_bob[label="",height=16mm,lock=all]
|===
`
	rawBytes, _, err = renderAdocPDF(t, tblSrc, nil)
	if err != nil {
		t.Fatalf("table signature render: %v", err)
	}
	raw := string(rawBytes)
	if strings.Count(raw, "/FT /Sig") != 2 || !strings.Contains(raw, "/T (t_alice)") || !strings.Contains(raw, "/T (t_bob)") {
		t.Fatalf("table cell signature widgets missing")
	}

	// 3. Repeating table header containing signature:: fails with signature.in-header.
	hdrSrc := "[cols=\"1\",options=\"header\"]\n|===\na| signature::bad_hdr[]\n\n| body\n|===\n"
	_, diags, err := renderAdocPDF(t, hdrSrc, nil)
	if err == nil {
		t.Fatal("expected error for signature:: inside repeating table header")
	}
	foundCode := false
	for _, d := range diags {
		if d.Code == "signature.in-header" {
			foundCode = true
		}
	}
	if !foundCode {
		t.Errorf("expected signature.in-header diagnostic, got %v", diags)
	}

	// 4. RTL + PDF/A-3b + PDF/UA-1.
	rtlSrc := "= RTL\n:dir: rtl\n\n[signatures,cols=2]\n--\nsignature::rtl1[label=\"One\"]\nsignature::rtl2[label=\"Two\"]\n--\n"
	rawBytes, _, err = renderAdocPDF(t, rtlSrc, map[string]string{"pdfa": "3b", "pdfua": "1"})
	if err != nil {
		t.Fatalf("RTL PDF/A+UA render: %v", err)
	}
	raw = string(rawBytes)
	for _, want := range []string{"/FT /Sig", "/S /Form", "/Type /OBJR", "/StructParent ", "/Tabs /S"} {
		if !strings.Contains(raw, want) {
			t.Errorf("PDF/A+UA RTL output missing %q", want)
		}
	}
}

func TestPDFSignatureValidationAndLimits(t *testing.T) {
	// Duplicate explicit ID fails.
	_, diags, err := renderAdocPDF(t, "signature::dup[]\n\nsignature::dup[]\n", nil)
	if err == nil || len(diags) == 0 || diags[0].Code != "signature.duplicate-id" {
		t.Fatalf("expected signature.duplicate-id, got err=%v diags=%v", err, diags)
	}

	// Invalid / injection ID fails.
	_, diags, err = renderAdocPDF(t, "signature::bad.id[]\n", nil)
	if err == nil || len(diags) == 0 || diags[0].Code != "signature.id" {
		t.Fatalf("expected signature.id, got err=%v diags=%v", err, diags)
	}

	// > MaxSignatures fails with signature.limit.
	var sb strings.Builder
	for i := 0; i <= common.MaxSignatures; i++ {
		fmt.Fprintf(&sb, "signature::s%d[]\n\n", i)
	}
	_, diags, err = renderAdocPDF(t, sb.String(), nil)
	if err == nil {
		t.Fatal("expected signature.limit error")
	}
	foundLimit := false
	for _, d := range diags {
		if d.Code == "signature.limit" {
			foundLimit = true
		}
	}
	if !foundLimit {
		t.Errorf("expected signature.limit diagnostic, got %v", diags)
	}

	// Unexpected block inside [signatures] warns and continues cleanly.
	_, diags, err = renderAdocPDF(t, "[signatures]\n--\nnot a signature\n\nsignature::ok1[]\n--\n", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	foundWarn := false
	for _, d := range diags {
		if d.Code == "signature.unexpected-block" {
			foundWarn = true
		}
	}
	if !foundWarn {
		t.Errorf("expected signature.unexpected-block warning, got %v", diags)
	}
}

// A digital signature area narrower than the 20 mm minimum (T-SIG-03) must
// fail with signature.too-narrow, not lose its field silently; an ink-only
// box has no field and is accepted at any width.
func TestPDFSignatureTooNarrowForAField(t *testing.T) {
	table := func(attrs string) string {
		return "[cols=\"40,40,1\"]\n|===\n|x|y a|signature::n[" + attrs + "]\n|===\n"
	}
	_, diags, err := renderAdocPDF(t, table(`label="",height=10mm`), nil)
	if err == nil {
		t.Fatal("expected an error for a field narrower than 20 mm")
	}
	found := false
	for _, d := range diags {
		if d.Code == "signature.too-narrow" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected signature.too-narrow, got %v", diags)
	}

	if _, diags, err = renderAdocPDF(t, table(`label="",height=10mm,digital=false`), nil); err != nil {
		t.Fatalf("ink-only box in a narrow cell: %v (diags=%v)", err, diags)
	}
}
