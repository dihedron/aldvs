package html

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/render"
)

func TestHTMLSignatureStandaloneAndGrid(t *testing.T) {
	src := `= Contract

signature::approver[label="Approved by",name="Ada <Lovelace>",role="CTO & Lead",date=true,location="London",width="60%",height="30mm",align=center]

signature::ink[label="Witness",name="Bob",digital=false]

.Approvals
[signatures,cols=2,gap=10mm]
--
signature::p1[label="Buyer",name="Alice",date="2026-12-14",location="Rome"]
signature::p2[label="Seller",name="Bob",role="Director"]
signature::p3[label="Notary",name="Carol"]
--
`
	files, diags := run(t, adoc(t, src), nil, "")
	out := files["document.html"]

	for _, want := range []string{
		`class="signature-box signature-align-center"`,
		`data-signature-id="approver"`,
		`max-width: 60%; --sig-height: 30mm;`,
		`<figcaption class="signature-label">Approved by</figcaption>`,
		`Ada &lt;Lovelace&gt;`,
		`CTO &amp; Lead`,
		`Place: London`,
		`Date: ____________________`,
		`class="signature-area signature-ink"`,
		`class="signaturesblock"`,
		`<div class="title">Approvals</div>`,
		`<div class="signatures" style="--sig-cols: 2; --sig-gap: 10mm;">`,
		`data-signature-id="p1"`,
		`data-signature-id="p2"`,
		`data-signature-id="p3"`,
		`Date: 2026-12-14`,
		`Place: Rome`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in HTML output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Ada <Lovelace>") {
		t.Error("unescaped HTML in signer name")
	}
	var sawVisualInfo bool
	for _, d := range diags {
		if d.Severity == render.SeverityError {
			t.Errorf("unexpected error diagnostic: %+v", d)
		}
		if d.Code == "signature.non-pdf-visual-only" {
			sawVisualInfo = true
		}
	}
	if !sawVisualInfo {
		t.Error("expected signature.non-pdf-visual-only info diagnostic")
	}
}

func TestHTMLSignatureTableAndDiagnostics(t *testing.T) {
	t.Run("table cell body succeeds and nested signatures warns", func(t *testing.T) {
		src := `[cols="1,2"]
|===
| Party | Signature

| Buyer
a| signature::buyer[label="Buyer",name="Alice"]

| Bad
a|
[signatures]
--
signature::nested[label="Nested"]
--
|===
`
		files, diags := run(t, adoc(t, src), nil, "")
		if !strings.Contains(files["document.html"], `data-signature-id="buyer"`) {
			t.Fatal("expected buyer signature inside table cell")
		}
		var sawWarn bool
		for _, d := range diags {
			if d.Code == "signature.unexpected-block" {
				sawWarn = true
			}
		}
		if !sawWarn {
			t.Errorf("expected signature.unexpected-block warning, got %+v", diags)
		}
	})

	t.Run("table header rejected", func(t *testing.T) {
		src := `[%header,cols="1"]
|===
a| signature::hdr[label="Bad"]

| Body
|===
`
		dest := t.TempDir()
		h, err := render.NewDirHost(dest, "")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = h.Close() }()
		if err := render.Run(context.Background(), New(), render.Request{Document: adoc(t, src)}, h); err == nil {
			t.Fatal("expected error for signature in table header")
		}
		var saw bool
		for _, d := range h.Diagnostics() {
			if d.Code == "signature.in-header" {
				saw = true
			}
		}
		if !saw {
			t.Errorf("expected signature.in-header diagnostic, got %+v", h.Diagnostics())
		}
	})

	t.Run("duplicate id and empty/unexpected block", func(t *testing.T) {
		src := `[signatures]
--
Not a signature macro.
--
`
		_, diags := run(t, adoc(t, src), nil, "")
		var sawUnexpected, sawEmpty bool
		for _, d := range diags {
			switch d.Code {
			case "signature.unexpected-block":
				sawUnexpected = true
			case "signature.empty":
				sawEmpty = true
			}
		}
		if !sawUnexpected || !sawEmpty {
			t.Errorf("expected unexpected-block and empty warnings, got %+v", diags)
		}

		dupSrc := "signature::dup[label=\"A\"]\n\nsignature::dup[label=\"B\"]\n"
		dest := t.TempDir()
		h, _ := render.NewDirHost(dest, "")
		defer func() { _ = h.Close() }()
		if err := render.Run(context.Background(), New(), render.Request{Document: adoc(t, dupSrc)}, h); err == nil {
			t.Fatal("expected error for duplicate signature id")
		}
	})

	t.Run("css injection sanitized", func(t *testing.T) {
		src := `signature::safe[width="50%;background:red",height="evil()"]` + "\n"
		files, _ := run(t, adoc(t, src), nil, "")
		if strings.Contains(files["document.html"], "background:red") || strings.Contains(files["document.html"], "evil()") {
			t.Fatalf("unsafe CSS length leaked into style attribute:\n%s", files["document.html"])
		}
	})
}
