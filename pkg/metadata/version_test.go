package metadata

import "testing"

func TestVersionsAreParsedAndCompared(t *testing.T) {
	for _, c := range []struct {
		have, need string
		want       bool
	}{
		{"0.4.0", "0.4.0", true}, {"0.4.1", "0.4.0", true}, {"0.3.9", "0.4.0", false},
		{"v1.0.0-rc1", "0.9", true}, {"1", "1.0.1", false}, {"2.0.0+build5", "1.99.99", true},
	} {
		got, err := AtLeast(c.have, c.need)
		if err != nil || got != c.want {
			t.Errorf("AtLeast(%q, %q) = %v, %v; want %v", c.have, c.need, got, err, c.want)
		}
	}
	for _, bad := range []string{"", "x.y.z", "1.2.3.4", "1..2", "-1.0"} {
		if _, err := ParseVersion(bad); err == nil {
			t.Errorf("%q is accepted as a version", bad)
		}
	}
	if _, err := AtLeast("1.0.0", "nope"); err == nil {
		t.Error("a bad minimum is accepted")
	}
}

func TestOnlyABuildFromACheckoutMayAssumeAVersion(t *testing.T) {
	old := Version
	t.Cleanup(func() { Version = old })
	Version = "0.0.0"
	if v, ok := Effective(""); v != "" || !ok {
		t.Errorf("a checkout without an assumed version checks nothing: %q %v", v, ok)
	}
	if v, ok := Effective("0.4.2"); v != "0.4.2" || !ok {
		t.Errorf("a checkout takes the assumed version: %q %v", v, ok)
	}
	Version = "1.2.3"
	if v, ok := Effective(""); v != "1.2.3" || !ok {
		t.Errorf("a release build uses its version: %q %v", v, ok)
	}
	if _, ok := Effective("0.4.2"); ok {
		t.Error("a release build accepts an assumed version")
	}
}
