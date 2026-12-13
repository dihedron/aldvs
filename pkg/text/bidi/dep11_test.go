package bidi

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDEP11LinearScalingOnPathologicalInputs(t *testing.T) {
	// Previously each of these 4 inputs was O(N^2).
	const n = 20000
	cases := []struct {
		name string
		s    string
	}{
		{"unmatched isolates", strings.Repeat("\u2066", n)},
		{"digits W2/W7", strings.Repeat("0", n)},
		{"currency ET W5", strings.Repeat("$", n)},
		{"bracket pairs N0", strings.Repeat("()", n/2)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var p Paragraph
			if _, err := p.SetString(tc.s); err != nil {
				t.Fatalf("SetString: %v", err)
			}
			if _, err := p.Order(); err != nil {
				t.Fatalf("Order: %v", err)
			}
		})
	}
}

func TestDEP11EmptyInputsAndAppendReverseAndLineDefaultDir(t *testing.T) {
	if prop, sz := Lookup(nil); sz != 0 || prop != (Properties{}) {
		t.Fatalf("Lookup(nil) = %v, %d", prop, sz)
	}
	if prop, sz := LookupString(""); sz != 0 || prop != (Properties{}) {
		t.Fatalf("LookupString(\"\") = %v, %d", prop, sz)
	}

	var empty Paragraph
	_ = empty.RunAt(0)
	var emptyOrd Ordering
	if got := emptyOrd.Direction(); got != Neutral {
		t.Fatalf("empty Ordering.Direction = %v, want Neutral", got)
	}

	// Invalid UTF-8 bytes expand to U+FFFD (3 bytes each) and must not truncate.
	got := AppendReverse([]byte("pre:"), []byte{0xff, 'a', 0xfe})
	if !utf8.Valid(got) || string(got) != "pre:\ufffda\ufffd" {
		t.Fatalf("AppendReverse(invalid utf8) = %q (valid=%v)", got, utf8.Valid(got))
	}

	// Paragraph.Line must honor DefaultDirection(RightToLeft).
	var p Paragraph
	if _, err := p.SetString("123", DefaultDirection(RightToLeft)); err != nil {
		t.Fatalf("SetString: %v", err)
	}
	ord, err := p.Line(0, 3)
	if err != nil {
		t.Fatalf("Line: %v", err)
	}
	if ord.ParagraphLevel() != 1 {
		t.Fatalf("Line ParagraphLevel = %d, want 1 (RTL)", ord.ParagraphLevel())
	}
}
