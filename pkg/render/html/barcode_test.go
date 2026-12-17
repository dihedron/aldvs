package html

import (
	"strings"
	"testing"
)

func TestCodes(t *testing.T) {
	src := ".Bad\n[barcode,type=qr]\n----\nBAD<DATA\n----\n\n.Shop\n[qrcode,xdim=2,width=40mm,align=center,alt=\"The shop\"]\n----\nhttps://example.org/a?b=c&d\n----\n\n" +
		"[barcode,type=ean13,height=60,text]\n....\n4006381333931\n....\n\n.Pic\nimage::p.png[]\n\nScan barcode:IT-0045<1[xdim=1,width=\"1px;background:url(x)\"] or barcode:NOT-EAN[type=ean8] now.\n"
	files, diags := run(t, adoc(t, src), nil, "")
	s := files["document.html"]
	balanced(t, s)
	has(t, s,
		`<div class="imageblock barcode text-center">`,
		`<svg role="img" aria-label="The shop" style="width:40mm;height:auto" xmlns="http://www.w3.org/2000/svg"`,
		"Figure 1. Shop", "Figure 2. Pic", `<svg role="img" aria-label="4006381333931" xmlns`,
		`aria-label="4006381333931"`, `>4006381333931</text>`,
		`<span class="image barcode"><svg role="img" aria-label="IT-0045&lt;1"`,
		"BAD&lt;DATA", "NOT-EAN now.",
	)
	if strings.Contains(s, "example.org/a?b=c&d") || strings.Contains(s, "url(x)") {
		t.Error("an ampersand is not escaped")
	}
	var codes []string
	for _, d := range diags {
		codes = append(codes, d.Code)
	}
	if !strings.Contains(strings.Join(codes, ","), "barcode.invalid,barcode.invalid") {
		t.Errorf("diagnostics %v", diags)
	}
}
