package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/locale"
)

const sample = `// Italian translation, courtesy of Marco Ciampa <ciampix@posteo.net>
:appendix-caption: Appendice
:appendix-refsig: {appendix-caption}
:caution-caption: Attenzione
//:chapter-signifier: ???
:example-caption: Esempio
ifdef::listing-caption[:listing-caption: Elenco]
ifdef::manname-title[:manname-title: Nome]
:note-caption: Nota
:section-refsig: Sezione
:toc-title: Indice
:warning-caption: Attenzione
`

func TestParseAdoc(t *testing.T) {
	labels, credit := parseAdoc([]byte(sample))
	want := map[string]string{
		"caption.appendix": "Appendice", "admonition.caution": "Attenzione", "caption.example": "Esempio",
		"caption.listing": "Elenco", "admonition.note": "Nota", "reference.section": "Sezione",
		"title.toc": "Indice", "admonition.warning": "Attenzione",
	}
	if len(labels) != len(want) {
		t.Errorf("labels: %v", labels)
	}
	for k, v := range want {
		if labels[k] != v {
			t.Errorf("%s = %q, want %q", k, labels[k], v)
		}
	}
	if credit != "Marco Ciampa" {
		t.Errorf("credit %q: the e-mail address stays out", credit)
	}
	if _, c := parseAdoc([]byte(":note-caption: Note\n")); c != "" {
		t.Errorf("credit %q with no comment", c)
	}
}

func TestGenerate(t *testing.T) {
	src, out := t.TempDir(), t.TempDir()
	write := func(dir, name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(src, "attributes-it.adoc", sample)
	write(src, "attributes-pt_BR.adoc", "// Brazilian\n:note-caption: Nota\n")
	write(src, "attributes-zh_CN.adoc", ":note-caption: 笔记\n")
	write(src, "attributes.adoc", "ifdef::lang[include::attributes-{lang}.adoc[]]\n")
	over := overrides{"it": {"admonition.warning": {Asciidoctor: "Attenzione", Aldvs: "Avvertenza"}}}
	if err := generate(src, out, []string{"zh_CN"}, over); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(out)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "it.yaml,pt-BR.yaml" {
		t.Fatalf("files: %v", names)
	}
	b, _ := os.ReadFile(filepath.Join(out, "it.yaml"))
	p, ps := locale.Parse(b, "it.yaml")
	if p == nil {
		t.Fatalf("it.yaml does not parse: %v\n%s", ps, b)
	}
	if p.Labels["admonition.warning"] != "Avvertenza" || p.Labels["admonition.caution"] != "Attenzione" {
		t.Errorf("override: %v", p.Labels)
	}
	if !strings.Contains(p.Source, "attributes-it.adoc") || !strings.Contains(p.Source, "Marco Ciampa") {
		t.Errorf("source %q", p.Source)
	}
	// an override whose Asciidoctor value changed must be looked at again
	over["it"]["admonition.warning"] = override{Asciidoctor: "Cautela", Aldvs: "Avvertenza"}
	if err := generate(src, t.TempDir(), nil, over); err == nil || !strings.Contains(err.Error(), "admonition.warning") {
		t.Errorf("a stale override passed: %v", err)
	}
	// an override of a key the file does not have
	over["it"] = map[string]override{"label.version": {Asciidoctor: "x", Aldvs: "y"}}
	if err := generate(src, t.TempDir(), nil, over); err == nil {
		t.Error("an override of a missing label passed")
	}
}

func TestReadOverrides(t *testing.T) {
	f := filepath.Join(t.TempDir(), "o.yaml")
	if err := os.WriteFile(f, []byte("it:\n  admonition.warning:\n    asciidoctor: A\n    aldvs: B\n    why: because\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o, err := readOverrides(f)
	if err != nil || o["it"]["admonition.warning"].Aldvs != "B" {
		t.Errorf("%v, %v", o, err)
	}
	if _, err := readOverrides(filepath.Join(t.TempDir(), "none.yaml")); err != nil {
		t.Errorf("no file, no overrides: %v", err)
	}
	if err := os.WriteFile(f, []byte("it:\n  admonition.warning: {aldvs: B}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readOverrides(f); err == nil {
		t.Error("an override without the Asciidoctor value was accepted")
	}
}

// With the locale files of Asciidoctor at hand (ASCIIDOCTOR_LOCALE_DIR), the
// embedded packs must say what those files say, but for the overrides.
func TestBuiltinPacksMatchAsciidoctor(t *testing.T) {
	src := os.Getenv("ASCIIDOCTOR_LOCALE_DIR")
	if src == "" {
		t.Skip("ASCIIDOCTOR_LOCALE_DIR is not set: the source files are not at hand")
	}
	over, err := readOverrides("overrides.yaml")
	if err != nil {
		t.Fatal(err)
	}
	add, err := readAdded("added.yaml")
	if err != nil {
		t.Fatal(err)
	}
	built, _ := filepath.Glob(filepath.Join("..", "builtin", "*.yaml"))
	if len(built) == 0 {
		t.Fatal("no embedded packs")
	}
	for _, f := range built {
		tag := strings.TrimSuffix(filepath.Base(f), ".yaml")
		b, _ := os.ReadFile(f)
		p, _ := locale.Parse(b, filepath.Base(f))
		if p == nil {
			t.Errorf("%s does not parse", f)
			continue
		}
		adoc, err := os.ReadFile(filepath.Join(src, "attributes-"+strings.ReplaceAll(tag, "-", "_")+".adoc"))
		if err != nil {
			t.Errorf("%s: %v", tag, err)
			continue
		}
		labels, _ := parseAdoc(adoc)
		for k, v := range labels {
			if o, ok := over[tag][k]; ok {
				v = o.Aldvs
			}
			if p.Labels[k] != v {
				t.Errorf("%s %s = %q, Asciidoctor has %q", tag, k, p.Labels[k], v)
			}
		}
		if len(p.Labels) != len(labels)+len(add[tag]) {
			t.Errorf("%s has %d labels, Asciidoctor %d", tag, len(p.Labels), len(labels))
		}
	}
}
