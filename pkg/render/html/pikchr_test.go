package html

import (
	"strings"
	"testing"
)

func TestPikchr(t *testing.T) {
	src := ".Flow\n[pikchr,width=60%,align=center]\n----\nbox \"Parser\"; arrow; box \"Writer\"\n----\n\n" +
		"[source,pikchr]\n----\ncircle \"Round\"\n----\n\n" +
		".Bad\n[pikchr]\n----\nbox wid nosuchvar\n----\n\n.Pic\nimage::p.png[]\n"
	files, diags := run(t, adoc(t, src), nil, "")
	s := files["document.html"]
	balanced(t, s)
	has(t, s,
		`<div class="imageblock pikchr text-center">`,
		`<svg role="img" aria-label="Flow" width="`,
		`style='font-size:initial;width:60%;height:auto'`,
		`<svg role="img" aria-label="Diagram" width="`,
		"Figure 1. Flow", "Figure 2. Pic", ">Parser</text>", ">Round</text>",
		"box wid nosuchvar",
	)
	if strings.Count(s, "<svg ") != 2 {
		t.Errorf("%d drawings", strings.Count(s, "<svg "))
	}
	if len(diags) != 1 || diags[0].Code != "pikchr.invalid" {
		t.Errorf("diagnostics %v", diags)
	}
}
