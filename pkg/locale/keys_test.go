package locale

import "testing"

func TestKeys(t *testing.T) {
	keys := Keys()
	if len(keys) != 23 {
		t.Fatalf("%d keys, want the 23 of the specs", len(keys))
	}
	seen, attrs := map[string]bool{}, map[string]bool{}
	for _, k := range keys {
		if seen[k.Key] || attrs[k.Attribute] {
			t.Errorf("%s / %s is twice in the table", k.Key, k.Attribute)
		}
		seen[k.Key], attrs[k.Attribute] = true, true
		if k.English == "" {
			t.Errorf("%s has no English value", k.Key)
		}
	}
	for attr, key := range map[string]string{
		"note-caption": "admonition.note", "caution-caption": "admonition.caution",
		"figure-caption": "caption.figure", "toc-title": "title.toc",
		"chapter-signifier": "signifier.chapter", "section-refsig": "reference.section",
		"last-update-label": "label.last-update",
	} {
		if got, ok := KeyOf(attr); !ok || got != key {
			t.Errorf("KeyOf(%s) = %q, %v; want %s", attr, got, ok, key)
		}
		if got, ok := AttributeOf(key); !ok || got != attr {
			t.Errorf("AttributeOf(%s) = %q, %v; want %s", key, got, ok, attr)
		}
	}
	if _, ok := KeyOf("appendix-refsig"); ok {
		t.Error("appendix-refsig is not a label")
	}
	if _, ok := AttributeOf("nope"); ok {
		t.Error("AttributeOf(nope) found")
	}
	if e, ok := English("admonition.note"); !ok || e != "Note" {
		t.Errorf("English(admonition.note) = %q", e)
	}
	if _, ok := English("nope"); ok {
		t.Error("English(nope) found")
	}
}
