package pdf

import (
	"strings"
	"testing"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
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
	// without a separator it cuts between letters, and cuts again a word that was cut before
	again := splitLong(strings.Repeat("x", 25), 10, &words)
	if strings.Count(again, "\u200b") != 2 || splitLong(again, 5, &words) == again {
		t.Errorf("letters: %q", again)
	}
}
