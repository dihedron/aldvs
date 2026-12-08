package theme

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

const defaultManifest = `
name: default
fonts:
  default-sans-font: Sans.ttf
  default-serif-font: Serif.ttf
colours:
  default-text-colour: "#000000"
  default-background-colour: "#ffffff"
pdf:
  text:
    font: default-serif-font
    colour: default-text-colour
    size: 11pt
  block:
    padding: 8pt
    radius: 0pt
  header:
    recto: {left: a, center: b}
`

func catalog(t *testing.T, manifests ...string) *Catalog {
	t.Helper()
	dir := t.TempDir()
	for _, m := range manifests {
		pack(t, dir, m, nil)
	}
	c, errs := ScanDir(dir, builtin(defaultManifest))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return c
}

func pdfTree(t *testing.T, r *Resolved) map[string]any {
	t.Helper()
	var m map[string]any
	if err := r.PDF.Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestResolveChain(t *testing.T) {
	c := catalog(t,
		"name: mid\nversion: 1.0.0\ncolours:\n  default-text-colour: \"#222222\"\n  teal: \"#00796b\"\npdf:\n  block:\n    radius: 4pt\n",
		"name: top\nversion: 2.0.0\nextends: mid@1.0.0\ncolours:\n  accent: teal\npdf:\n  text:\n    size: 12pt\n  header:\n    recto: {center: x}\n",
	)
	r, err := c.Resolve(Ref{Name: "top"})
	if err != nil {
		t.Fatal(err)
	}
	var chain []string
	for _, p := range r.Chain {
		chain = append(chain, p.Manifest.Name)
	}
	if strings.Join(chain, ",") != "default,mid,top" {
		t.Errorf("chain %v: the root parent comes first", chain)
	}
	if r.Colours["default-text-colour"] != "#222222" || r.Colours["default-background-colour"] != "#ffffff" {
		t.Errorf("colours: %v", r.Colours)
	}
	if r.Colours["accent"] != "#00796b" {
		t.Errorf("alias not resolved: %v", r.Colours)
	}
	tree := pdfTree(t, r)
	text := tree["text"].(map[string]any)
	if text["size"] != "12pt" || text["font"] != "default-serif-font" {
		t.Errorf("text: %v", text)
	}
	if tree["block"].(map[string]any)["radius"] != "4pt" || tree["block"].(map[string]any)["padding"] != "8pt" {
		t.Errorf("block: %v", tree["block"])
	}
	recto := tree["header"].(map[string]any)["recto"].(map[string]any)
	if recto["left"] != "a" || recto["center"] != "x" {
		t.Errorf("maps merge deep, the child wins key by key: %v", recto)
	}
}

func TestResolveSequencesReplace(t *testing.T) {
	c := catalog(t, "name: seq\npdf:\n  list: [1, 2, 3]\n")
	// the default has no list; the child's list stands as it is
	r, err := c.Resolve(Ref{Name: "seq"})
	if err != nil {
		t.Fatal(err)
	}
	if got := pdfTree(t, r)["list"].([]any); len(got) != 3 {
		t.Errorf("list: %v", got)
	}
}

func TestResolveFontsKeepTheirPack(t *testing.T) {
	dir := t.TempDir()
	pack(t, dir, "name: parent\nfonts:\n  corp: Corp.ttf\n", map[string]string{"fonts/Corp.ttf": "x"})
	pack(t, dir, "name: child\nextends: parent\nfonts:\n  other: Other.ttf\n", map[string]string{"fonts/Other.ttf": "y"})
	c, errs := ScanDir(dir, builtin(defaultManifest))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	r, err := c.Resolve(Ref{Name: "child"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Fonts["corp"].Pack.Manifest.Name != "parent" || r.Fonts["other"].Pack.Manifest.Name != "child" {
		t.Errorf("fonts: %+v", r.Fonts)
	}
	if r.Fonts["default-sans-font"].Pack.Manifest.Name != "default" {
		t.Errorf("fonts: %+v", r.Fonts)
	}
	b, err := r.ReadFont("corp", StyleRegular)
	if err != nil || string(b) != "x" {
		t.Errorf("ReadFont(corp): %q, %v", b, err)
	}
	if _, err := r.ReadFont("nope", StyleRegular); err == nil {
		t.Error("an undefined font was read")
	}
}

func TestResolveFontStyles(t *testing.T) {
	dir := t.TempDir()
	pack(t, dir, "name: fnt\nfonts:\n  f:\n    regular: R.ttf\n    bold: B.ttf\n", map[string]string{"fonts/R.ttf": "r", "fonts/B.ttf": "b"})
	c, _ := ScanDir(dir, builtin(defaultManifest))
	r, err := c.Resolve(Ref{Name: "fnt"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := r.ReadFont("f", StyleBold); string(b) != "b" {
		t.Errorf("bold: %q", b)
	}
	// a style that is not given is the regular file, and the caller is told
	b, err := r.ReadFont("f", StyleItalic)
	if string(b) != "r" || err == nil || !strings.Contains(err.Error(), "italic") {
		t.Errorf("italic: %q, %v", b, err)
	}
	if _, ok := err.(*FontWarning); !ok {
		t.Errorf("want a *FontWarning, got %T", err)
	}
}

func TestResolveMissingFonts(t *testing.T) {
	dir := t.TempDir()
	pack(t, dir, "name: lost\nfonts:\n  gone: Gone.ttf\n  here:\n    regular: Here.ttf\n    bold: HereBold.ttf\n", map[string]string{"fonts/Here.ttf": "h"})
	c, _ := ScanDir(dir, builtin(defaultManifest))
	r, err := c.Resolve(Ref{Name: "lost"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.ReadFont("gone", StyleRegular); err == nil {
		t.Error("a missing font was read")
	}
	var got []string
	for _, e := range r.MissingFonts() {
		got = append(got, e.Error())
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{"lost", "gone", "Gone.ttf", "HereBold.ttf"} {
		if !strings.Contains(all, want) {
			t.Errorf("MissingFonts has no %q:\n%s", want, all)
		}
	}
	if len(got) != 2 {
		t.Errorf("want 2 missing, got %d:\n%s", len(got), all)
	}
}

func TestResolveCycles(t *testing.T) {
	// the packs are built straight into the catalog: a cycle needs
	// themes that extend each other
	c := catalog(t, "name: a\nextends: b\n", "name: b\nextends: a\n", "name: me\nextends: me\n")
	_, err := c.Resolve(Ref{Name: "a"})
	if err == nil || !strings.Contains(err.Error(), "theme cycle: a@0.0.0 -> b@0.0.0 -> a@0.0.0") {
		t.Errorf("cycle: %v", err)
	}
	_, err = c.Resolve(Ref{Name: "me"})
	if err == nil || !strings.Contains(err.Error(), "theme cycle: me@0.0.0 -> me@0.0.0") {
		t.Errorf("self: %v", err)
	}
}

func TestResolveCycleByVersion(t *testing.T) {
	c := catalog(t,
		"name: a\nversion: 1.0.0\nextends: a@2.0.0\n",
		"name: a\nversion: 2.0.0\nextends: a@1.0.0\n",
		"name: b\nversion: 1.0.0\n",
		"name: b\nversion: 2.0.0\nextends: b@1.0.0\n",
	)
	if _, err := c.Resolve(Ref{Name: "a"}); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Errorf("a@1 and a@2 extend each other: %v", err)
	}
	if _, err := c.Resolve(Ref{Name: "b"}); err != nil {
		t.Errorf("b@2 extends b@1 is not a cycle: %v", err)
	}
}

func TestResolveMissingParent(t *testing.T) {
	c := catalog(t, "name: orphan\nextends: ghost@1.0.0\n")
	_, err := c.Resolve(Ref{Name: "orphan"})
	if err == nil || !strings.Contains(err.Error(), `"orphan@0.0.0"`) || !strings.Contains(err.Error(), `ghost@1.0.0`) {
		t.Errorf("missing parent: %v", err)
	}
}

func TestResolveTooDeep(t *testing.T) {
	var ms []string
	for i := range 20 {
		m := "name: t" + string(rune('a'+i)) + "\n"
		if i > 0 {
			m += "extends: t" + string(rune('a'+i-1)) + "\n"
		}
		ms = append(ms, m)
	}
	c := catalog(t, ms...)
	if _, err := c.Resolve(Ref{Name: "tt"}); err == nil || !strings.Contains(err.Error(), "16") {
		t.Errorf("deep chain: %v", err)
	}
}

func TestResolveColourErrors(t *testing.T) {
	for name, m := range map[string]string{
		"alias cycle":   "name: c1\ncolours:\n  a: b\n  b: a\n",
		"alias unknown": "name: c2\ncolours:\n  a: nowhere\n",
	} {
		c := catalog(t, m)
		ref := Ref{Name: strings.SplitN(strings.TrimPrefix(m, "name: "), "\n", 2)[0]}
		if _, err := c.Resolve(ref); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestResolveDefaultStandsAlone(t *testing.T) {
	c := catalog(t)
	r, err := c.Resolve(Ref{Name: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Chain) != 1 {
		t.Errorf("default has no parent, the chain is %d long", len(r.Chain))
	}
	if r.PDF.Kind != yaml.MappingNode {
		t.Errorf("pdf node kind %v", r.PDF.Kind)
	}
}

func TestResolveByPath(t *testing.T) {
	c := catalog(t)
	wip := t.TempDir()
	writeFile(t, wip, "theme.yaml", "name: wip\ncolours:\n  x: \"#123456\"\n")
	p, err := OpenPack(wip)
	if err != nil {
		t.Fatal(err)
	}
	c.Use(p)
	r, err := c.Resolve(Ref{Name: "wip"})
	if err != nil || r.Colours["x"] != "#123456" {
		t.Errorf("by path: %v, %v", r, err)
	}
}

func TestFontHas(t *testing.T) {
	f := Font{Regular: "R.ttf", Italic: "I.ttf"}
	if !f.Has(StyleRegular) || !f.Has(StyleItalic) || f.Has(StyleBold) || f.Has(StyleBoldItalic) {
		t.Error("Has is wrong")
	}
}
