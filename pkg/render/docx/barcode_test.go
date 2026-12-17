package docx

import (
	"strings"
	"testing"
)

func TestCodesAreSVGWithABitmap(t *testing.T) {
	src := ".Shop\n[qrcode,xdim=2,alt=\"The shop\"]\n----\nhttps://example.org\n----\n\n[barcode,type=qr]\n----\nBAD-DATA\n----\n\n" +
		"Scan qrcode:https://example.org[xdim=2,alt=\"The shop\"] or barcode:NOT-EAN[type=ean8] now.\n"
	p, diags := convert(t, adoc(t, src), nil, "")
	check(t, p)
	d := p["word/document.xml"]
	if strings.Count(d, "<w:drawing>") != 2 || strings.Count(d, `descr="The shop"`) != 4 || !strings.Contains(d, "asvg:svgBlip") {
		t.Errorf("two drawings of the shop expected:\n%s", d)
	}
	if !strings.Contains(p["word/media/image2.svg"], `shape-rendering="crispEdges"`) || p["word/media/image3.png"] != "" {
		t.Errorf("one code, drawn once, is in the package: %v", keys(p))
	}
	for _, want := range []string{" SEQ Figure ", "Shop", "BAD-DATA", "NOT-EAN"} {
		if !strings.Contains(d, want) {
			t.Errorf("no %q", want)
		}
	}
	var codes []string
	for _, dg := range diags {
		codes = append(codes, dg.Code)
	}
	if strings.Join(codes, ",") != "barcode.invalid,barcode.invalid" {
		t.Errorf("diagnostics %v", diags)
	}
}

func TestPictureAlign(t *testing.T) {
	for _, c := range []struct {
		rtl         bool
		align, want string
	}{{false, "", "center"}, {false, "left", "left"}, {false, "right", "right"}, {true, "left", "right"}, {true, "right", "left"}} {
		if got := (&doc{rtl: c.rtl}).pictureAlign(c.align); got != c.want {
			t.Errorf("rtl %v align %q: %q, want %q", c.rtl, c.align, got, c.want)
		}
	}
}
