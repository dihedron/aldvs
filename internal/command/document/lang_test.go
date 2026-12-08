package document

import (
	"archive/zip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const noted = "= T\n\nNOTE: hello\n"

// pdfText converts a document to PDF with the labels the options give and
// returns its text; it skips when pdftotext is not installed.
func pdfText(t *testing.T, doc string, mut func(*Convert)) (string, string, error) {
	t.Helper()
	e, _, errb := env(t)
	dir := t.TempDir()
	in := write(t, dir, "d.adoc", doc)
	out := filepath.Join(dir, "d.pdf")
	err := convert(e, func(c *Convert) {
		c.Backend, c.Output = "pdf", out
		if mut != nil {
			mut(c)
		}
	}, in)
	return out, errb.String(), err
}

func textOf(t *testing.T, pdf string) string {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext is not installed")
	}
	b, err := exec.Command("pdftotext", "-enc", "UTF-8", pdf, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLangRefusalsAndWarnings(t *testing.T) {
	// no pack for a language asked for on the command line is an error ...
	if _, _, err := pdfText(t, noted, func(c *Convert) { c.Lang = "xx" }); err == nil || !strings.Contains(err.Error(), "xx") {
		t.Errorf("--lang=xx: %v", err)
	}
	if _, _, err := pdfText(t, noted, func(c *Convert) { c.Lang = "not a tag" }); err == nil {
		t.Error("a bad tag was accepted")
	}
	// ... and only a warning when it is the document's own
	_, stderr, err := pdfText(t, ":lang: xx\n"+noted, nil)
	if err != nil || !strings.Contains(stderr, "no language pack for xx") {
		t.Errorf("document lang xx: %v, %q", err, stderr)
	}
	_, stderr, err = pdfText(t, ":lang: not a tag\n"+noted, nil)
	if err != nil || !strings.Contains(stderr, "not a language tag") {
		t.Errorf("document lang with a bad tag: %v, %q", err, stderr)
	}
	if _, _, err := pdfText(t, noted, func(c *Convert) { c.LangDir = filepath.Join(t.TempDir(), "nope") }); err == nil {
		t.Error("a missing --lang-dir was accepted")
	}
	// a bad file in --lang-dir is reported and left out
	d := t.TempDir()
	write(t, d, "bad.yaml", "lang: it\n")
	_, stderr, err = pdfText(t, noted, func(c *Convert) { c.LangDir = d })
	if err != nil || !strings.Contains(stderr, "bad.yaml") {
		t.Errorf("a bad file in --lang-dir: %v, %q", err, stderr)
	}
}

func TestLangChoosesTheLabels(t *testing.T) {
	d := t.TempDir()
	write(t, d, "it.yaml", "lang: it\nadmonition:\n  note: Annotazione\n")
	for name, c := range map[string]struct {
		doc  string
		mut  func(*Convert)
		want string
	}{
		"english":            {noted, nil, "NOTE"},
		"--lang":             {noted, func(c *Convert) { c.Lang = "it" }, "NOTA"},
		"the document":       {":lang: de\n" + noted, nil, "ANMERKUNG"},
		"--lang wins":        {":lang: de\n" + noted, func(c *Convert) { c.Lang = "it" }, "NOTA"},
		"--lang-dir":         {noted, func(c *Convert) { c.Lang, c.LangDir = "it", d }, "ANNOTAZIONE"},
		"a document label":   {":note-caption: Memo\n" + noted, func(c *Convert) { c.Lang = "it" }, "MEMO"},
		"a language, region": {noted, func(c *Convert) { c.Lang = "pt_BR" }, "NOTA"},
	} {
		out, _, err := pdfText(t, c.doc, c.mut)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := textOf(t, out); !strings.Contains(got, c.want) {
			t.Errorf("%s: no %q in %q", name, c.want, got)
		}
	}
	_ = os.Stdout
}

func zipTheme(t *testing.T, dir, name string, files map[string]string) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for n, b := range files {
		w, _ := zw.Create(n)
		_, _ = w.Write([]byte(b))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestThemeFromDir(t *testing.T) {
	d := t.TempDir()
	zipTheme(t, d, "mine-1.0.0.zip", map[string]string{"theme.yaml": "name: mine\nversion: 1.0.0\npdf:\n  footer:\n    recto: {center: \"{doctitle}\"}\n    verso: {center: \"{doctitle}\"}\n"})
	out, stderr, err := pdfText(t, noted, func(c *Convert) { c.Theme, c.ThemeDir = "mine@1.0.0", d })
	if err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	if got := textOf(t, out); !strings.Contains(got, "T") {
		t.Errorf("text %q", got)
	}
	// a bad zip in the directory is a warning; the theme asked for is still found
	if err := os.WriteFile(filepath.Join(d, "bad-1.0.0.zip"), []byte("no"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err = pdfText(t, noted, func(c *Convert) { c.Theme, c.ThemeDir = "mine", d })
	if err != nil || !strings.Contains(stderr, "bad-1.0.0.zip") {
		t.Errorf("err %v, stderr %q", err, stderr)
	}
}
