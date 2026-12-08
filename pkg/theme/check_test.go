package theme

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	defaultfonts "github.com/dihedron/galley/pkg/theme/builtin/default/fonts"
)

func pngBytes() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 2, 2)))
	return b.Bytes()
}

func fontBytes(t *testing.T) []byte {
	t.Helper()
	b, err := fs.ReadFile(defaultfonts.FS(), "NotoSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func packOf(t *testing.T, path string, files map[string][]byte) *Pack {
	t.Helper()
	m := fstest.MapFS{}
	for n, b := range files {
		m[n] = &fstest.MapFile{Data: b}
	}
	p, err := PackFromFS(m, path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func messages(ps []Problem) string {
	var s []string
	for _, p := range ps {
		s = append(s, p.String())
	}
	return strings.Join(s, "\n")
}

func TestCheck(t *testing.T) {
	good := map[string][]byte{
		"theme.yaml":      []byte("name: t\nversion: 1.0.0\nfonts:\n  f: {regular: a.ttf, bold: b.ttf}\npdf:\n  footer:\n    recto: {center: \"image:logo.png[height=1pt]\"}\n"),
		"fonts/a.ttf":     fontBytes(t),
		"fonts/b.ttf":     fontBytes(t),
		"images/logo.png": pngBytes(),
	}
	c := NewCatalog(packOf(t, "default", map[string][]byte{"theme.yaml": []byte("name: default\n")}))
	if got := messages(c.Check(packOf(t, "t-1.0.0.zip", good))); got != "warning: font f has no italic file: the regular file is used\nwarning: font f has no bold-italic file: the regular file is used" {
		t.Errorf("a good pack: %s", got)
	}
	clone := func(mut func(map[string][]byte)) map[string][]byte {
		m := map[string][]byte{}
		for k, v := range good {
			m[k] = v
		}
		mut(m)
		return m
	}
	for name, tc := range map[string]struct {
		path  string
		files map[string][]byte
		want  string
	}{
		"file name":      {"other-1.0.0.zip", good, "the manifest says t-1.0.0.zip"},
		"missing font":   {"t-1.0.0.zip", clone(func(m map[string][]byte) { delete(m, "fonts/b.ttf") }), "fonts/b.ttf is not in the pack"},
		"bad font":       {"t-1.0.0.zip", clone(func(m map[string][]byte) { m["fonts/b.ttf"] = []byte("no") }), "fonts/b.ttf is not a font"},
		"bad picture":    {"t-1.0.0.zip", clone(func(m map[string][]byte) { m["images/x.png"] = []byte("no") }), "images/x.png is not a picture"},
		"missing image":  {"t-1.0.0.zip", clone(func(m map[string][]byte) { delete(m, "images/logo.png") }), "picture logo.png, which is not in images/"},
		"stray":          {"t-1.0.0.zip", clone(func(m map[string][]byte) { m["README"] = nil }), "README is not part of a pack"},
		"unknown parent": {"t-1.0.0.zip", clone(func(m map[string][]byte) { m["theme.yaml"] = []byte("name: t\nversion: 1.0.0\nextends: ghost\n") }), "ghost"},
		"no regular": {"t-1.0.0.zip", clone(func(m map[string][]byte) {
			m["theme.yaml"] = []byte("name: t\nversion: 1.0.0\nfonts:\n  f: {bold: b.ttf}\n")
		}), ""},
	} {
		t.Run(name, func(t *testing.T) {
			p, err := PackFromFS(toFS(tc.files), tc.path)
			if err != nil {
				if tc.want == "" {
					return // the manifest itself is refused
				}
				t.Fatal(err)
			}
			if got := messages(c.Check(p)); !strings.Contains(got, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, got)
			}
		})
	}
}

func TestCheckFindsACycle(t *testing.T) {
	a := packOf(t, "a-1.0.0.zip", map[string][]byte{"theme.yaml": []byte("name: a\nversion: 1.0.0\nextends: b@1.0.0\n")})
	b := packOf(t, "b-1.0.0.zip", map[string][]byte{"theme.yaml": []byte("name: b\nversion: 1.0.0\nextends: a@1.0.0\n")})
	c := NewCatalog(packOf(t, "default", map[string][]byte{"theme.yaml": []byte("name: default\n")}))
	c.Use(b)
	if got := messages(c.Check(a)); !strings.Contains(got, "theme cycle") {
		t.Errorf("no cycle in:\n%s", got)
	}
}

func TestImageRefsAndSVG(t *testing.T) {
	m, err := ParseManifest([]byte("name: t\npdf:\n  header:\n    rule: {image: bar.svg}\n    recto: {left: \"image:a.png[x=1] and image:b.png[]\", right: \"image:http://x/y.png[]\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(imageRefs(m.PDF), ","); got != "a.png,b.png,bar.svg" {
		t.Errorf("refs = %s", got)
	}
	if decode("x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`)) != nil || decode("x.svg", []byte("no")) == nil {
		t.Error("svg decoding")
	}
}

func toFS(files map[string][]byte) fstest.MapFS {
	m := fstest.MapFS{}
	for n, b := range files {
		m[n] = &fstest.MapFile{Data: b}
	}
	return m
}
