package docx

import (
	"strings"
	"testing"
)

func TestPikchrIsSVGWithABitmap(t *testing.T) {
	src := ".Flow\n[pikchr,align=right]\n----\nbox \"Parser\"; arrow; box \"Writer\"\n----\n\n" +
		"[source,pikchr]\n----\nbox \"Parser\"; arrow; box \"Writer\"\n----\n\n[pikchr]\n----\nbox wid nosuchvar\n----\n"
	p, diags := convert(t, adoc(t, src), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	if strings.Count(d, "<w:drawing>") != 2 || strings.Count(d, `descr="Flow"`) != 2 || !strings.Contains(d, "asvg:svgBlip") {
		t.Errorf("two drawings expected:\n%s", d)
	}
	if !strings.Contains(p["word/media/image2.svg"], ">Parser</text>") || p["word/media/image3.png"] != "" {
		t.Errorf("one diagram, drawn once, is in the package: %v", keys(p))
	}
	for _, want := range []string{" SEQ Figure ", "Flow", "box wid nosuchvar", `<w:jc w:val="right"/>`} {
		if !strings.Contains(d, want) {
			t.Errorf("no %q", want)
		}
	}
	var codes []string
	for _, dg := range diags {
		codes = append(codes, dg.Code)
	}
	// the bitmap leaves the text out, and says so
	if strings.Join(codes, ",") != "docx.image,pikchr.invalid" {
		t.Errorf("diagnostics %v", diags)
	}
}
