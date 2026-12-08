package locale

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/dihedron/galley/pkg/text/textshape/ot"
	"github.com/dihedron/galley/pkg/theme/builtin/default/fonts"
)

// the languages that ship: those of Asciidoctor that the embedded fonts draw
var shipped = []string{
	"be", "bg", "ca", "cs", "da", "de", "en", "es", "fi", "fr", "hu", "id", "it",
	"nb", "nl", "nn", "pl", "pt", "pt-BR", "ro", "ru", "sl", "sr", "sr-Latn", "sv", "sw", "tr", "uk", "vi",
}

// left out because the embedded fonts have no glyphs for them
var notShipped = []string{"ar", "fa", "ja", "ko", "th", "zh", "zh-CN", "zh-TW", "zh_CN"}

func TestBuiltinPacks(t *testing.T) {
	c, errs := NewCatalog(nil)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	got := c.Tags()
	slices.Sort(got)
	want := slices.Clone(shipped)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("embedded packs:\n got %v\nwant %v", got, want)
	}
	for _, tag := range notShipped {
		if _, err := c.Labels(tag); err == nil {
			t.Errorf("%s is embedded, and the fonts cannot draw it", tag)
		}
	}
	en, _ := c.Labels("en")
	for _, k := range Keys() {
		if en.Source(k.Key) != "en" || en.Get(k.Key) != k.English {
			t.Errorf("English lacks %s", k.Key)
		}
	}
}

func TestBuiltinPacksAreValid(t *testing.T) {
	for _, tag := range shipped {
		b, err := builtinFS.ReadFile("builtin/" + tag + ".yaml")
		if err != nil {
			t.Errorf("%s: %v", tag, err)
			continue
		}
		p, ps := Parse(b, tag+".yaml")
		if p == nil {
			t.Errorf("%s: %s", tag, problems(ps))
			continue
		}
		for _, pr := range ps {
			if pr.Severity == Error {
				t.Errorf("%s: %v", tag, pr)
			}
		}
		if p.Source == "" {
			t.Errorf("%s: no source: say who wrote the translation", tag)
		}
	}
}

func TestItalianDiffersFromAsciidoctorInTheWarningAndTheCaution(t *testing.T) {
	c, _ := NewCatalog(nil)
	l, _ := c.Labels("it")
	if l.Get("admonition.warning") == l.Get("admonition.caution") {
		t.Error("warning and caution look alike in Italian")
	}
	if l.Get("admonition.warning") != "Avvertenza" || l.Get("admonition.caution") != "Cautela" {
		t.Errorf("caution %q, warning %q", l.Get("admonition.caution"), l.Get("admonition.warning"))
	}
}

// The promise of "The packs that ship": every label of every embedded pack
// has a glyph in the fonts the text and the headings are set in.
func TestEveryEmbeddedLabelHasGlyphs(t *testing.T) {
	var faces []*ot.Font
	for _, name := range []string{"NotoSerif-Regular.ttf", "NotoSans-Regular.ttf", "NotoSans-Bold.ttf", "NotoSerif-Bold.ttf"} {
		b, err := fs.ReadFile(fonts.FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := ot.ParseFont(b, 0)
		if err != nil {
			t.Fatal(err)
		}
		faces = append(faces, f)
	}
	c, _ := NewCatalog(nil)
	for _, tag := range c.Tags() {
		l, _ := c.Labels(tag)
		for key, text := range l.All() {
			for _, r := range text {
				if r == ' ' || r == '.' {
					continue
				}
				for i, f := range faces {
					if !f.HasGlyph(ot.Codepoint(r)) {
						t.Errorf("%s %s = %q: %q (U+%04X) has no glyph in font %d", tag, key, text, r, r, i)
						break
					}
				}
			}
		}
	}
}
