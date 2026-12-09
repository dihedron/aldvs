package theme

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

func dotx(t *testing.T, parts ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, p := range parts {
		w, _ := zw.Create(p)
		_, _ = w.Write([]byte("<x/>"))
	}
	_ = zw.Close()
	return b.Bytes()
}

func TestStyleFileKeys(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"pdf: ../x.yaml", "not a file of the pack"},
		{"pdf: fonts/x.yaml", "not a file of the pack"},
		{"pdf: x.css", "not a style for pdf"},
		{"html: x.yaml", "not a style for html"},
		{"html: {a: b}", "write the name of a file"},
		{"docx: x.txt", "not a style for docx"},
	} {
		_, err := ParseManifest([]byte("name: a\n" + c.in + "\n"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.in, err, c.want)
		}
	}
	m, err := ParseManifest([]byte("name: a\npdf: pdf.yaml\ndocx: style.dotx\nhtml: style.css\n"))
	if err != nil || m.Files["pdf"] != "pdf.yaml" || m.Files["docx"] != "style.dotx" || m.Files["html"] != "style.css" {
		t.Fatalf("%v %v", m, err)
	}
}

func TestStyleFilesLoad(t *testing.T) {
	p := packOf(t, "a", map[string][]byte{
		"theme.yaml": []byte("name: a\nversion: 1.0.0\npdf: pdf.yaml\nhtml: s.css\ndocx: s.dotx\n"),
		"pdf.yaml":   []byte("base:\n  size: 11\n"),
		"s.css":      []byte("p { color: red }\n"),
		"s.dotx":     dotx(t, "[Content_Types].xml", "word/styles.xml"),
	})
	if p.Manifest.PDF == nil {
		t.Fatal("pdf.yaml was not read into the pdf section")
	}
	child := packOf(t, "b", map[string][]byte{
		"theme.yaml": []byte("name: b\nextends: a\nhtml: t.css\n"),
		"t.css":      []byte("p { color: blue }\n"),
	})
	c := NewCatalog(root(t), p, child)
	res, err := c.Resolve(Ref{Name: "b"})
	if err != nil {
		t.Fatal(err)
	}
	css := string(res.CSS)
	if strings.Index(css, "red") > strings.Index(css, "blue") || !strings.Contains(css, "/* a@1.0.0 */") {
		t.Errorf("the parent's css must come first:\n%s", css)
	}
	if len(res.Template) == 0 {
		t.Error("the template of the parent is lost")
	}
	if res.PDF == nil || len(res.PDF.Content) == 0 {
		t.Error("the pdf section from the file is not in the resolved theme")
	}
	var out bytes.Buffer
	if err := res.Show(&out, false); err != nil || !strings.Contains(out.String(), "html: t.css") || !strings.Contains(out.String(), "docx: s.dotx") {
		t.Errorf("show: %v\n%s", err, out.String())
	}
}

func TestStyleFileMissingAndBad(t *testing.T) {
	for name, files := range map[string]map[string][]byte{
		"missing":   {"theme.yaml": []byte("name: a\nhtml: s.css\n")},
		"bad yaml":  {"theme.yaml": []byte("name: a\npdf: p.yaml\n"), "p.yaml": []byte("a: [\n")},
		"not a map": {"theme.yaml": []byte("name: a\npdf: p.yaml\n"), "p.yaml": []byte("- a\n")},
	} {
		fs := packFS(files)
		if _, err := PackFromFS(fs, "a"); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestCheckStyleFiles(t *testing.T) {
	check := func(css string, tpl []byte) []Problem {
		files := map[string][]byte{"theme.yaml": []byte("name: a\nhtml: s.css\ndocx: s.dotx\n"), "s.css": []byte(css), "s.dotx": tpl, "stray.txt": nil}
		return NewCatalog(root(t)).Check(packOf(t, "a", files))
	}
	good := dotx(t, "[Content_Types].xml", "word/styles.xml")
	if ps := check("a { b: c } /* x */ d::after { content: '}' }", good); len(ps) != 1 || !strings.Contains(ps[0].Message, "stray.txt") {
		t.Errorf("only the stray file should be flagged: %v", ps)
	}
	for css, want := range map[string]string{
		"a { b: c":       "not closed",
		"}":              "closes nothing",
		"/* x":           "comment",
		"a{}</STYLE><b>": "</style",
		"a\n\n}":         "line 3",
	} {
		found := false
		for _, p := range check(css, good) {
			found = found || p.Error && strings.Contains(p.Message, want)
		}
		if !found {
			t.Errorf("%q: no error mentioning %q", css, want)
		}
	}
	for _, tpl := range [][]byte{[]byte("nope"), dotx(t, "[Content_Types].xml")} {
		found := false
		for _, p := range check("a{}", tpl) {
			found = found || p.Error && strings.Contains(p.Message, "s.dotx")
		}
		if !found {
			t.Errorf("template %q was accepted", tpl)
		}
	}
}

func TestStyleFilesInZip(t *testing.T) {
	p := packOf(t, "a", map[string][]byte{"theme.yaml": []byte("name: a\nhtml: s.css\n"), "s.css": []byte("a{}"), "x.txt": []byte("x")})
	var b bytes.Buffer
	if err := p.WriteZip(&b); err != nil {
		t.Fatal(err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, ","); got != "s.css,theme.yaml" {
		t.Errorf("zip holds %s", got)
	}
}

func packFS(files map[string][]byte) fstest.MapFS {
	m := fstest.MapFS{}
	for n, b := range files {
		m[n] = &fstest.MapFile{Data: b}
	}
	return m
}

func root(t *testing.T) *Pack {
	return packOf(t, "default", map[string][]byte{"theme.yaml": []byte("name: default\n")})
}

func TestLookSinceTheDefault(t *testing.T) {
	cat := NewCatalog(root(t))
	mine, err := PackFromFS(packFS(map[string][]byte{"theme.yaml": []byte("name: mine\nversion: 1.0.0\nextends: default\ncolours: { default-link-colour: \"#112233\" }\npdf: { block: { heading: { colour: \"#445566\" } }, text: { size: 12pt } }\n")}), "mine-1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	cat.Use(mine)
	res, err := cat.Resolve(Ref{Name: "mine"})
	if err != nil {
		t.Fatal(err)
	}
	base, err := cat.Resolve(Ref{Name: "default"})
	if err != nil {
		t.Fatal(err)
	}
	got := res.Look().Since(base.Look())
	want := Look{"colour.link": "#112233", "colour.heading": "#445566", "font.size": "12pt"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("Since gave more than what changed: %v", got)
	}
}
