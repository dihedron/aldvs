package locale

import (
	"reflect"
	"testing"
)

func TestNormalizeTag(t *testing.T) {
	for in, want := range map[string]string{
		"it": "it", "IT": "it", "pt-BR": "pt-BR", "pt_BR": "pt-BR", "PT-br": "pt-BR",
		"sr-Latn": "sr-Latn", "sr_latn": "sr-Latn", "sr-latn-rs": "sr-Latn-RS", "es-419": "es-419", "fil": "fil",
	} {
		got, err := NormalizeTag(in)
		if err != nil || got != want {
			t.Errorf("NormalizeTag(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "x", "english", "pt-", "pt-B", "pt--BR", "pt BR", "12", "pt-BR-", "../etc"} {
		if got, err := NormalizeTag(bad); err == nil {
			t.Errorf("NormalizeTag(%q) = %q, want an error", bad, got)
		}
	}
}

func TestChain(t *testing.T) {
	got := chain("sr-Latn-RS")
	if want := []string{"sr-Latn-RS", "sr-Latn", "sr"}; !reflect.DeepEqual(got, want) {
		t.Errorf("chain = %v, want %v", got, want)
	}
	if got := chain("it"); !reflect.DeepEqual(got, []string{"it"}) {
		t.Errorf("chain(it) = %v", got)
	}
}
