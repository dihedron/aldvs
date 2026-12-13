package gofpdi

import (
	"bytes"
	"fmt"
	"testing"
)

func TestAUD06CyclicResourcesDoesNotStackOverflow(t *testing.T) {
	// Build a minimal valid PDF whose page /Resources points to object 5,
	// and object 5 contains /Resources 5 0 R.
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offs := make([]int, 6)
	objs := []string{
		"",
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 100] /Resources 5 0 R /Contents 4 0 R >>\nendobj\n",
		"4 0 obj\n<< /Length 0 >>\nstream\n\nendstream\nendobj\n",
		"5 0 obj\n<< /Resources 5 0 R >>\nendobj\n",
	}
	for i := 1; i < len(objs); i++ {
		offs[i] = pdf.Len()
		pdf.WriteString(objs[i])
	}
	xref := pdf.Len()
	pdf.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i < len(offs); i++ {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offs[i])
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)

	imp := NewImporter()
	imp.SetDefaultRGB(99)
	if err := imp.SetSourceStream(bytes.NewReader(pdf.Bytes())); err != nil {
		t.Fatal(err)
	}
	if _, err := imp.ImportPage(1, "/MediaBox"); err != nil {
		t.Fatal(err)
	}
	if _, err := imp.PutFormXobjects(); err == nil {
		t.Fatal("expected error for cyclic /Resources dictionary")
	}
}
