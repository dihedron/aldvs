package ext

import "testing"

func TestLookupAndLookupStyle(t *testing.T) {
	for _, name := range []string{"pagebreak-odd", "lof", "lot", "index"} {
		e, ok := Lookup(name)
		if !ok || e.Name != name || e.Since == "" {
			t.Errorf("Lookup(%q) = %+v, %v", name, e, ok)
		}
	}
	if _, ok := Lookup("unknown"); ok {
		t.Error("Lookup(unknown) unexpectedly succeeded")
	}
	if e, ok := LookupStyle("footnote"); !ok || e.Name != "footnote" || e.Since == "" {
		t.Errorf("LookupStyle(footnote) = %+v, %v", e, ok)
	}
	if _, ok := LookupStyle("unknown"); ok {
		t.Error("LookupStyle(unknown) unexpectedly succeeded")
	}
}
