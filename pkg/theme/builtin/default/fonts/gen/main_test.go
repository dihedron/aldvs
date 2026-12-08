package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	in := filepath.Join(t.TempDir(), "icons.json")
	json := `{"heart":{"unicode":"f004","styles":["solid","regular"],"aliases":{"names":["love","heart"]}},"github":{"unicode":"f09b","styles":["brands"]}}`
	if err := os.WriteFile(in, []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{in}, &out); err != nil {
		t.Fatal(err)
	}
	want := `const iconData = "github f09b b\nheart f004 sr\nlove f004 sr"`
	if !strings.Contains(out.String(), want) || !strings.Contains(out.String(), "DO NOT EDIT") {
		t.Errorf("output:\n%s", out.String())
	}
	for name, args := range map[string][]string{"no args": nil, "missing": {in + ".no"}} {
		if run(args, &out) == nil {
			t.Errorf("%s accepted", name)
		}
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	_ = os.WriteFile(bad, []byte("{"), 0o600)
	if run([]string{bad}, &out) == nil {
		t.Error("bad json accepted")
	}
}
