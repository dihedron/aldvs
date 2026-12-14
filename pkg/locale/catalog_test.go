package locale

import (
	"errors"
	"testing"
	"testing/fstest"
)

func dirFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for n, b := range files {
		m[n] = &fstest.MapFile{Data: []byte(b)}
	}
	return m
}

func TestLabelsEnglish(t *testing.T) {
	c, errs := NewCatalog(nil)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	l, err := c.Labels("en")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range Keys() {
		if l.Get(k.Key) != k.English {
			t.Errorf("%s = %q, want %q", k.Key, l.Get(k.Key), k.English)
		}
	}
	if l.Get("nope") != "" {
		t.Error("an unknown key has a label")
	}
}

func TestLabelsItalian(t *testing.T) {
	c, _ := NewCatalog(nil)
	l, err := c.Labels("it")
	if err != nil {
		t.Fatal(err)
	}
	if l.Get("admonition.note") != "Nota" || l.Get("admonition.warning") != "Avvertenza" || l.Get("admonition.caution") != "Attenzione" {
		t.Errorf("Italian: %q %q %q", l.Get("admonition.note"), l.Get("admonition.warning"), l.Get("admonition.caution"))
	}
	if l.Source("admonition.note") != "it" {
		t.Errorf("source of note: %q", l.Source("admonition.note"))
	}
}

func TestDirectoryBeatsTheEmbeddedPack(t *testing.T) {
	dir := dirFS(map[string]string{"it.yaml": "lang: it\nadmonition:\n  note: Annotazione\n"})
	c, errs := NewCatalog(dir)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	l, err := c.Labels("it")
	if err != nil {
		t.Fatal(err)
	}
	if l.Get("admonition.note") != "Annotazione" {
		t.Errorf("note = %q: the directory comes first", l.Get("admonition.note"))
	}
	// what the file leaves out comes from the embedded Italian, not from English
	if l.Get("admonition.tip") != "Suggerimento" || l.Source("admonition.tip") != "it" {
		t.Errorf("tip = %q from %q", l.Get("admonition.tip"), l.Source("admonition.tip"))
	}
}

func TestFallbackByTag(t *testing.T) {
	dir := dirFS(map[string]string{"xx.yaml": "lang: xx\nadmonition:\n  note: Nota\n", "xx-YY.yaml": "lang: xx-YY\nadmonition:\n  tip: Dica\n"})
	c, _ := NewCatalog(dir)
	l, err := c.Labels("xx-YY")
	if err != nil {
		t.Fatal(err)
	}
	if l.Get("admonition.tip") != "Dica" || l.Source("admonition.tip") != "xx-YY" {
		t.Errorf("tip from the full tag: %q %q", l.Get("admonition.tip"), l.Source("admonition.tip"))
	}
	if l.Get("admonition.note") != "Nota" || l.Source("admonition.note") != "xx" {
		t.Errorf("note from the language: %q %q", l.Get("admonition.note"), l.Source("admonition.note"))
	}
	if l.Get("admonition.caution") != "Caution" || l.Source("admonition.caution") != "en" {
		t.Errorf("caution: %q from %q", l.Get("admonition.caution"), l.Source("admonition.caution"))
	}
	l, err = c.Labels("xx-YY-x")
	if err == nil {
		t.Errorf("a tag that does not parse is an error: %v", l)
	}
	l, err = c.Labels("xx-ZZ") // no xx-ZZ: the language is found
	if err != nil || l.Get("admonition.note") != "Nota" {
		t.Errorf("xx-ZZ: %v, %v", l, err)
	}
	// the embedded pt-BR comes before the directory's pt: the full tag first
	pt, _ := NewCatalog(dirFS(map[string]string{"pt.yaml": "lang: pt\nadmonition:\n  note: Anotacao\n"}))
	if l, _ := pt.Labels("pt-BR"); l.Source("admonition.note") != "pt-BR" {
		t.Errorf("full tag first: note from %q", l.Source("admonition.note"))
	}
}

func TestLabelsMissingKeyIsEnglish(t *testing.T) {
	dir := dirFS(map[string]string{"xx.yaml": "lang: xx\nadmonition:\n  note: Xnote\n"})
	c, _ := NewCatalog(dir)
	l, err := c.Labels("xx")
	if err != nil {
		t.Fatal(err)
	}
	if l.Get("admonition.tip") != "Tip" || l.Source("admonition.tip") != "en" {
		t.Errorf("tip: %q from %q", l.Get("admonition.tip"), l.Source("admonition.tip"))
	}
}

func TestLabelsNoPack(t *testing.T) {
	c, _ := NewCatalog(nil)
	l, err := c.Labels("xx")
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Tag != "xx" {
		t.Fatalf("err = %v, want a *NotFoundError", err)
	}
	if l == nil || l.Get("admonition.note") != "Note" {
		t.Errorf("English labels come with the error: %v", l)
	}
}

func TestAliases(t *testing.T) {
	dir := dirFS(map[string]string{"zh-CN.yaml": "lang: zh-CN\naliases: [zh]\nadmonition:\n  caution: 注意\n"})
	c, errs := NewCatalog(dir)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	l, err := c.Labels("zh")
	if err != nil || l.Get("admonition.caution") != "注意" {
		t.Errorf("zh by alias: %v, %v", l, err)
	}
	if _, err := c.Labels("ko"); err == nil {
		t.Error("ko has no pack and no alias")
	}
}

func TestNewCatalogReportsBadFiles(t *testing.T) {
	dir := dirFS(map[string]string{
		"it.yaml":    "lang: it\nadmonition:\n  note: Nota\n",
		"bad.yaml":   "lang: de\n",
		"notes.txt":  "ignored",
		"sub/x.yaml": "lang: x\n",
	})
	c, errs := NewCatalog(dir)
	if len(errs) != 1 {
		t.Errorf("want one error for bad.yaml, got %v", errs)
	}
	if l, err := c.Labels("it"); err != nil || l.Get("admonition.note") != "Nota" {
		t.Errorf("the good file is lost: %v, %v", l, err)
	}
}

func TestDocumentAttributesWin(t *testing.T) {
	c, _ := NewCatalog(nil)
	l, _ := c.Labels("it")
	l = l.WithAttributes(map[string]string{"note-caption": "Annotazione", "figure-caption": "Fig.", "toc-title": "Sommario", "other": "x"})
	if l.Get("admonition.note") != "Annotazione" || l.Get("caption.figure") != "Fig." || l.Get("title.toc") != "Sommario" {
		t.Errorf("attributes: %q %q %q", l.Get("admonition.note"), l.Get("caption.figure"), l.Get("title.toc"))
	}
	if l.Source("admonition.note") != "document" || l.Get("admonition.tip") != "Suggerimento" {
		t.Errorf("source %q, tip %q", l.Source("admonition.note"), l.Get("admonition.tip"))
	}
	if l.Has("admonition.nothing") {
		t.Error("Has(unknown)")
	}
	// the original is not changed
	if l2, _ := c.Labels("it"); l2.Get("admonition.note") != "Nota" {
		t.Error("WithAttributes changed the labels it was called on")
	}
}

func TestAll(t *testing.T) {
	c, _ := NewCatalog(dirFS(map[string]string{"xx.yaml": "lang: xx\n"}))
	l, _ := c.Labels("it")
	all := l.All()
	if len(all) != len(Keys()) || all["admonition.warning"] != "Avvertenza" {
		t.Errorf("All: %v", all)
	}
	tags := c.Tags()
	found := map[string]bool{}
	for _, tag := range tags {
		found[tag] = true
	}
	if !found["xx"] || !found["it"] || !found["en"] {
		t.Errorf("Tags: %v", tags)
	}
}

func TestDescribe(t *testing.T) {
	c, _ := NewCatalog(dirFS(map[string]string{
		"xx.yaml": "lang: xx\nname: Xish\n",
		"it.yaml": "lang: it\nname: Italiano\n",
	}))
	got := map[string]Entry{}
	for _, e := range c.Describe() {
		got[e.Tag] = e
	}
	if e := got["xx"]; !e.InDir || e.Builtin || e.Name != "Xish" {
		t.Errorf("xx: %+v", e)
	}
	if e := got["it"]; !e.InDir || !e.Builtin || e.Name != "Italiano" {
		t.Errorf("it: %+v", e)
	}
	if e := got["de"]; e.InDir || !e.Builtin {
		t.Errorf("de: %+v", e)
	}
	d := c.Describe()
	if len(d) != len(c.Tags()) || d[0].Tag > d[1].Tag {
		t.Errorf("Describe is not sorted or not whole: %d entries", len(d))
	}
}
