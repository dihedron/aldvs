package frontend

import (
	"io"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/typeset/bag"
	"github.com/dihedron/aldvs/pkg/typeset/node"
)

// TestDecorationStartsAtText checks where a decoration carried onto the next
// line begins. The line starts with the indent or the alignment glue, and
// drawing from there underlined the margin up to the first word: a long link
// wrapped in a hanging-indent entry had a line running in from the margin.
func TestDecorationStartsAtText(t *testing.T) {
	fe, err := NewForWriter(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ff := fe.NewFontFamily("test")
	if err := ff.AddMember(
		&FontSource{Location: "../../../testdata/fonts/texgyreheros-regular.otf"},
		FontWeight400, FontStyleNormal,
	); err != nil {
		t.Fatal(err)
	}
	for name, set := range map[string]func(*Text){
		"centred":     func(te *Text) { te.Settings[SettingHAlign] = HAlignCenter },
		"left indent": func(te *Text) { te.Settings[SettingIndentLeft] = bag.MustSP("20pt") },
	} {
		t.Run(name, func(t *testing.T) {
			te := NewText()
			set(te)
			te.Settings[SettingFontFamily] = ff
			te.Settings[SettingSize] = bag.MustSP("10pt")
			te.Settings[SettingTextDecorationLine] = TextDecorationUnderline
			te.Items = append(te.Items, "one two three four five six seven eight nine ten")
			vl, _, err := fe.FormatParagraph(te, bag.MustSP("80pt"))
			if err != nil {
				t.Fatal(err)
			}
			lines := 0
			for e := vl.List; e != nil; e = e.Next() {
				hl, ok := e.(*node.HList)
				if !ok {
					continue
				}
				lines++
				for n := hl.List; n != nil; n = n.Next() {
					if r, ok := n.(*node.Rule); ok && r.Hide && strings.Contains(r.Pre, " S") {
						if _, ok := n.Next().(*node.Glue); ok {
							t.Errorf("line %d: the underline starts at the glue before the text", lines)
						}
					}
				}
			}
			if lines < 3 {
				t.Fatalf("got %d lines, want at least three", lines)
			}
		})
	}
}
