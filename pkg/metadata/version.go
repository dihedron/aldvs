package metadata

import (
	"fmt"
	"strconv"
	"strings"
)

// Stamped tells whether the build carries a release version: the linker sets
// Version (GoReleaser does); a build from a checkout keeps the default 0.0.0.
func Stamped() bool { return Version != "0.0.0" }

// ParseVersion reads a version, x, x.y or x.y.z, with an optional leading v;
// a pre-release or build suffix (-rc1, +meta) is ignored.
func ParseVersion(s string) ([3]int, error) {
	var v [3]int
	t := strings.TrimPrefix(strings.TrimSpace(s), "v")
	if i := strings.IndexAny(t, "-+"); i >= 0 {
		t = t[:i]
	}
	parts := strings.Split(t, ".")
	if t == "" || len(parts) > 3 {
		return v, fmt.Errorf("%q is not a version: write x.y.z", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, fmt.Errorf("%q is not a version: write x.y.z", s)
		}
		v[i] = n
	}
	return v, nil
}

// AtLeast tells whether version have is need or later.
func AtLeast(have, need string) (bool, error) {
	h, err := ParseVersion(have)
	if err != nil {
		return false, err
	}
	n, err := ParseVersion(need)
	if err != nil {
		return false, err
	}
	for i := range h {
		if h[i] != n[i] {
			return h[i] > n[i], nil
		}
	}
	return true, nil
}

// Effective is the version that a document's minimum is compared with: the
// version of the build. A build from a checkout takes the assumed version,
// if any, and without one gives "" (no check). A release build cannot assume
// a version: ok is false when one is given.
func Effective(assumed string) (version string, ok bool) {
	if Stamped() {
		return Version, assumed == ""
	}
	return assumed, true
}
