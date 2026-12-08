// Package theme loads theme packs: the manifest, the zip archive or directory
// that holds fonts and images, the catalogue of packs in a theme directory,
// and the resolution of "extends" into one effective theme. It knows nothing
// of a renderer: it hands each renderer its section of the merged theme.
package theme

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a semantic version, 2.0.0 of semver.org. Build metadata is
// accepted and dropped: it does not take part in comparisons.
type Version struct {
	Major, Minor, Patch uint64
	Pre                 []string
}

// ParseVersion reads "1.2.3" or "1.2.3-rc.1", with or without "+build".
func ParseVersion(s string) (Version, error) {
	bad := func(why string) (Version, error) {
		return Version{}, fmt.Errorf("%q is not a version: %s (write major.minor.patch, like 1.0.3)", s, why)
	}
	core, _, _ := strings.Cut(s, "+")
	if strings.HasSuffix(s, "+") {
		return bad("empty build metadata")
	}
	core, pre, hasPre := strings.Cut(core, "-")
	parts := strings.Split(core, ".")
	if len(parts) != 3 {
		return bad("it needs three numbers")
	}
	var v Version
	for i, p := range parts {
		n, ok := number(p)
		if !ok {
			return bad("a number has digits only, with no leading zero")
		}
		*[]*uint64{&v.Major, &v.Minor, &v.Patch}[i] = n
	}
	if hasPre {
		for _, id := range strings.Split(pre, ".") {
			if id == "" {
				return bad("empty pre-release part")
			}
			for _, r := range id {
				if r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
					return bad("a pre-release part has letters, digits and - only")
				}
			}
			if _, isNum := number(id); !isNum && isDigits(id) {
				return bad("a numeric pre-release part has no leading zero")
			}
			v.Pre = append(v.Pre, id)
		}
	}
	return v, nil
}

// MustVersion is ParseVersion for constants: it panics on a bad version.
func MustVersion(s string) Version {
	v, err := ParseVersion(s)
	if err != nil {
		panic(err)
	}
	return v
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// number reads digits with no leading zero.
func number(s string) (uint64, bool) {
	if !isDigits(s) || len(s) > 1 && s[0] == '0' {
		return 0, false
	}
	n, err := strconv.ParseUint(s, 10, 64)
	return n, err == nil
}

// String is the version without build metadata.
func (v Version) String() string {
	s := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if len(v.Pre) > 0 {
		s += "-" + strings.Join(v.Pre, ".")
	}
	return s
}

// IsRelease reports whether the version has no pre-release part.
func (v Version) IsRelease() bool { return len(v.Pre) == 0 }

// Compare returns -1, 0 or 1 by the precedence rules of semver.
func (v Version) Compare(o Version) int {
	for _, p := range [][2]uint64{{v.Major, o.Major}, {v.Minor, o.Minor}, {v.Patch, o.Patch}} {
		if c := cmp(p[0], p[1]); c != 0 {
			return c
		}
	}
	switch {
	case v.IsRelease() && o.IsRelease():
		return 0
	case v.IsRelease():
		return 1
	case o.IsRelease():
		return -1
	}
	for i := 0; i < len(v.Pre) && i < len(o.Pre); i++ {
		a, b := v.Pre[i], o.Pre[i]
		an, aok := number(a)
		bn, bok := number(b)
		var c int
		switch {
		case aok && bok:
			c = cmp(an, bn)
		case aok:
			c = -1 // numeric parts come before the others
		case bok:
			c = 1
		default:
			c = strings.Compare(a, b)
		}
		if c != 0 {
			return c
		}
	}
	return cmp(uint64(len(v.Pre)), uint64(len(o.Pre)))
}

func cmp(a, b uint64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
