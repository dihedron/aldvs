package document

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests of scripts that the fonts embedded in galley cannot draw: Chinese,
// Arabic, and text that mixes directions. They use a language file of
// pkg/locale/testdata/lang and a theme pack with a font that has the script;
// they skip, saying which font is missing, when it is not there.

const (
	cjkFont    = "../../../pkg/locale/testdata/fonts/NotoSansCJKsc-Subset.otf"
	arabicFont = "../../../testdata/fonts/NotoSansArabic-Regular.ttf"
	langFiles  = "../../../pkg/locale/testdata/lang"
)

func fixture(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("the font fixture %s is not there: %v", path, err)
	}
	return b
}

// scriptDir makes a directory with a theme pack "scr" whose text font is the
// font file given, and the language files of the test.
func scriptDir(t *testing.T, fontName string, font []byte, langs ...string) string {
	t.Helper()
	d := t.TempDir()
	zipTheme(t, d, "scr-1.0.0.zip", map[string]string{
		"theme.yaml":        "name: scr\nversion: 1.0.0\nfonts:\n  script-font: {regular: " + fontName + "}\npdf:\n  text: {font: script-font}\n  block:\n    heading: {font: script-font}\n    admonition: {label: {text-transform: none}}\n",
		"fonts/" + fontName: string(font),
	})
	for _, l := range langs {
		b, err := os.ReadFile(filepath.Join(langFiles, l))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, l), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

const cautioned = "= Doc\n:toc:\n\n== One\n\nCAUTION: careful\n"

func glyphWarnings(stderr string) []string {
	var out []string
	for _, l := range strings.Split(stderr, "\n") {
		if strings.Contains(l, "pdf.glyph") {
			out = append(out, l)
		}
	}
	return out
}

func TestChineseLabelsNeedAFontThatHasThem(t *testing.T) {
	font := fixture(t, cjkFont)
	d := scriptDir(t, "cjk.otf", font, "zh-CN.yaml")
	// 2. without the theme: a warning for each label the embedded fonts lack, once, and a PDF anyway
	out, stderr, err := pdfText(t, cautioned, func(c *Convert) { c.Lang, c.LangDir = "zh-CN", d })
	if err != nil {
		t.Fatal(err)
	}
	w := glyphWarnings(stderr)
	if len(w) == 0 || !strings.Contains(stderr, "admonition.caution") || !strings.Contains(stderr, "title.toc") {
		t.Errorf("no glyph warning naming the keys:\n%s", stderr)
	}
	seen := map[string]bool{}
	for _, l := range w {
		if seen[l] {
			t.Errorf("a warning twice: %s", l)
		}
		seen[l] = true
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		t.Error("no PDF")
	}
	// 1. with the theme: no warning, and the words are in the PDF
	out, stderr, err = pdfText(t, cautioned, func(c *Convert) { c.Lang, c.LangDir, c.Theme, c.ThemeDir = "zh-CN", d, "scr", d })
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	if w := glyphWarnings(stderr); len(w) != 0 {
		t.Errorf("warnings with the font of the theme: %v", w)
	}
	got := textOf(t, out)
	for _, want := range []string{"注意", "目录"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}

func TestChineseTextInTheDocumentWithEnglishLabels(t *testing.T) {
	font := fixture(t, cjkFont)
	d := scriptDir(t, "cjk.otf", font)
	out, stderr, err := pdfText(t, "= 中文\n\n中文文档测试，说明。\n\nNOTE: 注意\n", func(c *Convert) { c.Theme, c.ThemeDir = "scr", d })
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	if w := glyphWarnings(stderr); len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}
	got := textOf(t, out)
	for _, want := range []string{"中文文档测试", "Note"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}

func TestArabicLabels(t *testing.T) {
	font := fixture(t, arabicFont)
	d := scriptDir(t, "arabic.ttf", font, "ar.yaml")
	_, stderr, err := pdfText(t, cautioned, func(c *Convert) { c.Lang, c.LangDir = "ar", d })
	if err != nil || len(glyphWarnings(stderr)) == 0 {
		t.Errorf("without the font: %v, %q", err, stderr)
	}
	out, stderr, err := pdfText(t, cautioned, func(c *Convert) { c.Lang, c.LangDir, c.Theme, c.ThemeDir = "ar", d, "scr", d })
	if err != nil {
		t.Fatal(err)
	}
	if w := glyphWarnings(stderr); len(w) != 0 {
		t.Errorf("warnings with the font: %v", w)
	}
	// pdftotext may give the letters in either order; the label is whole
	got := textOf(t, out)
	if !strings.Contains(got, "تنبيه") && !strings.Contains(got, reverse("تنبيه")) {
		t.Errorf("the label of the caution is not in %q", got)
	}
}

func reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func TestBidiLabelKeepsLatinAndNumbers(t *testing.T) {
	font := fixture(t, arabicFont)
	d := scriptDir(t, "arabic.ttf", font)
	// a pack whose note mixes Arabic, a Latin word and a number
	if err := os.WriteFile(filepath.Join(d, "ar.yaml"), []byte("lang: ar\nadmonition:\n  note: ملاحظة (Note) 12\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, stderr, err := pdfText(t, "= Doc\n\nNOTE: hello world\n", func(c *Convert) { c.Lang, c.LangDir, c.Theme, c.ThemeDir = "ar", d, "scr", d })
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	got := textOf(t, out)
	// the Latin word and the number are not reversed, and the English body is as written
	for _, want := range []string{"Note", "12", "hello world"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	// set from the right: the Arabic first, then the Latin word, then the number, so
	// the line reads, from the left, 12 (Note) and the Arabic
	if i, j := strings.Index(got, "12"), strings.Index(got, "Note"); i < 0 || j < 0 || i > j {
		t.Errorf("the number is not at the left of the word: %q", got)
	}
	for _, bad := range []string{"etoN", "21", "dlrow olleh"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q is in %q: the text was reversed", bad, got)
		}
	}
}

func TestChineseAliasFindsTheFile(t *testing.T) {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "zh-CN.yaml"), []byte("lang: zh-CN\naliases: [zh]\nadmonition:\n  note: 笔记\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := pdfText(t, noted, func(c *Convert) { c.Lang, c.LangDir = "zh", d }); err != nil {
		t.Errorf("--lang=zh with an alias: %v", err)
	}
	if err := os.WriteFile(filepath.Join(d, "zh-CN.yaml"), []byte("lang: zh-CN\nadmonition:\n  note: 笔记\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := pdfText(t, noted, func(c *Convert) { c.Lang, c.LangDir = "zh", d }); err == nil {
		t.Error("--lang=zh without an alias was accepted")
	}
}
