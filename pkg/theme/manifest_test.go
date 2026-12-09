package theme

import (
	"strings"
	"testing"
)

const full = `
name: enterprise
version: 1.0.3
description: Company reports.
author: Andrea Funtò <dihedron.dev@gmail.com>
maintainer: Some One <some.one@example.com>
extends: base@2.1.0
fonts:
  mono: Mono.ttf
  sans:
    regular: Sans.ttf
    bold: Sans-Bold.ttf
    italic: Sans-Italic.ttf
    bold-italic: Sans-BoldItalic.ttf
colours:
  teal: "#00796b"
  accent: teal
pdf:
  text:
    size: 11pt
`

func TestParseManifest(t *testing.T) {
	m, err := ParseManifest([]byte(full))
	if err != nil {
		t.Fatal(err)
	}
	if m.Name != "enterprise" || m.Version.String() != "1.0.3" || m.Description != "Company reports." {
		t.Errorf("identity: %+v", m)
	}
	if m.Author != "Andrea Funtò <dihedron.dev@gmail.com>" || m.Maintainer != "Some One <some.one@example.com>" {
		t.Errorf("people: %q, %q", m.Author, m.Maintainer)
	}
	if m.Extends.Name != "base" || m.Extends.Version == nil || m.Extends.Version.String() != "2.1.0" {
		t.Errorf("extends: %+v", m.Extends)
	}
	if got := m.Fonts["mono"]; got != (Font{Regular: "Mono.ttf"}) {
		t.Errorf("short font: %+v", got)
	}
	if got := m.Fonts["sans"]; got != (Font{"Sans.ttf", "Sans-Bold.ttf", "Sans-Italic.ttf", "Sans-BoldItalic.ttf", ""}) {
		t.Errorf("long font: %+v", got)
	}
	if m.Colours["accent"] != "teal" || m.Colours["teal"] != "#00796b" {
		t.Errorf("colours: %v", m.Colours)
	}
	if m.PDF == nil {
		t.Error("pdf section is missing")
	}
	if got := m.FileName(); got != "enterprise-1.0.3.zip" {
		t.Errorf("FileName = %q", got)
	}
}

func TestManifestDefaults(t *testing.T) {
	m, err := ParseManifest([]byte("name: plain\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Version.String() != "0.0.0" || m.FileName() != "plain-0.0.0.zip" {
		t.Errorf("version %s, file %s", m.Version, m.FileName())
	}
	if m.Extends.Name != "default" || m.Extends.Version != nil {
		t.Errorf("extends %+v: a theme with no extends extends default", m.Extends)
	}
}

func TestManifestAmericanColors(t *testing.T) {
	m, err := ParseManifest([]byte("name: us\ncolors:\n  red: \"#ff0000\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if m.Colours["red"] != "#ff0000" {
		t.Errorf("colours: %v", m.Colours)
	}
}

func TestManifestErrors(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"empty":           {"", "name"},
		"no name":         {"version: 1.0.0\n", "name"},
		"upper case name": {"name: Enterprise\n", "name"},
		"leading digit":   {"name: 1st\n", "name"},
		"space in name":   {"name: my theme\n", "name"},
		"at in name":      {"name: a@b\n", "name"},
		"bad version":     {"name: a\nversion: 1.0\n", "version"},
		"numeric version": {"name: a\nversion: 1\n", "version"},
		"bare author":     {"name: a\nauthor: Andrea\n", "author"},
		"bad maintainer":  {"name: a\nmaintainer: \"<>\"\n", "maintainer"},
		"author no name":  {"name: a\nauthor: x@example.com\n", "author"},
		"unknown key":     {"name: a\nfoo: 1\n", "foo"},
		"both spellings":  {"name: a\ncolours: {}\ncolors: {}\n", "colours"},
		"bad extends":     {"name: a\nextends: b@1\n", "extends"},
		"empty extends":   {"name: a\nextends: \"\"\n", "extends"},
		"font style":      {"name: a\nfonts:\n  f:\n    huge: X.ttf\n", "huge"},
		"font no regular": {"name: a\nfonts:\n  f:\n    bold: X.ttf\n", "regular"},
		"font path":       {"name: a\nfonts:\n  f: ../X.ttf\n", "../X.ttf"},
		"font absolute":   {"name: a\nfonts:\n  f: /etc/X.ttf\n", "/etc/X.ttf"},
		"font key":        {"name: a\nfonts:\n  Bad Key: X.ttf\n", "Bad Key"},
		"colour value":    {"name: a\ncolours:\n  x: \"red!\"\n", "red!"},
		"colour key":      {"name: a\ncolours:\n  \"#x\": \"#000000\"\n", "#x"},
		"not yaml":        {"name: [", "yaml"},
		"pdf not a map":   {"name: a\npdf: 3\n", "pdf"},
		"not a mapping":   {"- a\n", "mapping"},
	}
	for name, c := range cases {
		_, err := ParseManifest([]byte(c.in))
		if err == nil {
			t.Errorf("%s: no error", name)
			continue
		}
		if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.want)) {
			t.Errorf("%s: error %q does not mention %q", name, err, c.want)
		}
	}
}

func TestParseRef(t *testing.T) {
	r, err := ParseRef("enterprise")
	if err != nil || r.Name != "enterprise" || r.Version != nil || r.String() != "enterprise" {
		t.Errorf("name only: %+v %v", r, err)
	}
	r, err = ParseRef("enterprise@1.0.3-rc.1")
	if err != nil || r.Version == nil || r.String() != "enterprise@1.0.3-rc.1" {
		t.Errorf("with version: %+v %v", r, err)
	}
	for _, bad := range []string{"", "@1.0.0", "a@", "a@1", "a@1.0.0@2", "A", "a b", ">=1.0.0"} {
		if _, err := ParseRef(bad); err == nil {
			t.Errorf("ParseRef(%q) succeeded", bad)
		}
	}
}

func TestParseLoose(t *testing.T) {
	for _, in := range []string{"", "pdf:\n  text:\n    size: 12pt\n", "# only a comment\n"} {
		m, err := ParseLoose([]byte(in))
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if m.Name != LooseName || m.Extends.Name != "default" {
			t.Errorf("%q: %+v", in, m)
		}
	}
	m, err := ParseLoose([]byte("name: mine\n"))
	if err != nil || m.Name != "mine" {
		t.Errorf("a name is kept: %+v, %v", m, err)
	}
	if _, err := ParseLoose([]byte("name: Bad\n")); err == nil {
		t.Error("a bad name is still an error")
	}
	if _, err := ParseManifest(nil); err == nil {
		t.Error("a pack manifest needs a name")
	}
}

func TestDocxSectionIsReadAndMerged(t *testing.T) {
	m, err := ParseLoose([]byte("name: a\nversion: 1.0.0\ndocx:\n  page: {size: A5}\n"))
	if err != nil || m.Docx == nil {
		t.Fatalf("%v %v", m, err)
	}
	if _, err := ParseLoose([]byte("name: a\nversion: 1.0.0\ndocx: 3\n")); err == nil {
		t.Error("a docx section that is not a mapping is accepted")
	}
}

func TestFontFamily(t *testing.T) {
	m, err := ParseManifest([]byte("name: x\nfonts:\n  sans: { regular: S.ttf, family: Georgia }\n"))
	if err != nil || m.Fonts["sans"].Family != "Georgia" {
		t.Fatalf("family: %v, %+v", err, m.Fonts["sans"])
	}
}
