package document

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/internal/cli"
	"github.com/dihedron/aldvs/internal/cli/ui"
	"github.com/dihedron/aldvs/internal/renderers"
	"github.com/dihedron/aldvs/pkg/metadata"
	"github.com/dihedron/aldvs/pkg/render"
)

const sample = "= Title\n:who: me\n\n== One\n\nfirst\nline\n\n== Two\n\nsecond\n"
const sampleText = "Title\n\n# One\n\nfirst\nline\n\n# Two\n\nsecond\n"

func env(t *testing.T) (*cli.Env, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	reg, err := renderers.New()
	if err != nil {
		t.Fatal(err)
	}
	out, errb := &bytes.Buffer{}, &bytes.Buffer{}
	return &cli.Env{Registry: reg, Stdin: strings.NewReader(""), Stdout: out, Stderr: errb}, out, errb
}

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func compile(e *cli.Env, mut func(*Compile), files ...string) error {
	c := Compile{Format: "text", Reading: Reading{Safe: "safe"}}
	c.Args.Files = files
	if mut != nil {
		mut(&c)
	}
	c.SetEnv(e)
	return c.Execute(nil)
}

func TestConvertBesideTheInput(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", sample)
	e, out, _ := env(t)
	if err := compile(e, nil, in); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(dir, "doc.txt")); got != sampleText {
		t.Errorf("output = %q", got)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q", out.String())
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Errorf("files left: %v", entries)
	}
}

func TestConvertToAFileAndADirectory(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", sample)
	e, _, _ := env(t)
	target := filepath.Join(dir, "out", "x.txt")
	if err := os.Mkdir(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := compile(e, func(c *Compile) { c.Output = target }, in); err != nil {
		t.Fatal(err)
	}
	if got := read(t, target); got != sampleText {
		t.Errorf("-o: %q", got)
	}
	d := filepath.Join(dir, "newdir")
	if err := compile(e, func(c *Compile) { c.Dir = d }, in); err != nil {
		t.Fatal(err)
	}
	if got := read(t, filepath.Join(d, "doc.txt")); got != sampleText {
		t.Errorf("-D: %q", got)
	}
}

func TestConvertStandardInputAndOutput(t *testing.T) {
	e, out, _ := env(t)
	e.Stdin = strings.NewReader(sample)
	if err := compile(e, nil, "-"); err != nil {
		t.Fatal(err)
	}
	if out.String() != sampleText {
		t.Errorf("stdout = %q", out.String())
	}
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", sample)
	e, out, _ = env(t)
	if err := compile(e, func(c *Compile) { c.Output = "-" }, in); err != nil {
		t.Fatal(err)
	}
	if out.String() != sampleText {
		t.Errorf("-o -: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "doc.txt")); err == nil {
		t.Error("-o - wrote a file")
	}
}

func TestConvertAttributesAndIncludes(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "part.adoc", "included text")
	in := write(t, dir, "doc.adoc", "ifdef::on[]\nyes\nendif::[]\n\nifndef::off[]\nnot off\nendif::[]\n\ninclude::part.adoc[]\n")
	e, out, _ := env(t)
	if err := compile(e, func(c *Compile) { c.Output = "-"; c.Attributes = []string{"on", "off!", "x=1"} }, in); err != nil {
		t.Fatal(err)
	}
	if out.String() != "yes\n\nnot off\n\nincluded text\n" {
		t.Errorf("stdout = %q", out.String())
	}
	e, out, errb := env(t)
	if err := compile(e, func(c *Compile) { c.Output = "-"; c.Safe = "secure" }, in); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.String(), "not off\n\npart.adoc\n") || strings.Contains(errb.String(), "warning") {
		t.Errorf("secure: %q %q", out.String(), errb.String())
	}
}

func TestConvertReportsDiagnosticsOnStandardError(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", "endif::[]\n\ntext")
	e, out, errb := env(t)
	if err := compile(e, func(c *Compile) { c.Output = "-" }, in); err != nil {
		t.Fatal(err)
	}
	if out.String() != "text\n" || !strings.Contains(errb.String(), "doc.adoc:1:1: cond.unmatched") {
		t.Errorf("stdout %q stderr %q", out.String(), errb.String())
	}
}

func TestConvertRefusals(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", sample)
	e, _, _ := env(t)
	for name, tc := range map[string]struct {
		mut   func(*Compile)
		files []string
		want  string
	}{
		"no files":       {nil, nil, "no input"},
		"unknown format": {func(c *Compile) { c.Format = "nope" }, []string{in}, "unknown output format"},
		"bad safe mode":  {func(c *Compile) { c.Safe = "x" }, []string{in}, "safe mode"},
		"bad attribute":  {func(c *Compile) { c.Attributes = []string{"=1"} }, []string{in}, "attribute"},
		"bad option":     {func(c *Compile) { c.Options = []string{"pdfa"} }, []string{in}, "name=value"},
		"o and D":        {func(c *Compile) { c.Output = "a"; c.Dir = "b" }, []string{in}, "not both"},
		"o with two":     {func(c *Compile) { c.Output = "a" }, []string{in, in}, "one input"},
		"missing input":  {nil, []string{filepath.Join(dir, "none.adoc")}, "none.adoc"},
		"missing dest":   {func(c *Compile) { c.Output = filepath.Join(dir, "no", "such", "x.txt") }, []string{in}, "destination"},
		"missing theme":  {func(c *Compile) { c.Theme, c.ThemeDir = "nope", dir }, []string{in}, "nope"},
		"bad theme name": {func(c *Compile) { c.Theme = "../t.yaml" }, []string{in}, "not a theme"},
		"bad lang dir":   {func(c *Compile) { c.LangDir = filepath.Join(dir, "none") }, []string{in}, "lang-dir"},
	} {
		t.Run(name, func(t *testing.T) {
			err := compile(e, tc.mut, tc.files...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestConvertSeveralFilesKeepsGoingAndFails(t *testing.T) {
	dir := t.TempDir()
	a := write(t, dir, "a.adoc", "A")
	b := write(t, dir, "b.adoc", "B")
	e, _, errb := env(t)
	err := compile(e, nil, a, filepath.Join(dir, "missing.adoc"), b)
	if err == nil || !strings.Contains(err.Error(), "1 of 3") {
		t.Errorf("err = %v", err)
	}
	if read(t, filepath.Join(dir, "a.txt")) != "A\n" || read(t, filepath.Join(dir, "b.txt")) != "B\n" {
		t.Error("the good files were not converted")
	}
	if !strings.Contains(errb.String(), "missing.adoc") {
		t.Errorf("stderr = %q", errb.String())
	}
}

func TestParsePrintsTheTree(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", sample)
	e, out, _ := env(t)
	p := Parse{Representation: "ast"}
	p.Args.File = in
	p.SetEnv(e)
	if err := p.Execute(nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"type": "document"`, `"type": "section"`, `"value": "first\nline"`, `"who": "me"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %s:\n%s", want, out.String())
		}
	}
	p.Representation = "xml"
	if err := p.Execute(nil); err == nil {
		t.Error("an unknown tree format must fail")
	}
}

func TestWithoutEnvironment(t *testing.T) {
	if err := (&Compile{}).Execute(nil); err == nil {
		t.Error("Compile without environment")
	}
	if err := (&Parse{}).Execute(nil); err == nil {
		t.Error("Parse without environment")
	}
}

func TestConvertResolvesXrefs(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", "== Target\n\nsee <<_target>> and <<missing>>")
	e, out, errb := env(t)
	if err := compile(e, func(c *Compile) { c.Output = "-" }, in); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "see Target and [missing]") || !strings.Contains(errb.String(), "xref.unresolved") {
		t.Errorf("stdout %q stderr %q", out.String(), errb.String())
	}
}

func TestParseASG(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", "text *b* footnote:[n]")
	e, out, errb := env(t)
	p := &Parse{Representation: "asg"}
	p.Args.File = in
	p.SetEnv(e)
	if err := p.Execute(nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"name": "document"`) || !strings.Contains(out.String(), `"variant": "strong"`) || !strings.Contains(errb.String(), "asg.omitted") {
		t.Errorf("stdout %q stderr %q", out.String(), errb.String())
	}
	p = &Parse{Representation: "other"}
	p.Args.File = in
	p.SetEnv(e)
	if err := p.Execute(nil); err == nil {
		t.Error("an unknown tree format must fail")
	}
}

// tinyPNG is a 1 by 1 PNG.
const tinyPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x02\x00\x00\x00\x90wS\xde\x00\x00\x00\x0cIDATx\x9cc\xf8\xcf\xc0\x00\x00\x03\x01\x01\x00\xc9\xfe\x92\xef\x00\x00\x00\x00IEND\xaeB`\x82"

func TestConvertReadsImagesFromTheSourceDirectoryUnlessSecure(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "pic.png", tinyPNG)
	in := write(t, dir, "doc.adoc", "image::pic.png[Pic]\n")
	for safe, wantWarning := range map[string]bool{"safe": false, "secure": true} {
		e, _, errb := env(t)
		if err := compile(e, func(c *Compile) { c.Format, c.Safe = "pdf", safe }, in); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(errb.String(), "pdf.image"); got != wantWarning {
			t.Errorf("safe mode %s: image warning = %v, want %v (%s)", safe, got, wantWarning, errb.String())
		}
	}
}

func TestConvertPassesOptionsToTheRenderer(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "doc.adoc", sample)
	e, _, _ := env(t)
	out := filepath.Join(dir, "x.pdf")
	if err := compile(e, func(c *Compile) {
		c.Format, c.Output, c.Options = "pdf", out, []string{"pdfa=3b", "compress=false"}
	}, in); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, out), "pdfaid:part") {
		t.Error("the option pdfa did not reach the renderer")
	}
	err := compile(e, func(c *Compile) { c.Format, c.Output, c.Options = "pdf", out, []string{"pdfa=9"} }, in)
	if err == nil || !strings.Contains(err.Error(), "pdfa") {
		t.Errorf("err = %v", err)
	}
}

const extended = "= T\n:aldvs-min-version: 0.4.0\n\ntext\n\nindex::[]\n"

func TestStrictRefusesExtensionsOfAnAdocFileOnly(t *testing.T) {
	dir := t.TempDir()
	adoc, adox := write(t, dir, "a.adoc", extended), write(t, dir, "b.adox", extended)
	e, _, errb := env(t)
	if err := compile(e, nil, adoc); err != nil || strings.Contains(errb.String(), "warning") {
		t.Errorf("an .adoc may use extensions: %v %q", err, errb)
	}
	err := compile(e, func(c *Compile) { c.Strict = true }, adoc)
	if err == nil || !strings.Contains(err.Error(), "extension.forbidden") || !strings.Contains(err.Error(), "line 6") {
		t.Errorf("--strict refuses it at its line: %v", err)
	}
	e, _, errb = env(t)
	if err := compile(e, func(c *Compile) { c.Strict = true }, adox); err != nil {
		t.Errorf("--strict does not apply to .adox: %v", err)
	}
	if !strings.Contains(errb.String(), "--strict is ignored for b.adox") {
		t.Errorf("no warning: %q", errb)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err != nil {
		t.Errorf("the .adox file is converted: %v", err)
	}
}

func TestStrictAppliesToStandardInput(t *testing.T) {
	e, _, _ := env(t)
	e.Stdin = strings.NewReader(extended)
	if err := compile(e, func(c *Compile) { c.Strict = true }, "-"); err == nil {
		t.Error("standard input is a .adoc: --strict refuses its extensions")
	}
	e.Stdin = strings.NewReader(extended)
	if err := compile(e, nil, "-"); err != nil {
		t.Errorf("without --strict it converts: %v", err)
	}
}

func TestAssumedVersionDecidesTheMinimum(t *testing.T) {
	dir := t.TempDir()
	in := write(t, dir, "a.adoc", extended)
	e, _, _ := env(t)
	if err := compile(e, func(c *Compile) { c.AssumeVersion = "0.3.0" }, in); err == nil || !strings.Contains(err.Error(), "version.too-old") {
		t.Errorf("an older assumed version is refused: %v", err)
	}
	if err := compile(e, func(c *Compile) { c.AssumeVersion = "0.4.2" }, in); err != nil {
		t.Errorf("a later one is read: %v", err)
	}
	t.Setenv("ALDVS_ASSUME_VERSION", "0.3.0")
	if err := compile(e, nil, in); err == nil {
		t.Error("the variable is the same setting as the option")
	}
	if err := compile(e, func(c *Compile) { c.AssumeVersion = "0.4.2" }, in); err != nil {
		t.Errorf("the option wins over the variable: %v", err)
	}
	if err := compile(e, func(c *Compile) { c.AssumeVersion = "zz" }, in); err == nil {
		t.Error("a bad version is accepted")
	}
}

func TestReleaseBuildCannotAssumeAVersion(t *testing.T) {
	old := metadata.Version
	t.Cleanup(func() { metadata.Version = old })
	metadata.Version = "0.3.0"
	in := write(t, t.TempDir(), "a.adoc", extended)
	e, _, errb := env(t)
	if err := compile(e, func(c *Compile) { c.AssumeVersion = "9.0.0" }, in); err == nil || !strings.Contains(err.Error(), "not available in a release build") {
		t.Errorf("the option is refused: %v", err)
	}
	t.Setenv("ALDVS_ASSUME_VERSION", "9.0.0")
	err := compile(e, nil, in)
	if err == nil || !strings.Contains(err.Error(), "version.too-old") {
		t.Errorf("the variable is ignored, and the real version decides: %v", err)
	}
	if !strings.Contains(errb.String(), "ALDVS_ASSUME_VERSION is ignored in a release build") {
		t.Errorf("no warning: %q", errb)
	}
}

func TestProgressOptionIsChecked(t *testing.T) {
	e, _, _ := env(t)
	in := write(t, t.TempDir(), "a.adoc", sample)
	if err := compile(e, func(c *Compile) { c.Progress = "sometimes" }, in); err == nil {
		t.Error("a wrong --progress is accepted")
	}
	if err := compile(e, func(c *Compile) { c.Progress = "never"; c.Quiet = true }, in); err != nil {
		t.Error(err)
	}
}

func TestWatcherShowsADiagnosticOnce(t *testing.T) {
	var b bytes.Buffer
	w := &watcher{UI: ui.New(&b, ui.Options{Progress: "never"}), file: "a.adoc", seen: map[string]bool{}}
	d := render.Diagnostic{Severity: render.SeverityWarning, Code: "pdf.math", Message: "bad"}
	w.Diagnostic(d)
	w.Diagnostic(d)
	if n := strings.Count(b.String(), "pdf.math"); n != 1 {
		t.Errorf("shown %d times:\n%s", n, b.String())
	}
}

// B-44: --allow-parents N lets includes and images climb N levels, no more.
func TestAllowParents(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shared/part.adoc", "shared text")
	write(t, dir, "a/pic.png", tinyPNG)
	in := write(t, dir, "a/b/doc.adoc", "include::../../shared/part.adoc[]\n\nimage::../pic.png[Pic]\n")
	for _, c := range []struct {
		parents          int
		included, imaged bool
	}{{0, false, false}, {1, false, true}, {2, true, true}} {
		e, out, errb := env(t)
		if err := compile(e, func(cm *Compile) { cm.Output = "-"; cm.Parents = c.parents }, in); err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(out.String(), "shared text"); got != c.included {
			t.Errorf("--allow-parents=%d: included %v, want %v (%q %q)", c.parents, got, c.included, out.String(), errb.String())
		}
		e, _, errb = env(t)
		if err := compile(e, func(cm *Compile) { cm.Format, cm.Parents = "pdf", c.parents }, in); err != nil {
			t.Fatal(err)
		}
		if got := !strings.Contains(errb.String(), "pdf.image"); got != c.imaged {
			t.Errorf("--allow-parents=%d: image read %v, want %v (%s)", c.parents, got, c.imaged, errb.String())
		}
	}
	e, _, _ := env(t)
	if err := compile(e, func(cm *Compile) { cm.Parents = 9 }, in); err == nil || !strings.Contains(err.Error(), "0 to 8") {
		t.Errorf("--allow-parents=9: %v", err)
	}
	if _, _, err := base("/doc.adoc", 1); err == nil {
		t.Error("a directory above / was found")
	}
}

func TestAttributeOrder(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		key, value string
	}{
		{[]string{"brand=One", "BRAND=Two"}, "brand", "Two"},
		{[]string{"brand=One", "!Brand"}, "brand!", ""},
		{[]string{"BRAND!", "brand=Two"}, "brand", "Two"},
	} {
		m, err := attributes(tc.args)
		v, ok := m[tc.key]
		if err != nil || len(m) != 1 || !ok || v != tc.value {
			t.Fatalf("%v: %v, %v", tc.args, m, err)
		}
	}
}

func TestStdoutRejectsExtraFiles(t *testing.T) {
	e, out, _ := env(t)
	file := write(t, t.TempDir(), "example.adoc", "= Example\n:linkcss:\n\nExample\n")
	err := compile(e, func(c *Compile) { c.Format = "html5"; c.Output = "-" }, file)
	if err == nil || !strings.Contains(err.Error(), "additional assets") || out.Len() != 0 {
		t.Fatalf("stdout bytes %d, error %v", out.Len(), err)
	}
}

func TestProtectSource(t *testing.T) {
	e, _, _ := env(t)
	dir := t.TempDir()
	in := write(t, dir, "book.adoc", sample)
	alias := filepath.Join(dir, "alias.txt")
	if err := os.Link(in, alias); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{in, alias} {
		err := compile(e, func(c *Compile) { c.Output = out }, in)
		if err == nil || read(t, in) != sample || read(t, out) != sample {
			t.Fatalf("output %s: %v", out, err)
		}
	}
}

func TestRejectBatchCollisionBeforeWriting(t *testing.T) {
	e, _, _ := env(t)
	dir := t.TempDir()
	a := write(t, dir, "a/intro.adoc", "one")
	b := write(t, dir, "b/intro.adoc", "two")
	out := write(t, dir, "intro.txt", "original")
	err := compile(e, func(c *Compile) { c.Dir = dir }, a, b)
	if err == nil || read(t, out) != "original" {
		t.Fatalf("collision: %v", err)
	}
}

func TestBadOptionBeforeBatch(t *testing.T) {
	e, _, stderr := env(t)
	dir := t.TempDir()
	err := compile(e, func(c *Compile) { c.Options = []string{"broken"} }, filepath.Join(dir, "missing.adoc"), filepath.Join(dir, "other.adoc"))
	if err == nil || !strings.Contains(err.Error(), "name=value") || stderr.Len() != 0 {
		t.Fatalf("err %v, stderr %q", err, stderr)
	}
}
