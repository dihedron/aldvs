package document

import (
	"bytes"
	"encoding/xml"
	"strings"
	"testing"
)

func TestAUD09XMLWriterEscapesAttributes(t *testing.T) {
	var b bytes.Buffer
	x := newXMLWriter(&b)
	x.start("root", "a", `x"y&z<w>`)
	x.empty("child", "k", `"quoted"&<tag>`)
	x.textElement("t", "body", "v", `1"2&3`)
	x.end("root")

	var v any
	if err := xml.Unmarshal(b.Bytes(), &v); err != nil {
		t.Fatalf("xmlWriter produced invalid XML: %v\n%s", err, b.String())
	}
	if strings.Contains(b.String(), `\"`) {
		t.Fatalf("xmlWriter used Go %%q escaping instead of &quot;:\n%s", b.String())
	}
}

func TestAUD09LangEscapedInPDFDictionary(t *testing.T) {
	var buf bytes.Buffer
	doc := NewDocument(&buf)
	doc.DefaultLanguageTag = "en) /Injected (1"
	doc.RootStructureElement = &StructureElement{
		Role: "Document",
		Lang: "fr) /Evil (x",
	}
	p := doc.NewPage()
	p.Shipout()
	if err := doc.Finish(); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "(en) /Injected (1)") || strings.Contains(out, "(fr) /Evil (x)") {
		t.Fatalf("unescaped /Lang allowed raw PDF dictionary injection")
	}
}
