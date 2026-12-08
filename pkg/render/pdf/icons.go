package pdf

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/theme/builtin/default/fonts"
	"github.com/dihedron/galley/pkg/typeset/bag"
	"github.com/dihedron/galley/pkg/typeset/frontend"
)

// The fonts of the icons, by style. The theme may replace their files.
var iconFonts = map[byte]string{
	fonts.Solid:   "default-icon-font",
	fonts.Regular: "default-icon-regular-font",
	fonts.Brands:  "default-icon-brands-font",
}

// iconStyle reads a set as Asciidoctor PDF writes it: fas, far, fab, or the
// long names. It returns 0 for a set it does not know.
func iconStyle(set string) byte {
	switch strings.ToLower(set) {
	case "fas", "fa", "solid":
		return fonts.Solid
	case "far", "regular":
		return fonts.Regular
	case "fab", "brands":
		return fonts.Brands
	}
	return 0
}

// iconScale reads the size of an icon as Font Awesome writes it: 2x to 10x,
// or xs, sm, lg. It returns 1 for 1x and for what it does not know.
func iconScale(size string) float64 {
	switch size {
	case "xs":
		return 0.75
	case "sm":
		return 0.875
	case "lg":
		return 1.25
	}
	if n, ok := strings.CutSuffix(size, "x"); ok {
		if v, err := strconv.Atoi(n); err == nil && v >= 1 && v <= 10 {
			return float64(v)
		}
	}
	return 1
}

// icon sets an icon: the character of Font Awesome, in the font of its
// style, at the size asked for, with the look of its roles. An icon that is
// not found is reported and written as its name in brackets.
func (b *builder) icon(n *ast.Icon) []any {
	r, styles, ok := fonts.Icon(n.Name)
	if !ok {
		b.report(render.SeverityWarning, "pdf.icon", n.Span, "there is no icon %q in Font Awesome Free", n.Name)
		return []any{"[" + n.Name + "]"}
	}
	want := byte(0)
	if set := n.Attributes["set"]; set != "" {
		if want = iconStyle(set); want == 0 {
			b.report(render.SeverityWarning, "pdf.icon", n.Span, "the icon set %q is not known: use fas, far or fab", set)
		}
	} else if set := b.attrs["icon-set"]; set != "" {
		want = iconStyle(set)
	}
	style := want
	if style == 0 || !strings.ContainsRune(styles, rune(style)) {
		if want != 0 && n.Attributes["set"] != "" {
			b.report(render.SeverityWarning, "pdf.icon", n.Span, "the icon %q has no %q set: it has %q", n.Name, n.Attributes["set"], styles)
		}
		style = styles[0]
		if strings.ContainsRune(styles, rune(fonts.Solid)) {
			style = fonts.Solid
		}
	}
	fam := b.fam[iconFonts[style]]
	if fam == nil {
		return []any{"[" + n.Name + "]"}
	}
	set := frontend.TypesettingSettings{
		frontend.SettingFontFamily: fam,
		frontend.SettingSize:       bag.ScaledPoint(float64(b.th.Base.Size.SP) * iconScale(n.Attributes["size"])),
	}
	for k, v := range b.styled(nil, n.Span, nil, n.Attributes) {
		if k != frontend.SettingFontFamily {
			set[k] = v
		}
	}
	return b.span(set, ast.Inlines{&ast.Text{Value: string(r)}})
}

// roleSettings are the settings the theme gives to the words of the roles,
// in order: the later role wins.
func (b *builder) roleSettings(roles []string) frontend.TypesettingSettings {
	out := frontend.TypesettingSettings{}
	var lines frontend.TextDecorationLine
	for _, name := range roles {
		switch name { // the roles every document has, as on a mark
		case "underline":
			lines |= frontend.TextDecorationUnderline
		case "overline":
			lines |= frontend.TextDecorationOverline
		case "line-through":
			lines |= frontend.TextDecorationLineThrough
		}
		ro, ok := b.th.Roles[name]
		if !ok {
			continue
		}
		if ro.Font != "" && b.fam[ro.Font] != nil {
			out[frontend.SettingFontFamily] = b.fam[ro.Font]
		}
		if ro.Color != "" {
			out[frontend.SettingColor] = string(ro.Color)
		}
		if ro.Background != "" {
			out[frontend.SettingBackgroundColor] = string(ro.Background)
		}
		if ro.Bold != nil {
			out[frontend.SettingFontWeight] = map[bool]frontend.FontWeight{true: frontend.FontWeight700, false: frontend.FontWeight400}[*ro.Bold]
		}
		if ro.Italic != nil {
			out[frontend.SettingStyle] = map[bool]frontend.FontStyle{true: frontend.FontStyleItalic, false: frontend.FontStyleNormal}[*ro.Italic]
		}
		if ro.Underline {
			lines |= frontend.TextDecorationUnderline
		}
		if ro.Overline {
			lines |= frontend.TextDecorationOverline
		}
		if ro.LineThrough {
			lines |= frontend.TextDecorationLineThrough
		}
	}
	if lines != 0 {
		out[frontend.SettingTextDecorationLine] = lines
	}
	return out
}

// styled lays the look that the roles and the attributes of a span give over
// its own settings: first the roles (and the attribute role, a list), then
// color, background and font. A value that is not good is reported and left
// out.
func (b *builder) styled(set frontend.TypesettingSettings, sp ast.Span, roles []string, attrs map[string]string) frontend.TypesettingSettings {
	if set == nil {
		set = frontend.TypesettingSettings{}
	}
	roles = append(slices.Clone(roles), strings.Fields(strings.ReplaceAll(attrs["role"], ",", " "))...)
	maps.Copy(set, b.roleSettings(roles))
	get := func(key string) string {
		if v := attrs[key]; v != "" {
			return v
		}
		if key == "color" {
			return attrs["colour"]
		}
		return ""
	}
	for _, c := range []struct {
		key     string
		setting frontend.SettingType
	}{{"color", frontend.SettingColor}, {"background", frontend.SettingBackgroundColor}} {
		v := get(c.key)
		if v == "" {
			continue
		}
		if hex, ok := b.th.Resolved.Colours[v]; ok {
			v = hex
		}
		var col Color
		if err := col.UnmarshalYAML(&yaml.Node{Kind: yaml.ScalarNode, Value: v}); err != nil {
			b.report(render.SeverityWarning, "pdf.override", sp, "the attribute %s=%q is ignored: it is not a colour: write \"#rrggbb\" or the name of a colour of the theme", c.key, v)
			continue
		}
		set[c.setting] = string(col)
	}
	if v := attrs["font"]; v != "" {
		if fam := b.fam[v]; fam != nil {
			set[frontend.SettingFontFamily] = fam
		} else {
			b.report(render.SeverityWarning, "pdf.override", sp, "the attribute font=%q is ignored: it is not a font of the theme", v)
		}
	}
	return set
}
