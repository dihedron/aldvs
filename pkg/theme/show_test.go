package theme

import (
	"bytes"
	"strings"
	"testing"
)

func TestShow(t *testing.T) {
	def := packOf(t, "default", map[string][]byte{"theme.yaml": []byte(`name: default
fonts:
  serif: {regular: a.ttf, bold: b.ttf}
colours:
  black: "#000000"
  ink: black
pdf:
  text: {size: 11pt, colour: ink}
  header: {recto: {left: x, right: y}}
  list: [1, 2]
`)})
	kid := packOf(t, "kid-1.0.0.zip", map[string][]byte{"theme.yaml": []byte(`name: kid
version: 1.0.0
colours:
  ink: "#222222"
pdf:
  text: {size: 12pt, colour: ink}
  list: [3]
`)})
	c := NewCatalog(def)
	c.Use(kid)
	res, err := c.Resolve(Ref{Name: "kid"})
	if err != nil {
		t.Fatal(err)
	}
	var plain, coloured bytes.Buffer
	if err := res.Show(&plain, false); err != nil {
		t.Fatal(err)
	}
	_ = res.Show(&coloured, true)
	got := plain.String()
	for _, want := range []string{
		"# the chain, from the root: default@0.0.0 > kid@1.0.0",
		"serif: {regular: a.ttf, bold: b.ttf}  # default@0.0.0",
		`black: "#000000"  # default@0.0.0`,
		`ink: "#222222"  # kid@1.0.0; overrides black from default@0.0.0`,
		"size: 12pt  # kid@1.0.0; overrides 11pt from default@0.0.0",
		"colour: ink  # kid@1.0.0; the same as default@0.0.0",
		"left: x  # default@0.0.0",
		"list: [3]  # kid@1.0.0; overrides [1, 2] from default@0.0.0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") || !strings.Contains(coloured.String(), "\x1b[1m12pt\x1b[0m") || !strings.Contains(coloured.String(), "\x1b[2m# default@0.0.0") {
		t.Errorf("colour:\n%q", coloured.String())
	}
}
