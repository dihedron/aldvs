package fonts

import (
	"strconv"
	"strings"
	"sync"
)

// Icon styles, the font each is drawn from.
const (
	Solid   = 's' // FontAwesome6Free-Solid.ttf
	Regular = 'r' // FontAwesome6Free-Regular.ttf
	Brands  = 'b' // FontAwesome6Brands-Regular.ttf
)

type iconEntry struct {
	r      rune
	styles string
}

var icons = sync.OnceValue(func() map[string]iconEntry {
	m := map[string]iconEntry{}
	for _, line := range strings.Split(iconData, "\n") {
		f := strings.Split(line, " ")
		if len(f) != 3 {
			continue
		}
		r, err := strconv.ParseUint(f[1], 16, 32)
		if err != nil {
			continue
		}
		m[f[0]] = iconEntry{rune(r), f[2]}
	}
	return m
})

// Icon returns the character of an icon of Font Awesome Free by name
// ("heart", "github") and the styles it has: some of Solid, Regular, Brands.
func Icon(name string) (r rune, styles string, ok bool) {
	e, ok := icons()[name]
	return e.r, e.styles, ok
}
