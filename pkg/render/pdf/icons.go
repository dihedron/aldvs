package pdf

import (
	"strconv"
	"strings"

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
	for k, v := range b.roleSettings(strings.Fields(strings.ReplaceAll(n.Attributes["role"], ",", " "))) {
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
