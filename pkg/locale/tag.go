package locale

import (
	"fmt"
	"strings"
)

// NormalizeTag writes a language tag the way language files are named: the
// language in lower case, a script (four letters) with a capital, a region
// (two letters, or three digits) in upper case, joined by "-". "pt_BR" is
// "pt-BR".
func NormalizeTag(tag string) (string, error) {
	bad := fmt.Errorf("%q is not a language tag: write a language, then optionally a script and a region, like it, pt-BR or sr-Latn", tag)
	parts := strings.Split(strings.ReplaceAll(tag, "_", "-"), "-")
	if l := len(parts[0]); l < 2 || l > 3 || !letters(parts[0]) {
		return "", bad
	}
	out := []string{strings.ToLower(parts[0])}
	rest := parts[1:]
	if len(rest) > 0 && len(rest[0]) == 4 && letters(rest[0]) {
		out = append(out, strings.ToUpper(rest[0][:1])+strings.ToLower(rest[0][1:]))
		rest = rest[1:]
	}
	if len(rest) > 0 && (len(rest[0]) == 2 && letters(rest[0]) || len(rest[0]) == 3 && digits(rest[0])) {
		out = append(out, strings.ToUpper(rest[0]))
		rest = rest[1:]
	}
	if len(rest) > 0 {
		return "", bad
	}
	return strings.Join(out, "-"), nil
}

func letters(s string) bool {
	for _, r := range s {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return false
		}
	}
	return s != ""
}

func digits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// chain is a normalised tag and what it falls back to, longest first:
// sr-Latn-RS, sr-Latn, sr.
func chain(tag string) []string {
	var out []string
	for {
		out = append(out, tag)
		i := strings.LastIndex(tag, "-")
		if i < 0 {
			return out
		}
		tag = tag[:i]
	}
}
