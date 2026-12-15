package common

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func TestSignatureRegistryAndParsing(t *testing.T) {
	reg := NewSignatureRegistry()

	// Explicit target + full attributes.
	m1 := &ast.Macro{
		Name:   "signature",
		Target: "approver",
		BlockMeta: ast.BlockMeta{
			Options: []string{"required"},
			Attributes: map[string]string{
				"label":    "Technical Approver",
				"name":     "Alice",
				"role":     "Architect",
				"date":     "true",
				"location": "Rome",
				"reason":   "Release approval",
				"lock":     "all",
				"align":    "center",
			},
		},
	}
	s1, code, err := reg.ParseSignature(m1, "Signature")
	if err != nil || code != "" {
		t.Fatalf("ParseSignature(m1): (%q, %v)", code, err)
	}
	if s1.ID != "approver" || !s1.Digital || !s1.Required || !s1.LockAll || !s1.DateShow || s1.DateValue != "" || !s1.LocShow || s1.LocValue != "Rome" || s1.Align != "center" {
		t.Fatalf("unexpected spec: %+v", s1)
	}
	if !strings.Contains(s1.Description, "Technical Approver") || !strings.Contains(s1.Description, "Alice") {
		t.Fatalf("unexpected description: %q", s1.Description)
	}

	// Duplicate explicit target fails.
	if _, code, err := reg.ParseSignature(m1, "Signature"); err == nil || code != "signature.duplicate-id" {
		t.Fatalf("expected duplicate-id, got (%q, %v)", code, err)
	}

	// Invalid ID (injection attempt / dot) fails.
	for _, bad := range []string{"a.b", "a) /AA <<>>", "space id", strings.Repeat("x", 65)} {
		if _, code, err := reg.ParseSignature(&ast.Macro{Name: "signature", Target: bad}, "Signature"); err == nil || code != "signature.id" {
			t.Errorf("bad id %q -> (%q, %v), want signature.id", bad, code, err)
		}
	}

	// Invalid lock value fails.
	if _, code, err := reg.ParseSignature(&ast.Macro{Name: "signature", Target: "ok2", BlockMeta: ast.BlockMeta{Attributes: map[string]string{"lock": "bogus"}}}, "Signature"); err == nil || code != "signature.lock" {
		t.Fatalf("invalid lock -> (%q, %v)", code, err)
	}

	// Auto-assigned ID skips explicitly claimed "signature-1" and respects empty label & digital=false.
	_, _, _ = reg.ParseSignature(&ast.Macro{Name: "signature", Target: "signature-1"}, "Signature")
	sAuto, _, err := reg.ParseSignature(&ast.Macro{
		Name: "signature",
		BlockMeta: ast.BlockMeta{Attributes: map[string]string{
			"label":   "",
			"digital": "false",
			"name":    strings.Repeat("é", 300),
		}},
	}, "Signature")
	if err != nil {
		t.Fatalf("auto id: %v", err)
	}
	if sAuto.ID != "signature-2" || sAuto.Label != "" || sAuto.Digital {
		t.Fatalf("unexpected auto spec: %+v", sAuto)
	}
	if len([]rune(sAuto.Name)) != MaxSignatureText {
		t.Fatalf("expected truncated name len %d, got %d", MaxSignatureText, len([]rune(sAuto.Name)))
	}

	// SignatureCols clamping.
	if got := SignatureCols(nil, 1); got != 1 {
		t.Errorf("SignatureCols(1) = %d", got)
	}
	if got := SignatureCols(nil, 3); got != 2 {
		t.Errorf("SignatureCols(3) = %d", got)
	}
	if got := SignatureCols(map[string]string{"cols": "99"}, 3); got != MaxSignatureCols {
		t.Errorf("SignatureCols(99) = %d", got)
	}

	// MaxSignatures cap enforced.
	regCap := NewSignatureRegistry()
	for i := 0; i < MaxSignatures; i++ {
		if _, _, err := regCap.ParseSignature(&ast.Macro{Name: "signature"}, "Signature"); err != nil {
			t.Fatalf("sig %d failed: %v", i, err)
		}
	}
	if _, code, err := regCap.ParseSignature(&ast.Macro{Name: "signature"}, "Signature"); err == nil || code != "signature.limit" {
		t.Fatalf("expected signature.limit, got (%q, %v)", code, err)
	}
}
