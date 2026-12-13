package gofpdi

import (
	"bytes"
	"strings"
	"testing"
)

// minimalPDF is a one-page PDF; trailerExtra goes into its trailer.
func minimalPDF(trailerExtra string) []byte {
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] >>",
		"<< /Filter /Standard /V 1 /R 2 /O (x) /U (x) /P -4 >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offs := make([]int, len(objs))
	for i, o := range objs {
		offs[i] = b.Len()
		b.WriteString(itoa(i+1) + " 0 obj\n" + o + "\nendobj\n")
	}
	xref := b.Len()
	b.WriteString("xref\n0 " + itoa(len(objs)+1) + "\n0000000000 65535 f \n")
	for _, o := range offs {
		b.WriteString(pad10(o) + " 00000 n \n")
	}
	b.WriteString("trailer\n<< /Size " + itoa(len(objs)+1) + " /Root 1 0 R " + trailerExtra + ">>\nstartxref\n" + itoa(xref) + "\n%%EOF\n")
	return b.Bytes()
}

// AUD-18: with the decryption code gone, an encrypted PDF is still refused.
func TestEncryptedPDFIsRefused(t *testing.T) {
	if err := NewImporter().SetSourceStream(bytes.NewReader(minimalPDF(""))); err != nil {
		t.Fatalf("plain PDF: %v", err)
	}
	err := NewImporter().SetSourceStream(bytes.NewReader(minimalPDF("/Encrypt 4 0 R ")))
	if err == nil || !strings.Contains(err.Error(), "encrypted") {
		t.Fatalf("encrypted PDF: %v, want a refusal", err)
	}
}
