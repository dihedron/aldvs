package epub

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/asciidoc/parser"
	"github.com/dihedron/aldvs/pkg/asciidoc/resolve"
	"github.com/dihedron/aldvs/pkg/render"
)

// convert renders a source text and returns the zip, the files of it by name and the diagnostics.
func convert(t *testing.T, src string, opts map[string]string, assets string) (*zip.Reader, map[string]string, []render.Diagnostic) {
	t.Helper()
	doc, _ := parser.Parse(context.Background(), "t.adoc", []byte(src), parser.Options{})
	resolve.Document(doc)
	dest := t.TempDir()
	h, err := render.NewDirHost(dest, assets)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: doc, Options: opts}, h); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "document.epub"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}
	return zr, files, h.Diagnostics()
}

const book = "= The Book\nAnn Author\n:doctype: book\n:lang: it\n:toclevels: 2\n\n== One\n\nText with a footnote.footnote:[The note.] See <<two>>.\n\n=== Sub\n\nsub text\n\n[[two]]\n== Two\n\nmore text &amp; stem:[a+b]\n\nNOTE: careful\n"

// The package is what EPUB asks for, and every link in it leads somewhere.
func TestPackageIsConsistent(t *testing.T) {
	zr, files, diags := convert(t, book, nil, "")
	for _, d := range diags {
		if d.Severity == render.SeverityError {
			t.Errorf("%v", d)
		}
	}
	first := zr.File[0]
	if first.Name != "mimetype" || first.Method != zip.Store || files["mimetype"] != "application/epub+zip" {
		t.Errorf("the first entry is %q, method %d", first.Name, first.Method)
	}
	for n, c := range files {
		if strings.HasSuffix(n, ".xhtml") || strings.HasSuffix(n, ".opf") || strings.HasSuffix(n, ".ncx") || strings.HasSuffix(n, ".xml") {
			d := xml.NewDecoder(strings.NewReader(c))
			for {
				if _, e := d.Token(); e != nil {
					if e != io.EOF {
						t.Errorf("%s is not well formed: %v", n, e)
					}
					break
				}
			}
		}
	}
	// the manifest and the zip hold the same files
	opf := files["OEBPS/content.opf"]
	hrefs := regexp.MustCompile(`<item [^>]*href="([^"]+)"`).FindAllStringSubmatch(opf, -1)
	if len(hrefs) < 5 {
		t.Fatalf("manifest: %s", opf)
	}
	inManifest := map[string]bool{}
	for _, m := range hrefs {
		inManifest[m[1]] = true
		if _, ok := files["OEBPS/"+m[1]]; !ok {
			t.Errorf("the manifest names %s, which is not in the package", m[1])
		}
	}
	for n := range files {
		if rest, ok := strings.CutPrefix(n, "OEBPS/"); ok && rest != "content.opf" && !inManifest[rest] {
			t.Errorf("%s is in the package but not in the manifest", n)
		}
	}
	// every link between pages names a file and an id that exist
	ids := map[string]map[string]bool{}
	for n, c := range files {
		if strings.HasSuffix(n, ".xhtml") {
			ids[path.Base(n)] = map[string]bool{}
			for _, m := range regexp.MustCompile(`\sid="([^"]+)"`).FindAllStringSubmatch(c, -1) {
				if ids[path.Base(n)][m[1]] {
					t.Errorf("%s: the id %s is twice in the page", n, m[1])
				}
				ids[path.Base(n)][m[1]] = true
			}
		}
	}
	for n, c := range files {
		if !strings.HasSuffix(n, ".xhtml") {
			continue
		}
		for _, m := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(c, -1) {
			f, id, _ := strings.Cut(m[1], "#")
			if f == "" {
				f = path.Base(n)
			}
			if strings.Contains(f, "://") || f == "style.css" {
				continue
			}
			if ids[f] == nil {
				t.Errorf("%s links to the file %s, which is not there", n, f)
			} else if id != "" && !ids[f][id] {
				t.Errorf("%s links to %s#%s, which is not there", n, f, id)
			}
		}
	}
	for _, want := range []string{`<dc:language>it</dc:language>`, `<dc:creator>Ann Author</dc:creator>`, `properties="nav"`, `properties="mathml"`} {
		if !strings.Contains(opf, want) {
			t.Errorf("content.opf lacks %s", want)
		}
	}
	if !strings.Contains(files["OEBPS/notes.xhtml"], `epub:type="footnote"`) || !strings.Contains(files["OEBPS/chapter-01.xhtml"], `epub:type="noteref" href="notes.xhtml#_footnotedef_1"`) {
		t.Error("the footnote is not linked to the notes page")
	}
	if !strings.Contains(files["OEBPS/chapter-01.xhtml"], `href="chapter-02.xhtml#two"`) {
		t.Error("the cross reference to the second chapter does not name its file")
	}
	nav := files["OEBPS/nav.xhtml"]
	if !strings.Contains(nav, `href="chapter-01.xhtml#_one"`) || !strings.Contains(nav, "Sub") {
		t.Errorf("nav.xhtml: %s", nav)
	}
}

func TestSameBytesTwice(t *testing.T) {
	_, a, _ := convert(t, book, nil, "")
	_, b, _ := convert(t, book, nil, "")
	for n := range a {
		if a[n] != b[n] {
			t.Errorf("%s differs between two runs", n)
		}
	}
}

func TestSplit(t *testing.T) {
	_, one, _ := convert(t, book, map[string]string{"split": "0"}, "")
	if _, ok := one["OEBPS/chapter-02.xhtml"]; ok {
		t.Error("split=0 wrote more than one chapter")
	}
	_, files, _ := convert(t, book, nil, "")
	if !strings.Contains(files["OEBPS/chapter-01.xhtml"], "<title>One</title>") || !strings.Contains(files["OEBPS/chapter-02.xhtml"], "<title>Two</title>") {
		t.Error("expected first heading as title of each chapter")
	}
	if _, ok := files["OEBPS/chapter-02.xhtml"]; !ok {
		t.Error("split=1 wrote one chapter")
	}
}

func TestRightToLeftAndCover(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n")
	if err := os.WriteFile(filepath.Join(dir, "c.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	_, files, _ := convert(t, "= T\n:lang: ar\n:front-cover-image: image:c.png[]\n\n== S\n\nx\n", nil, dir)
	opf := files["OEBPS/content.opf"]
	if !strings.Contains(opf, `page-progression-direction="rtl"`) || !strings.Contains(opf, `properties="cover-image"`) || files["OEBPS/c.png"] == "" || !strings.Contains(files["OEBPS/cover.xhtml"], `<img src="c.png"`) {
		t.Errorf("rtl or cover missing:\n%s", opf)
	}
}

func TestBadPassthroughIsAnError(t *testing.T) {
	doc, _ := parser.Parse(context.Background(), "t.adoc", []byte("== S\n\n++++\n<p>open\n++++\n"), parser.Options{})
	resolve.Document(doc)
	h, _ := render.NewDirHost(t.TempDir(), "")
	defer func() { _ = h.Close() }()
	if err := render.Run(context.Background(), New(), render.Request{Document: doc}, h); err == nil || !strings.Contains(err.Error(), "not well formed") {
		t.Errorf("err = %v", err)
	}
}

func TestAUD01EscapedRolesStayValidXHTML(t *testing.T) {
	_, files, _ := convert(t, "= T\n\n[role='x\"><script>alert(1)</script>']\n== S\n\nSee image:a.png[alt,role='y><img src=x>'].\n", nil, "")
	for name, content := range files {
		if !strings.HasSuffix(name, ".xhtml") {
			continue
		}
		if strings.Contains(content, "<script>") || strings.Contains(content, "<img src=x>") {
			t.Fatalf("%s has unescaped markup:\n%s", name, content)
		}
	}
}

// ALDVS_EPUBCHECK=path/to/epubcheck.jar runs the W3C checker over a book.
func TestEPUBCheck(t *testing.T) {
	jar := os.Getenv("ALDVS_EPUBCHECK")
	if jar == "" {
		t.Skip("ALDVS_EPUBCHECK is not set")
	}
	dir := t.TempDir()
	h, _ := render.NewDirHost(dir, "")
	doc, _ := parser.Parse(context.Background(), "t.adoc", []byte(book), parser.Options{})
	resolve.Document(doc)
	if err := render.Run(context.Background(), New(), render.Request{Document: doc, Options: map[string]string{"output": "b.epub"}}, h); err != nil {
		t.Fatal(err)
	}
	_ = h.Close()
	if out, err := exec.Command("java", "-jar", jar, filepath.Join(dir, "b.epub")).CombinedOutput(); err != nil {
		t.Errorf("epubcheck: %v\n%s", err, out)
	}
}

// A chapter with a code holds SVG, and says so in the manifest.
func TestCodesAreInlineSVG(t *testing.T) {
	_, files, diags := convert(t, "= B\n:doctype: book\n\n== One\n\nScan qrcode:https://example.org[] now. stem:[x]\n\n== Two\n\ntext\n", nil, "")
	for _, d := range diags {
		t.Errorf("diagnostic: %v", d)
	}
	if !strings.Contains(files["OEBPS/chapter-01.xhtml"], `<svg role="img" aria-label="https://example.org"`) {
		t.Errorf("no code in %s", files["OEBPS/chapter-01.xhtml"])
	}
	opf := files["OEBPS/content.opf"]
	if !strings.Contains(opf, `href="chapter-01.xhtml" media-type="application/xhtml+xml" properties="mathml svg"`) || strings.Contains(opf, `href="chapter-02.xhtml" media-type="application/xhtml+xml" properties`) {
		t.Errorf("manifest:\n%s", opf)
	}
}

// TestPikchrIsWellFormedXHTML: a diagram is inline SVG, and the chapter
// stays XML (T-PK-03).
func TestPikchrIsWellFormedXHTML(t *testing.T) {
	_, files, diags := convert(t, "= B\n:doctype: book\n\n== One\n\n.Flow\n[pikchr,width=50%]\n----\nbox \"a & b\"; arrow; oval \"c\"\n----\n\n[pikchr]\n----\nbox \"&bogus;\"\n----\n", nil, "")
	if len(diags) != 1 || diags[0].Code != "pikchr.markup" {
		t.Errorf("diagnostics %v", diags)
	}
	ch := files["OEBPS/chapter-01.xhtml"]
	if !strings.Contains(ch, `<svg role="img" aria-label="Flow"`) {
		t.Errorf("no diagram in %s", ch)
	}
	dec := xml.NewDecoder(strings.NewReader(ch))
	for {
		_, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("the chapter is not XML: %v\n%s", err, ch)
		}
	}
	if !strings.Contains(files["OEBPS/content.opf"], `href="chapter-01.xhtml" media-type="application/xhtml+xml" properties="svg"`) {
		t.Errorf("manifest:\n%s", files["OEBPS/content.opf"])
	}
}
