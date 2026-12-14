package ext

import "testing"

func TestLookupAndLookupStyle(t *testing.T) {
	for _, name := range []string{"pagebreak-odd", "lof", "lot", "index", "signature"} {
		e, ok := Lookup(name)
		if !ok || e.Name != name || e.Since == "" {
			t.Errorf("Lookup(%q) = %+v, %v", name, e, ok)
		}
	}
	if _, ok := Lookup("unknown"); ok {
		t.Error("Lookup(unknown) unexpectedly succeeded")
	}
	for _, name := range []string{"footnote", "signatures"} {
		if e, ok := LookupStyle(name); !ok || e.Name != name || e.Since == "" {
			t.Errorf("LookupStyle(%q) = %+v, %v", name, e, ok)
		}
	}
	if _, ok := LookupStyle("unknown"); ok {
		t.Error("LookupStyle(unknown) unexpectedly succeeded")
	}
}
