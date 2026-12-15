package lang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/cli/clitest"
	"github.com/dihedron/aldvs/pkg/locale"
)

func dir(t *testing.T, files map[string]string) string {
	t.Helper()
	d := t.TempDir()
	for n, b := range files {
		if err := os.WriteFile(filepath.Join(d, n), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func TestListShowsEmbeddedAndDirectoryPacks(t *testing.T) {
	env, out, _ := clitest.New()
	d := dir(t, map[string]string{
		"xx.yaml": "lang: xx\nname: Xish\nadmonition:\n  note: Xnote\n",
		"it.yaml": "lang: it\nadmonition:\n  note: Annotazione\n",
	})
	c := List{LangDirOption: cli.LangDirOption{LangDir: d}}
	c.SetEnv(env)
	if err := c.Execute(nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"de\t", "pt-BR\t", "xx\tXish\tdirectory", "it\t", "directory, built-in"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "zh") || strings.Contains(got, "ar\t") {
		t.Errorf("a language the fonts cannot draw is listed:\n%s", got)
	}
}

func TestListRefusesAMissingDirectory(t *testing.T) {
	env, _, _ := clitest.New()
	c := List{LangDirOption: cli.LangDirOption{LangDir: filepath.Join(t.TempDir(), "nope")}}
	c.SetEnv(env)
	if err := c.Execute(nil); err == nil {
		t.Error("a missing directory was accepted")
	}
}

func TestDumpShowsEachLabelAndWhereItCameFrom(t *testing.T) {
	env, out, _ := clitest.New()
	d := dir(t, map[string]string{"it.yaml": "lang: it\nadmonition:\n  note: Annotazione\n"})
	c := Dump{LangDirOption: cli.LangDirOption{LangDir: d}}
	c.Args.Lang = "it"
	c.SetEnv(env)
	if err := c.Execute(nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{"admonition.note: Annotazione  # it", "admonition.warning: Avvertenza  # it", "title.toc: Indice  # it"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if want := len(locale.Keys()); strings.Count(got, "\n") != want {
		t.Errorf("%d lines, want %d", strings.Count(got, "\n"), want)
	}
}

func TestDumpFallsBackAndRefuses(t *testing.T) {
	env, out, _ := clitest.New()
	c := Dump{}
	c.Args.Lang = "pt-PT"
	c.SetEnv(env)
	if err := c.Execute(nil); err != nil || !strings.Contains(out.String(), "# pt\n") {
		t.Errorf("pt-PT falls back to pt: %v\n%s", err, out.String())
	}
	for _, bad := range []string{"xx", "not a tag"} {
		c := Dump{}
		c.Args.Lang = bad
		c.SetEnv(env)
		if err := c.Execute(nil); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestCheck(t *testing.T) {
	env, out, errb := clitest.New()
	d := dir(t, map[string]string{
		"good.yaml": "", "it.yaml": "lang: it\nadmonition:\n  note: Nota\n",
		"de.yaml": "lang: de\nadmonition:\n  danger: x\n", "fr.yaml": "lang: fr\nadmonition:\n  note: \"\"\n",
	})
	c := Check{}
	c.Args.Files = []string{filepath.Join(d, "it.yaml")}
	c.SetEnv(env)
	if err := c.Execute(nil); err != nil {
		t.Fatalf("a good file: %v", err)
	}
	if !strings.Contains(out.String(), "it.yaml: ok") || !strings.Contains(errb.String(), "warning") || !strings.Contains(errb.String(), "title.toc is missing") {
		t.Errorf("stdout %q, stderr %q: ok, and a warning for each missing key", out.String(), errb.String())
	}
	env2, out2, errb2 := clitest.New()
	c2 := Check{}
	c2.Args.Files = []string{filepath.Join(d, "de.yaml"), filepath.Join(d, "fr.yaml"), filepath.Join(d, "it.yaml"), filepath.Join(d, "none.yaml")}
	c2.SetEnv(env2)
	err := c2.Execute(nil)
	if err == nil || !strings.Contains(err.Error(), "3 of 4") {
		t.Errorf("err = %v, want 3 of 4 files failed", err)
	}
	for _, want := range []string{"de.yaml:3: error: admonition.danger is not a label", "fr.yaml:3: error: admonition.note is empty", "none.yaml"} {
		if !strings.Contains(errb2.String(), want) {
			t.Errorf("no %q in\n%s", want, errb2.String())
		}
	}
	if !strings.Contains(out2.String(), "it.yaml: ok") {
		t.Errorf("the good file is not reported: %q", out2.String())
	}
}

// The language files of pkg/locale/testdata/lang are for scripts the embedded
// fonts lack: they pass the checker, and damaged copies do not.
func TestCheckTheFilesOfTheTests(t *testing.T) {
	const langDir = "../../../pkg/locale/testdata/lang"
	for _, f := range []string{"zh-CN.yaml", "ar.yaml"} {
		b, err := os.ReadFile(filepath.Join(langDir, f))
		if err != nil {
			t.Skip(err)
		}
		env, out, errb := clitest.New()
		c := Check{}
		c.Args.Files = []string{filepath.Join(langDir, f)}
		c.SetEnv(env)
		if err := c.Execute(nil); err != nil || !strings.Contains(out.String(), f+": ok") {
			t.Errorf("%s: %v\n%s", f, err, errb.String())
		}
		// damaged copies: a key that is not a label, an empty value, a name that is not the tag
		text := string(b)
		for name, bad := range map[string]string{
			"unknown key": strings.Replace(text, "admonition:", "admonition:\n  danger: x", 1),
			"empty value": strings.Replace(text, "  note: ", "  note: \"\"\n  tip2: ", 1),
			"wrong tag":   strings.Replace(text, "lang: ", "lang: xx", 1),
		} {
			d := dir(t, map[string]string{f: bad})
			env, _, errb := clitest.New()
			c := Check{}
			c.Args.Files = []string{filepath.Join(d, f)}
			c.SetEnv(env)
			if err := c.Execute(nil); err == nil {
				t.Errorf("%s, %s: accepted\n%s", f, name, errb.String())
			}
		}
	}
}
