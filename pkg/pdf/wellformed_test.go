package pdf

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

// Acrobat reads a damaged file leniently but cannot save it, which is what a
// signature needs: "the document could not be saved ... (110)". These tests
// keep the output free of what a strict reader rejects.

// An outline entry points to a named destination: its /Dest is a string (the
// key in the /Names /Dests tree), never a bare token such as /Dest _intro.
func TestOutlineDestIsAString(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPDFWriter(&buf)
	pw.DefaultPageWidth, pw.DefaultPageHeight = 595, 842
	page := pw.AddPage(pw.NewObject(), 0)
	pw.NameDestinations["_intro"] = &NameDest{Name: "_intro", PageObjectnumber: page.Objnum}
	pw.Outlines = []*Outline{{Title: "Intro", Dest: "_intro", Children: []*Outline{{Title: "Sub", Dest: "_intro"}}}}
	if err := pw.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "/Dest (_intro)") {
		t.Errorf("the outline /Dest is not the string (_intro):\n%s", raw)
	}
	if bare := regexp.MustCompile(`/Dest [^(\[/\s<]`).FindString(raw); bare != "" {
		t.Errorf("a /Dest is a bare token: %q", bare)
	}
}

// Every page has a /Resources dictionary, empty when the page draws nothing
// (a blank page): it is required, and a reader that saves the file wants it.
func TestEveryPageHasResources(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPDFWriter(&buf)
	pw.DefaultPageWidth, pw.DefaultPageHeight = 595, 842
	pw.AddPage(pw.NewObject(), 0)
	if err := pw.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "/Type /Page\n") || !strings.Contains(raw, "/Resources") {
		t.Errorf("the page has no /Resources:\n%s", raw)
	}
}

// A number that was reserved and never written (an unused font, say) is a
// free entry of the xref table, in the free list that starts at object 0: a
// gap in the table is neither in use nor free, and a reader that saves the
// file rejects it.
func TestXrefCoversEveryObjectNumber(t *testing.T) {
	var buf bytes.Buffer
	pw := NewPDFWriter(&buf)
	pw.DefaultPageWidth, pw.DefaultPageHeight = 595, 842
	hole := pw.NextObject() // reserved, never written
	pw.AddPage(pw.NewObject(), 0)
	if err := pw.Finish(); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	raw := buf.String()
	i := strings.LastIndex(raw, "\nxref\n")
	if i < 0 {
		t.Fatal("no xref table")
	}
	table, _, _ := strings.Cut(raw[i+len("\nxref\n"):], "trailer")
	lines := strings.Split(strings.TrimSpace(table), "\n")
	var size int
	if _, err := fmt.Sscanf(lines[0], "0 %d", &size); err != nil {
		t.Fatalf("the xref table does not start with one section from 0: %q", lines[0])
	}
	if len(lines) != size+1 || strings.Count(table, "\n0 ") != 0 {
		t.Fatalf("expected one section of %d entries, got %d lines:\n%s", size, len(lines), table)
	}
	if want := fmt.Sprintf("%010d 65535 f", int(hole)); strings.TrimSpace(lines[1]) != want {
		t.Errorf("object 0 should head the free list to %d: %q, want %q", hole, lines[1], want)
	}
	if got := strings.TrimSpace(lines[1+int(hole)]); got != "0000000000 00001 f" {
		t.Errorf("the unused object %d should be the free entry %q, got %q", hole, "0000000000 00001 f", got)
	}
}
