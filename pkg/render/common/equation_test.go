package common

import "testing"

func TestEquationLabel(t *testing.T) {
	n := 0
	for _, c := range []struct {
		src      string
		numbered bool
		want     string
	}{
		{"a = b", true, "(1)"},
		{`a = b \tag{3a}`, true, "(3a)"},
		{`a = b \tag*{†}`, false, "†"},
		{"a = b", false, ""},
		{"c = d", true, "(2)"},
	} {
		if got := EquationLabel(c.src, c.numbered, &n); got != c.want {
			t.Errorf("%q: %q, want %q", c.src, got, c.want)
		}
	}
}
