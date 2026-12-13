package theme

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestDEP09RejectsYAMLAliasAndDeepNesting(t *testing.T) {
	// YAML alias bomb inside theme.yaml.
	aliasYAML := []byte("name: bomb\nversion: 1.0.0\npdf:\n  a: &a [x, x]\n  b: *a\n")
	if _, err := ParseManifest(aliasYAML); err == nil || !strings.Contains(err.Error(), "aliases") {
		t.Fatalf("ParseManifest(alias) = %v, want alias error", err)
	}

	// Deeply nested YAML (> maxYAMLDepth levels).
	var deep strings.Builder
	deep.WriteString("name: deep\nversion: 1.0.0\npdf:\n")
	for i := range maxYAMLDepth + 5 {
		deep.WriteString(strings.Repeat("  ", i+1) + "k:\n")
	}
	deep.WriteString(strings.Repeat("  ", maxYAMLDepth+6) + "v: 1\n")
	if _, err := ParseManifest([]byte(deep.String())); err == nil || !strings.Contains(err.Error(), "nesting") {
		t.Fatalf("ParseManifest(deep) = %v, want nesting depth error", err)
	}

	// Style file YAML alias and oversized YAML style file.
	m, err := ParseManifest([]byte("name: s\nversion: 1.0.0\npdf: pdf.yaml\n"))
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	fsAlias := fstest.MapFS{
		"pdf.yaml": &fstest.MapFile{Data: []byte("a: &a {x: 1}\nb: *a\n")},
	}
	if err := m.LoadFiles(fsAlias); err == nil || !strings.Contains(err.Error(), "aliases") {
		t.Fatalf("LoadFiles(alias) = %v, want alias error", err)
	}
	fsBig := fstest.MapFS{
		"pdf.yaml": &fstest.MapFile{Data: make([]byte, maxYAMLStyleBytes+1)},
	}
	if err := m.LoadFiles(fsBig); err == nil || !strings.Contains(err.Error(), "larger") {
		t.Fatalf("LoadFiles(oversized yaml) = %v, want size error", err)
	}
}
