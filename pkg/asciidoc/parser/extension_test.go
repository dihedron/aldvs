package parser

import (
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/ast"
)

func codes(ds []Diagnostic) string {
	var c []string
	for _, d := range ds {
		c = append(c, d.Code)
	}
	return strings.Join(c, ",")
}

func TestExtensionMacroIsReadUnlessStrict(t *testing.T) {
	src := "= T\n\nindex::[]\n"
	doc, ds := parse(t, src, Options{})
	m, ok := doc.Blocks[0].(*ast.Macro)
	if !ok || m.Name != "index" || !m.Extension || len(ds) != 0 {
		t.Fatalf("an extension is a macro marked as such: %#v %v", doc.Blocks, ds)
	}
	if doc, _ := parse(t, "image::a.png[]\n", Options{Strict: true}); doc.Blocks[0].(*ast.Macro).Extension {
		t.Error("a core macro is not an extension")
	}
	_, ds = parse(t, src, Options{Strict: true})
	if codes(ds) != "extension.forbidden" || !ds[0].Fatal() || ds[0].Span.Start.Line != 3 {
		t.Errorf("a strict run refuses it at its line: %v", ds)
	}
}

func TestUnknownBlockMacroIsAParagraph(t *testing.T) {
	for _, o := range []Options{{}, {Strict: true}} {
		doc, ds := parse(t, "nothing::[]\n", o)
		if _, ok := doc.Blocks[0].(*ast.Paragraph); !ok || len(ds) != 0 {
			t.Errorf("an unknown name is text, as in AsciiDoc: %#v %v", doc.Blocks, ds)
		}
	}
}

func TestMinimumVersionStopsAnOlderAldvs(t *testing.T) {
	for _, c := range []struct{ need, have, want string }{
		{"0.4.0", "0.3.0", "version.too-old"},
		{"0.4.0", "0.4.0", ""},
		{"0.4.0", "", ""}, // no version to compare with
		{"zz", "0.4.0", "version.invalid"},
		{"zz", "", "version.invalid"},
	} {
		doc, ds := parse(t, "= T\n:aldvs-min-version: "+c.need+"\n\ntext\n", Options{Version: c.have})
		if codes(ds) != c.want {
			t.Errorf("need %q have %q: %q, want %q", c.need, c.have, codes(ds), c.want)
		}
		if c.want != "" && (len(doc.Blocks) != 0 || !ds[0].Fatal()) {
			t.Errorf("need %q have %q: the body is read, or the error is not fatal", c.need, c.have)
		}
	}
}

func TestExtensionNewerThanTheDeclaredMinimumIsReported(t *testing.T) {
	_, ds := parse(t, "= T\n:aldvs-min-version: 0.3.0\n\nindex::[]\n", Options{})
	if codes(ds) != "extension.min-version" || ds[0].Fatal() {
		t.Errorf("a warning, not an error: %v", ds)
	}
	if _, ds = parse(t, "= T\n\nindex::[]\n", Options{}); len(ds) != 0 {
		t.Errorf("no declared minimum, no warning: %v", ds)
	}
}

func TestFootnoteBlockIsAnExtension(t *testing.T) {
	src := "a.footnote:n[]\n\n[footnote#n]\n--\ntext\n--\n"
	doc, ds := parse(t, src, Options{})
	b, ok := doc.Blocks[1].(*ast.BlockNode)
	if !ok || b.Style != "footnote" || b.ID != "n" || len(ds) != 0 {
		t.Fatalf("an open block with the style: %#v %v", doc.Blocks, ds)
	}
	if _, ds = parse(t, src, Options{Strict: true}); codes(ds) != "extension.forbidden" || ds[0].Span.Start.Line != 4 {
		t.Errorf("a strict run refuses it at the line of the block: %v", ds)
	}
	if _, ds = parse(t, "[footnote]\n--\ntext\n--\n", Options{}); codes(ds) != "footnote.id" {
		t.Errorf("a note with no id is told: %v", ds)
	}
	if _, ds = parse(t, "= T\n:aldvs-min-version: 0.4.0\n\n[footnote#n]\n--\ntext\n--\n", Options{}); codes(ds) != "extension.min-version" {
		t.Errorf("an older declared version is told: %v", ds)
	}
}

func TestSignatureMacroAndGroupAreExtensions(t *testing.T) {
	src := "= T\n\nsignature::approver[label=\"Approver\",name=\"Alice\",role=\"CTO & Lead\"]\n\n[signatures,cols=2]\n--\nsignature::a[label=\"A\"]\nsignature::b[label=\"B\"]\n--\n"
	doc, ds := parse(t, src, Options{})
	if len(ds) != 0 {
		t.Fatalf("unexpected diagnostics: %v", ds)
	}
	m, ok := doc.Blocks[0].(*ast.Macro)
	if !ok || m.Name != "signature" || m.Target != "approver" || !m.Extension {
		t.Fatalf("first block = %#v", doc.Blocks[0])
	}
	if m.Attributes["role"] != "CTO & Lead" || len(m.Roles) != 0 {
		t.Fatalf("signature role attr = %q, CSS roles = %v", m.Attributes["role"], m.Roles)
	}
	grp, ok := doc.Blocks[1].(*ast.BlockNode)
	if !ok || grp.Style != "signatures" || grp.Attributes["cols"] != "2" || len(grp.Blocks) != 2 {
		t.Fatalf("second block = %#v", doc.Blocks[1])
	}

	// Strict mode rejects both macro and [signatures].
	if _, ds = parse(t, "signature::a[]\n", Options{Strict: true}); codes(ds) != "extension.forbidden" {
		t.Errorf("strict macro = %v", ds)
	}
	if _, ds = parse(t, "[signatures]\n--\nsignature::a[]\n--\n", Options{Strict: true}); !strings.Contains(codes(ds), "extension.forbidden") {
		t.Errorf("strict [signatures] = %v", ds)
	}

	// Older :aldvs-min-version: warns.
	if _, ds = parse(t, "= T\n:aldvs-min-version: 0.15.0\n\nsignature::a[]\n", Options{}); codes(ds) != "extension.min-version" {
		t.Errorf("min-version warning = %v", ds)
	}

	// Table cell a| parses signature:: inside the cell.
	tblSrc := "|===\n| Role | Sign\n\n| Lead\na| signature::lead[label=\"\"]\n|===\n"
	tdoc, tds := parse(t, tblSrc, Options{})
	if len(tds) != 0 {
		t.Fatalf("table signature diagnostics: %v", tds)
	}
	tbl, ok := tdoc.Blocks[0].(*ast.Table)
	if !ok || len(tbl.Body) == 0 {
		t.Fatalf("expected table, got %#v", tdoc.Blocks)
	}
	lastRow := tbl.Body[len(tbl.Body)-1]
	if len(lastRow.Cells) < 2 {
		t.Fatalf("expected 2 cells, got %d", len(lastRow.Cells))
	}
	if cm, ok := lastRow.Cells[1].Blocks[0].(*ast.Macro); !ok || cm.Name != "signature" || cm.Target != "lead" {
		t.Fatalf("table cell block = %#v", lastRow.Cells[1].Blocks)
	}
}

func TestCodesAreExtensionsButAPlainQRCode(t *testing.T) {
	for _, c := range []struct {
		src, strict string
	}{
		{"[qrcode]\n----\nhttps://example.org\n----\n", ""},
		{"[qrcode,type=qr,xdim=2]\n....\nx\n....\n", ""},
		{"[qrcode,type=aztec]\n----\nx\n----\n", "extension.forbidden"},
		{"[barcode,type=ean13]\n----\n4006381333931\n----\n", "extension.forbidden"},
		{"[barcode]\n....\nx\n....\n", "extension.forbidden"},
		{"Scan qrcode:https://example.org[xdim=2] now.\n", "extension.forbidden"},
		{"*barcode:IT-1[type=code39]*\n", "extension.forbidden"},
		{"|===\n|barcode:1[]\n|===\n", "extension.forbidden"},
		{"[barcode]\n--\nx\n--\n", ""}, // an open block: no code
	} {
		if _, ds := parse(t, c.src, Options{}); len(ds) != 0 {
			t.Errorf("%q: %v", c.src, ds)
		}
		if _, ds := parse(t, c.src, Options{Strict: true}); codes(ds) != c.strict {
			t.Errorf("%q strict: %q, want %q", c.src, codes(ds), c.strict)
		}
	}
	_, ds := parse(t, "= T\n:aldvs-min-version: 0.19.0\n\n[barcode]\n----\nx\n----\n\nbarcode:x[]\n", Options{})
	if codes(ds) != "extension.min-version,extension.min-version" || ds[0].Span.Start.Line != 5 || ds[1].Span.Start.Line != 9 {
		t.Errorf("an older declared version is told, at each use: %v", ds)
	}
}

func TestCodeBlockAttributes(t *testing.T) {
	doc, _ := parse(t, ".Shop\n[barcode,out.svg,type=ean13,text,checksum,height=60]\n----\n4006381333931\n----\n", Options{})
	b := doc.Blocks[0].(*ast.BlockNode)
	want := map[string]string{"type": "ean13", "text": "", "checksum": "", "height": "60"}
	if b.Name != "listing" || b.Style != "barcode" || b.Lines != "4006381333931" || len(b.Title) == 0 || len(b.Attributes) != len(want) {
		t.Fatalf("%#v", b)
	}
	for k, v := range want {
		if got, ok := b.Attributes[k]; !ok || got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestInlineCode(t *testing.T) {
	doc, _ := parse(t, ":u: https://example.org\n\nqrcode:{u}[type=aztec,xdim=2,text] and barcode:4006381333931[type=ean13,foreground=\"#1a3c6e\"]\n", Options{})
	in := doc.Blocks[0].(*ast.Paragraph).Content
	q, ok := in[0].(*ast.Barcode)
	if !ok || q.Name != "qrcode" || q.Data != "https://example.org" || q.Attributes["type"] != "aztec" || q.Attributes["xdim"] != "2" {
		t.Fatalf("%#v", in)
	}
	if _, ok := q.Attributes["text"]; !ok {
		t.Errorf("text is a flag: %v", q.Attributes)
	}
	b, ok := in[2].(*ast.Barcode)
	if !ok || b.Name != "barcode" || b.Attributes["foreground"] != "#1a3c6e" {
		t.Fatalf("%#v", in)
	}
	if s := ast.PlainText(in); s != "https://example.org and 4006381333931" {
		t.Errorf("plain text %q", s)
	}
	doc, _ = parse(t, "qrcode:[] and qrcode:a b[]\n", Options{})
	if _, ok := doc.Blocks[0].(*ast.Paragraph).Content[0].(*ast.Text); !ok {
		t.Errorf("no data, or a space in it, is text: %#v", doc.Blocks[0])
	}
}
