package pdf

import (
	"context"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/render"
)

const longWord = "Supercalifragilisticexpialidocious_and_then_a_very_long_identifier_without_any_break_point_at_all_in_it_that_cannot_fit"

func overfullCodes(diags []render.Diagnostic) (n int, severity render.Severity) {
	for _, d := range diags {
		if d.Code == "pdf.overfull" {
			n++
			severity = d.Severity
		}
	}
	return n, severity
}

func TestAWordWiderThanTheLineIsBrokenAndReported(t *testing.T) {
	for name, text := range map[string]string{
		"an identifier": "start " + longWord + " and after.",
		"an address":    "see https://example.org/a/very/long/path/with/many/segments/and/no/spaces/that/runs/past/the/right/margin/of/the/page/for/sure/index.html now",
	} {
		out, diags := renderDiag(t, &ast.Document{Blocks: ast.Blocks{para(text)}})
		if n, sev := overfullCodes(diags); n != 1 || sev != render.SeverityInfo {
			t.Errorf("%s: %d reports (%v): %v", name, n, sev, diags)
		}
		got := strings.Join(strings.Fields(pdftotext(t, out)), "")
		want := strings.Join(strings.Fields(text), "")
		if !strings.HasPrefix(got, want) { // the page number follows
			t.Errorf("%s: the text changed:\n got %q\nwant %q", name, got, want)
		}
		for _, line := range strings.Split(pdftotext(t, out), "\n") {
			if len([]rune(line)) > 100 {
				t.Errorf("%s: a line is still very wide: %q", name, line)
			}
		}
	}
}

func TestOrdinaryParagraphsAreNotReported(t *testing.T) {
	text := strings.Repeat("An ordinary sentence with words of a decent length, and a hyphenated well-known thing. ", 8)
	_, diags := renderDiag(t, &ast.Document{Blocks: ast.Blocks{para(text), para("short")}})
	if n, _ := overfullCodes(diags); n != 0 {
		t.Errorf("reports: %v", diags)
	}
}

func TestSplitLong(t *testing.T) {
	var words []string
	if got := splitLong("short words only", 10, &words); got != "short words only" || len(words) != 0 {
		t.Errorf("short: %q %v", got, words)
	}
	got := splitLong("a_very_long_name_indeed x", 10, &words)
	if strings.Contains(got, " x") == false || strings.ReplaceAll(got, "\u200b", "") != "a_very_long_name_indeed x" {
		t.Errorf("letters lost: %q", got)
	}
	for _, piece := range strings.Fields(strings.ReplaceAll(got, "\u200b", " ")) {
		if len([]rune(piece)) > 10 {
			t.Errorf("piece %q is too long", piece)
		}
	}
	if len(words) != 1 || words[0] != "a_very_long_name_indeed" {
		t.Errorf("words: %v", words)
	}
	// without a separator it cuts between letters every few of them, and cuts again a word that was cut before
	again := splitLong(strings.Repeat("x", 25), 10, &words)
	if strings.Count(again, "\u200b") != 6 || splitLong(splitLong(strings.Repeat("x", 100), 60, &words), 12, &words) == again {
		t.Errorf("letters: %q", again)
	}
}

// identifiersSource is a list nested in a numbered list, whose items are
// rigid code spans, none longer than the line: the breaker found no feasible
// break, the line ran into the margin, and the report named no word and no
// place (B-47, B-48).
const identifiersSource = `= Doc

. *What does SPIRE Agent say?* Its log names the ` + "`openstack_iid`" + ` attestor's error.
* ` + "`vendordata has no openstack_iid target`" + `: Nova got no token. Go to step 2.
* ` + "`vendordata: unexpected status`, `reading vendordata`" + `: the instance cannot reach its metadata service, or SPIRE Agent's user is not allowed through the guest hardening rule.
* ` + "`vendordata keeps serving an already presented token`" + `: raise ` + "`fresh_token_timeout`" + `.
* An error from SPIRE Server (` + "`attestation rejected: ...`" + `): go to step 4.
`

func TestRigidIdentifiersFitWithoutHyphens(t *testing.T) {
	doc, _ := parser.Parse(context.Background(), "t.adoc", []byte(identifiersSource), parser.Options{})
	out, diags := renderDiag(t, doc)
	if n, _ := overfullCodes(diags); n != 0 {
		t.Errorf("reports: %v", diags)
	}
	// code may break after a separator, but never gains a hyphen, and the
	// places to break are not in the text
	text := pdftotext(t, out)
	if !strings.Contains(strings.Join(strings.Fields(text), ""), "raisefresh_token_timeout.") || strings.ContainsRune(text, '\u200b') {
		t.Errorf("an identifier was changed:\n%s", text)
	}
}

func TestAnOverfullLineIsReportedWhereItIs(t *testing.T) {
	src := "= Doc\n\nFirst.\n\nstart " + longWord + " and after.\n"
	doc, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	_, diags := renderDiag(t, doc)
	n := 0
	for _, d := range diags {
		if d.Code != "pdf.overfull" {
			continue
		}
		n++
		if d.Span.Start.File != "t.adoc" || d.Span.Start.Line != 5 {
			t.Errorf("not where the paragraph is (t.adoc:5): %v", d.Span.Start)
		}
	}
	if n != 1 {
		t.Errorf("%d reports: %v", n, diags)
	}
}

func TestALongWordBreaksWhereTheLineEndsAndTheLineStaysJustified(t *testing.T) {
	long := strings.Repeat("0123456789abcdef", 6)
	d := &ast.Document{Blocks: ast.Blocks{para("The big cell. A long word that has no place to break, such as a checksum like " + long + ", is no longer pushed over the margin: it is broken where it fits, after an underscore or a slash when there is one, else between letters.")}}
	theme := []byte("pdf:\n  page: {size: 7in x 9.1875in, margin: {top: 21mm, right: 20mm, bottom: 24mm, left: 20mm}}\n  text: {size: 10.5pt, leading: 13.5pt, align: justify}\n")
	text := pdftotext(t, renderDoc(t, d, nil, theme))
	for _, l := range strings.Split(text, "\n") {
		// the line before the checksum is not left short: the checksum starts on it
		if strings.Contains(l, "checksum like") && !strings.Contains(l, "0123") {
			t.Errorf("the checksum starts on a line of its own, after a short line:\n%s", text)
		}
	}
}

func TestSplitLongOffersABreakEveryFewLetters(t *testing.T) {
	var words []string
	got := splitLong(strings.Repeat("a", 120), 60, &words)
	if n := strings.Count(got, "\u200b"); n < 5 {
		t.Errorf("only %d break points in a word as long as a line: %q", n, got)
	}
}
