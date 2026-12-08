package pdf

import (
	"maps"
	"reflect"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/dihedron/galley/pkg/asciidoc/ast"
	"github.com/dihedron/galley/pkg/render"
	"github.com/dihedron/galley/pkg/typeset/frontend"
)

var unmarshaler = reflect.TypeOf((*yaml.Unmarshaler)(nil)).Elem()

// reservedAttrs are attributes a block already has a meaning for: they never
// override the theme.
var reservedAttrs = map[string]bool{
	"width": true, "align": true, "float": true, "stripes": true, "highlight": true, "lang": true,
}

// section is a part of the theme a block may override, and the prefix its
// attributes carry (caption-align is the key align of the caption).
type section struct {
	prefix string
	ptr    any // a pointer to a struct of the theme
}

// attrKeys lists the keys of a struct of the theme a block may override: its
// fields that are not themselves sections.
func attrKeys(t reflect.Type, into map[string]bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")
		switch {
		case opts == "inline":
			attrKeys(f.Type, into)
		case tag == "-" || !f.IsExported() || tag == "":
		case f.Type.Kind() == reflect.Struct && !reflect.PointerTo(f.Type).Implements(unmarshaler), f.Type.Kind() == reflect.Map, f.Type.Kind() == reflect.Slice:
		default:
			into[tag] = true
		}
	}
}

// sections are the parts of th that the attributes of a block override, the
// most specific first.
func sections(th *Theme, blk ast.Block) []section {
	var s []section
	switch blk := blk.(type) {
	case *ast.Section:
		return []section{{"", &th.Heading}}
	case *ast.Table:
		s = append(s, section{"", &th.Table}, section{"caption-", &th.Caption})
	case *ast.Macro:
		if blk.Name == "image" {
			s = append(s, section{"", &th.Image}, section{"caption-", &th.Caption})
		}
	case *ast.BlockNode:
		switch blk.Name {
		case "listing", "literal", "pass", "stem":
			s = append(s, section{"", &th.Code})
		case "admonition":
			s = append(s, section{"", &th.Admonition})
		case "sidebar":
			s = append(s, section{"", &th.Sidebar}, section{"", &th.Block})
		case "example":
			s = append(s, section{"", &th.Example}, section{"", &th.Block})
		case "quote", "verse":
			s = append(s, section{"", &th.Quote}, section{"", &th.Block})
		}
	}
	return append(s, section{"", &th.Base})
}

// blockAttrs are the roles and the attributes of a block.
func blockAttrs(blk ast.Block) (roles []string, attrs map[string]string) {
	var m *ast.BlockMeta
	switch blk := blk.(type) {
	case *ast.Paragraph:
		m = &blk.BlockMeta
	case *ast.BlockNode:
		m = &blk.BlockMeta
	case *ast.List:
		m = &blk.BlockMeta
	case *ast.Table:
		m = &blk.BlockMeta
	case *ast.Macro:
		m = &blk.BlockMeta
	case *ast.Section:
		m = &blk.BlockMeta
	default:
		return nil, nil
	}
	return m.Roles, m.Attributes
}

// roleFlags are the settings of the roles that a theme override cannot carry:
// bold, italic and the lines. They are laid over the text of the block.
func (b *builder) roleFlags(roles []string) frontend.TypesettingSettings {
	var out frontend.TypesettingSettings
	for k, v := range b.roleSettings(roles) {
		switch k {
		case frontend.SettingFontWeight, frontend.SettingStyle, frontend.SettingTextDecorationLine:
			if out == nil {
				out = frontend.TypesettingSettings{}
			}
			out[k] = v
		}
	}
	return out
}

// clonePointers gives a struct its own copy of what its pointer fields point
// to, so that decoding over it leaves the theme it was copied from alone.
func clonePointers(v reflect.Value) {
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		switch {
		case f.Kind() == reflect.Pointer && !f.IsNil():
			c := reflect.New(f.Type().Elem())
			c.Elem().Set(f.Elem())
			f.Set(c)
		case f.Kind() == reflect.Struct && f.CanSet():
			clonePointers(f)
		}
	}
}

// override sets the theme for one block: a copy of the theme with the values
// of the roles of the block, then of its attributes, laid over it. It returns
// the function that puts the theme back, or nil when the block overrides
// nothing. A value that is not good is reported and the theme's is kept.
//
// The attributes are the keys of the element below the block, with colour or
// color: border-colour, header-background, caption-align, font. A role gives
// font, colour and background, as if the block had them.
func (b *builder) override(blk ast.Block) func() {
	if _, heading := blk.(*ast.Section); heading {
		return nil // the heading of a section has its own call, see overrideHeading
	}
	return b.overrideFor(blk)
}

// overrideHeading is override for the title of a section: only its font and
// colour. The text of the section is not changed, and the sections and blocks
// in it keep the theme.
func (b *builder) overrideHeading(blk *ast.Section) func() { return b.overrideFor(blk) }

func (b *builder) overrideFor(blk ast.Block) func() {
	roles, attrs := blockAttrs(blk)
	want := map[string]string{}
	for _, r := range roles {
		ro, ok := b.th.Roles[r]
		if !ok {
			continue
		}
		if ro.Font != "" {
			want["font"] = ro.Font
		}
		if ro.Color != "" {
			want["color"] = string(ro.Color)
		}
		if ro.Background != "" {
			want["background"] = string(ro.Background)
		}
	}
	for k, v := range attrs {
		if !reservedAttrs[k] {
			want[strings.ReplaceAll(k, "colour", "color")] = v
		}
	}
	var flags frontend.TypesettingSettings
	if _, heading := blk.(*ast.Section); !heading {
		flags = b.roleFlags(roles)
	}
	if len(want) == 0 && len(flags) == 0 {
		return nil
	}
	th := *b.th
	secs := sections(&th, blk)
	keys := make([]map[string]bool, len(secs))
	for i, s := range secs {
		keys[i] = map[string]bool{}
		attrKeys(reflect.TypeOf(s.ptr).Elem(), keys[i])
	}
	names := make([]string, 0, len(want))
	for k := range want {
		names = append(names, k)
	}
	sort.Strings(names)
	span := ast.Span{}
	if p, ok := blk.(interface{ Pos() ast.Span }); ok {
		span = p.Pos()
	}
	applied := false
	for _, attr := range names {
		for i, s := range secs {
			key, ok := strings.CutPrefix(attr, s.prefix)
			if !ok || !keys[i][key] {
				continue
			}
			v := reflect.ValueOf(s.ptr).Elem()
			clonePointers(v)
			node := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
				{Kind: yaml.ScalarNode, Value: key}, {Kind: yaml.ScalarNode, Value: want[attr]},
			}}
			err := name(node, b.th.Resolved)
			if err == nil {
				err = node.Decode(s.ptr)
			}
			if err != nil {
				b.report(render.SeverityWarning, "pdf.override", span, "the attribute %s=%q of the block is ignored: %v", attr, want[attr], err)
			} else {
				applied = true
			}
			break
		}
	}
	if !applied && len(flags) == 0 {
		return nil
	}
	old, oldFlags := b.th, b.flags
	b.th = &th
	if len(flags) > 0 {
		b.flags = maps.Clone(b.flags)
		if b.flags == nil {
			b.flags = flags
		}
		maps.Copy(b.flags, flags)
	}
	return func() { b.th, b.flags = old, oldFlags }
}
