package locale

import (
	"errors"
	"testing"
)

func TestAUD11RegionalEnglishTagsSucceed(t *testing.T) {
	cat, errs := NewCatalog(nil)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, tag := range []string{"en", "en-GB", "en-US", "en-AU"} {
		l, err := cat.Labels(tag)
		if err != nil {
			t.Errorf("Labels(%q) returned unexpected error: %v", tag, err)
		}
		if l == nil || l.Get("admonition.note") != "Note" {
			t.Errorf("Labels(%q) = %+v", tag, l)
		}
	}
	_, err := cat.Labels("zz-ZZ")
	var missing *NotFoundError
	if !errors.As(err, &missing) {
		t.Fatalf("Labels(zz-ZZ) err = %v, want *NotFoundError", err)
	}
}
