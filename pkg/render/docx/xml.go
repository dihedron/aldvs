package docx

import (
	"strconv"
	"strings"
	"unicode"
)

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

// esc makes text safe in an element or an attribute: the five characters XML
// reserves are escaped and the ones XML 1.0 cannot hold are dropped.
func esc(s string) string {
	ok := true
	for _, r := range s {
		if !validXML(r) {
			ok = false
			break
		}
	}
	if !ok {
		s = strings.Map(func(r rune) rune {
			if validXML(r) {
				return r
			}
			return -1
		}, s)
	}
	return escaper.Replace(s)
}

func validXML(r rune) bool {
	return r == 0x9 || r == 0xA || r == 0xD || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || r >= 0x10000
}

// bmName is a bookmark name Word accepts: letters, digits and underscores,
// starting with a letter or an underscore, at most 40 characters.
func bmName(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	rs := []rune(b.String())
	if len(rs) == 0 || unicode.IsDigit(rs[0]) {
		rs = append([]rune{'_'}, rs...)
	}
	return string(rs[:min(len(rs), 40)])
}

func itoa(n int) string { return strconv.Itoa(n) }

// t is a run of text; the spaces are kept.
func t(s string) string { return `<w:t xml:space="preserve">` + esc(s) + `</w:t>` }
