package locale

import (
	"strings"
	"testing"
)

const italian = `
lang: it
name: Italiano
source: Asciidoctor, by Marco Ciampa
aliases: [it-IT]
admonition:
  note: Nota
  caution: Avvertenza
  warning: Attenzione
caption:
  figure: Figura
title:
  toc: Indice
`

func problems(ps []Problem) string {
	var s []string
	for _, p := range ps {
		s = append(s, p.String())
	}
	return strings.Join(s, "\n")
}

func TestParse(t *testing.T) {
	p, ps := Parse([]byte(italian), "it.yaml")
	for _, pr := range ps {
		if pr.Severity == Error {
			t.Fatalf("errors: %s", problems(ps))
		}
	}
	if p.Tag != "it" || p.Name != "Italiano" || p.Source != "Asciidoctor, by Marco Ciampa" || len(p.Aliases) != 1 || p.Aliases[0] != "it-IT" {
		t.Errorf("pack: %+v", p)
	}
	if p.Labels["admonition.caution"] != "Avvertenza" || p.Labels["title.toc"] != "Indice" || len(p.Labels) != 5 {
		t.Errorf("labels: %v", p.Labels)
	}
	// the keys the file leaves out are a warning each, which says where they come from
	w := 0
	for _, pr := range ps {
		if pr.Severity == Warning && strings.Contains(pr.Message, "en") {
			w++
		}
	}
	if want := len(Keys()) - 5; w != want {
		t.Errorf("%d warnings for missing keys, want %d:\n%s", w, want, problems(ps))
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]struct{ file, in, want string }{
		"empty":            {"it.yaml", "", "lang"},
		"no lang":          {"it.yaml", "name: x\n", "lang"},
		"not the file":     {"it.yaml", "lang: de\n", "it"},
		"bad tag":          {"x.yaml", "lang: x\n", "tag"},
		"not a mapping":    {"it.yaml", "- a\n", "mapping"},
		"unknown top key":  {"it.yaml", "lang: it\nfoo: 1\n", "foo"},
		"unknown label":    {"it.yaml", "lang: it\nadmonition:\n  danger: Pericolo\n", "admonition.danger"},
		"unknown group":    {"it.yaml", "lang: it\nbutton:\n  ok: Ok\n", "button"},
		"group is a value": {"it.yaml", "lang: it\nadmonition: Nota\n", "admonition"},
		"empty value":      {"it.yaml", "lang: it\nadmonition:\n  note: \"\"\n", "empty"},
		"newline":          {"it.yaml", "lang: it\nadmonition:\n  note: \"a\\nb\"\n", "line"},
		"value is a list":  {"it.yaml", "lang: it\nadmonition:\n  note: [a]\n", "admonition.note"},
		"bad alias":        {"it.yaml", "lang: it\naliases: [\"a b\"]\n", "a b"},
		"not yaml":         {"it.yaml", "lang: [", "yaml"},
	}
	for name, c := range cases {
		p, ps := Parse([]byte(c.in), c.file)
		if p != nil {
			t.Errorf("%s: a pack came back", name)
		}
		got := problems(ps)
		if !strings.Contains(strings.ToLower(got), strings.ToLower(c.want)) || !strings.Contains(got, "error") {
			t.Errorf("%s: problems %q do not mention %q as an error", name, got, c.want)
		}
	}
	_, ps := Parse([]byte("lang: it\nadmonition:\n  danger: P\n"), "it.yaml")
	if len(ps) == 0 || ps[0].Line != 3 {
		t.Errorf("an unknown key is reported at its line: %v", ps)
	}
}

func TestParseTagFromFileName(t *testing.T) {
	p, _ := Parse([]byte("lang: pt_BR\n"), "pt-BR.yaml")
	if p == nil || p.Tag != "pt-BR" {
		t.Errorf("pt_BR in the file, pt-BR in the name: %+v", p)
	}
}
