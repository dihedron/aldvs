package docx

import (
	"context"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/render"
)

func parseDoc(t *testing.T, src string) (map[string]string, []render.Diagnostic) {
	t.Helper()
	d, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	resolve.Document(d)
	return convert(t, d, nil, "")
}

func TestDOCXSignatureStandaloneAndGrid(t *testing.T) {
	src := `= Agreement

signature::approver[label="Approved by",name="Ada <Lovelace>",role="CTO & Lead",date=true,location="London",width="60%",height="30mm",align=center]

signature::ink[label="Witness",name="Bob",digital=false,align=right,width="70mm"]

.Approvals
[signatures,cols=2,gap=8mm]
--
signature::p1[label="Buyer",name="Alice",date="2026-12-14",location="Rome"]
signature::p2[label="Seller",name="Bob",role="Director"]
signature::p3[label="Notary",name="Carol"]
--
`
	parts, diags := parseDoc(t, src)
	docXML := parts["word/document.xml"]

	// Must be valid well-formed XML.
	var v any
	if err := xml.Unmarshal([]byte(docXML), &v); err != nil {
		t.Fatalf("document.xml is not valid XML: %v", err)
	}
	for _, want := range []string{
		"Approved by",
		"Ada &lt;Lovelace&gt;",
		"CTO &amp; Lead",
		"Place: London",
		"Date: ____________________",
		`w:val="dashed"`,
		`w:val="center"`,
		`w:cantSplit/`,
		"Approvals",
		"Buyer",
		"Seller",
		"Notary",
		"Date: 2026-12-14",
		"Place: Rome",
	} {
		if !strings.Contains(docXML, want) {
			t.Errorf("missing %q in word/document.xml", want)
		}
	}
	for _, d := range diags {
		if d.Severity == render.SeverityError {
			t.Errorf("unexpected error diagnostic: %+v", d)
		}
	}
}

func TestDOCXSignatureTableAndErrors(t *testing.T) {
	t.Run("table cell body and warnings", func(t *testing.T) {
		src := `[cols="1,2"]
|===
| Role | Signature

| Buyer
a| signature::buyer[label="Buyer",name="Alice"]

| Bad
a|
[signatures]
--
signature::nested[label="Nested"]
--
|===

[signatures]
--
Just a paragraph.
--
`
		parts, diags := parseDoc(t, src)
		var v any
		if err := xml.Unmarshal([]byte(parts["word/document.xml"]), &v); err != nil {
			t.Fatalf("invalid XML: %v", err)
		}
		if !strings.Contains(parts["word/document.xml"], "Alice") {
			t.Error("expected buyer signature inside table cell")
		}
		var sawUnexpected, sawEmpty bool
		for _, d := range diags {
			if d.Code == "signature.unexpected-block" {
				sawUnexpected = true
			}
			if d.Code == "signature.empty" {
				sawEmpty = true
			}
		}
		if !sawUnexpected || !sawEmpty {
			t.Errorf("expected unexpected-block and empty warnings, got %+v", diags)
		}
	})

	t.Run("table header rejected", func(t *testing.T) {
		src := `[%header,cols="1"]
|===
a| signature::hdr[label="Bad"]

| Body
|===
`
		d, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
		resolve.Document(d)
		dest := t.TempDir()
		h, _ := render.NewDirHost(dest, "")
		defer func() { _ = h.Close() }()
		if err := render.Run(context.Background(), New(), render.Request{Document: d}, h); err == nil {
			t.Fatal("expected error for signature in table header")
		}
	})

	t.Run("duplicate id rejected", func(t *testing.T) {
		src := "signature::dup[label=\"A\"]\n\nsignature::dup[label=\"B\"]\n"
		d, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
		resolve.Document(d)
		dest := t.TempDir()
		h, _ := render.NewDirHost(dest, "")
		defer func() { _ = h.Close() }()
		if err := render.Run(context.Background(), New(), render.Request{Document: d}, h); err == nil {
			t.Fatal("expected error for duplicate signature id")
		}
	})

	t.Run("rtl signatures", func(t *testing.T) {
		src := ":dir: rtl\n\nsignature::r1[label=\"Sign\",name=\"Test\",align=right]\n"
		parts, _ := parseDoc(t, src)
		if !strings.Contains(parts["word/document.xml"], `<w:bidiVisual/>`) {
			t.Error("expected bidiVisual in RTL signature table")
		}
	})
}
