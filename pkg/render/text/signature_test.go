package text

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/render"
)

func renderText(t *testing.T, src string) (string, []render.Diagnostic, error) {
	t.Helper()
	d, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	resolve.Document(d)
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	err = render.Run(context.Background(), New(), render.Request{Document: d}, h)
	if err != nil {
		return "", h.Diagnostics(), err
	}
	b, readErr := os.ReadFile(filepath.Join(dest, "document.txt"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	return string(b), h.Diagnostics(), nil
}

func TestTextSignatureRendering(t *testing.T) {
	src := `= Contract

signature::approver[label="Approved by",name="Ada Lovelace",role="CTO"]

signature::onlyrole[label="Witness",role="Notary"]

signature::bare[label=""]

[signatures,cols=2]
--
signature::p1[label="Buyer",name="Alice"]
signature::p2[label="Seller",name="Bob",role="Director"]
--

[cols="1,1"]
|===
| Party | Sign

| Buyer
a| signature::cell[label="Buyer",name="Alice"]
|===
`
	out, diags, err := renderText(t, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{
		"[Signature: Approved by — Ada Lovelace (CTO)]",
		"[Signature: Witness — Notary]",
		"[Signature: bare]",
		"[Signature: Buyer — Alice]\n[Signature: Seller — Bob (Director)]",
		"Buyer | [Signature: Buyer — Alice]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in text output:\n%s", want, out)
		}
	}
	for _, d := range diags {
		if d.Severity == render.SeverityError {
			t.Errorf("unexpected error diagnostic: %+v", d)
		}
	}
}

func TestTextSignatureErrorsAndWarnings(t *testing.T) {
	_, diags, err := renderText(t, "[signatures]\n--\nParagraph.\n--\n")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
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

	if _, _, err := renderText(t, "signature::dup[label=\"A\"]\n\nsignature::dup[label=\"B\"]\n"); err == nil {
		t.Error("expected error on duplicate signature id")
	}

	hdrSrc := "[%header,cols=\"1\"]\n|===\na| signature::hdr[label=\"Bad\"]\n\n| Body\n|===\n"
	if _, _, err := renderText(t, hdrSrc); err == nil {
		t.Error("expected error on signature in table header")
	}
}
