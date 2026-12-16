// Package mermaid renders Mermaid diagrams to a drawing and to SVG, with the
// layout and look of mermaid.js 12.2.0 as mermaid.live shows them. See
// DESIGN.md.
package mermaid

import (
	"cmp"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/dihedron/aldvs/internal/mermaid/config"
	"github.com/dihedron/aldvs/internal/mermaid/diagram"
	"github.com/dihedron/aldvs/internal/mermaid/scene"
	"github.com/dihedron/aldvs/internal/mermaid/text"
	"github.com/dihedron/aldvs/internal/mermaid/theme"
)

// Options are a render's settings.
type Options struct {
	// Fonts measure and name the text. Required: no font is built in.
	Fonts *text.Fonts
	// Config is what mermaid.initialize would get (theme, themeVariables,
	// flowchart: {...}, ...); a diagram's own front matter and directives
	// override it.
	Config map[string]any
	// ID seeds the diagrams that draw with randomness (mermaid uses the SVG
	// element's id); "mermaid-svg" when empty.
	ID string
}

// Render draws a diagram.
func Render(src string, opts Options) (*scene.Scene, error) {
	if opts.Fonts == nil {
		return nil, fmt.Errorf("mermaid: no fonts")
	}
	// The host's settings, less the document's: mermaid.js refuses a longer
	// text, and drops what the document sets of the keys listed in "secure".
	host := config.Defaults().With(opts.Config)
	if max := host.Num("maxTextSize", 50000); float64(utf8.RuneCountInString(src)) > max {
		return nil, fmt.Errorf("mermaid: Maximum text size in diagram exceeded (%d characters, the limit is %g)", utf8.RuneCountInString(src), max)
	}
	doc, err := config.Preprocess(src)
	if err != nil {
		return nil, err
	}
	if secure, ok := host.Get("secure").([]any); ok {
		for _, k := range secure {
			if k, ok := k.(string); ok {
				delete(doc.Overrides, k)
			}
		}
	}
	t, err := diagram.Detect(doc.Code)
	if err != nil {
		return nil, err
	}
	// A directive's "config" is the diagram type's section.
	if c, ok := doc.Overrides["config"].(map[string]any); ok {
		delete(doc.Overrides, "config")
		doc.Overrides[t.Section] = c
	}
	themeName, look, layout := config.Appearance(t.Section, doc.Overrides, opts.Config)
	cfg := config.Defaults().With(opts.Config).With(doc.Overrides)
	overrides := map[string]any{}
	for _, m := range []map[string]any{opts.Config, doc.Overrides} {
		if tv, ok := m["themeVariables"].(map[string]any); ok {
			for k, v := range tv {
				// mermaid's config merge drops nulls before the theme sees them.
				if v != nil {
					overrides[k] = v
				}
			}
		}
		if dm, ok := m["darkMode"]; ok {
			overrides["darkMode"] = dm
		}
	}
	vars, err := theme.Get(themeName, overrides)
	if err != nil {
		return nil, err
	}
	return t.Render(doc.Code, &diagram.Context{
		Config: cfg,
		Theme:  themeVars{vars},
		Fonts:  opts.Fonts,
		Title:  doc.Title,
		Look:   look,
		Layout: layout,
		ID:     cmp.Or(opts.ID, "mermaid-svg"),
	})
}

// themeVars looks a theme's variables up by mermaid's names; nested ones as
// "radar.axisColor".
type themeVars struct{ v *theme.Variables }

func (t themeVars) Get(name string) string { return t.v.Str(strings.Split(name, ".")...) }
