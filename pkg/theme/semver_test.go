package theme

import "testing"

func TestParseVersion(t *testing.T) {
	good := map[string]string{
		"0.0.0": "0.0.0", "1.2.3": "1.2.3", "10.20.30": "10.20.30",
		"1.0.0-rc.1": "1.0.0-rc.1", "1.0.0-alpha.beta.1": "1.0.0-alpha.beta.1",
		"1.0.0-0": "1.0.0-0", "1.0.0+build.5": "1.0.0", "1.0.0-x+y": "1.0.0-x",
	}
	for in, want := range good {
		v, err := ParseVersion(in)
		if err != nil {
			t.Errorf("ParseVersion(%q): %v", in, err)
			continue
		}
		if v.String() != want {
			t.Errorf("ParseVersion(%q).String() = %q, want %q", in, v, want)
		}
	}
	for _, in := range []string{
		"", "1", "1.2", "1.2.3.4", "v1.2.3", "01.2.3", "1.02.3", "1.2.03",
		"1.2.-3", "a.b.c", "1.0.0-", "1.0.0-01", "1.0.0-a..b", "1.0.0-a_b",
		"1.0.0+", "99999999999999999999.0.0", " 1.0.0",
	} {
		if _, err := ParseVersion(in); err == nil {
			t.Errorf("ParseVersion(%q) succeeded", in)
		}
	}
}

func TestVersionCompare(t *testing.T) {
	// the order of semver.org, section 11
	order := []string{
		"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta",
		"1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1",
		"1.1.0", "2.0.0", "10.0.0",
	}
	for i, a := range order {
		for j, b := range order {
			va, vb := MustVersion(a), MustVersion(b)
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := va.Compare(vb); got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d", a, b, got, want)
			}
		}
	}
	if MustVersion("1.0.0+a").Compare(MustVersion("1.0.0+b")) != 0 {
		t.Error("build metadata must not count")
	}
}

func TestVersionRelease(t *testing.T) {
	if !MustVersion("1.0.0").IsRelease() || MustVersion("1.0.0-rc.1").IsRelease() {
		t.Error("IsRelease is wrong")
	}
	if !MustVersion("0.0.0").IsRelease() {
		t.Error("0.0.0 is a release")
	}
}

func TestMustVersionPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("MustVersion(bad) did not panic")
		}
	}()
	MustVersion("bad")
}
