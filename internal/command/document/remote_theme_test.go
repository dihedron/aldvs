package document

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dihedron/aldvs/pkg/theme"
)

func makePackZip(t *testing.T, manifest string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(theme.ManifestName)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	sum := sha256.Sum256(b)
	return b, hex.EncodeToString(sum[:])
}

func TestCompileWithRemoteThemeAndSafeModes(t *testing.T) {
	parentZip, parentHash := makePackZip(t, "name: corp-base\nversion: 1.0.0\nextends: default\ncolours:\n  brand: \"#112233\"\n")
	childZip, childHash := makePackZip(t, "name: corp\nversion: 1.2.0\nextends: corp-base@1.0.0\ncolours:\n  accent: brand\npdf:\n  text:\n    colour: accent\n")
	orphanZip, orphanHash := makePackZip(t, "name: orphan\nversion: 1.0.0\nextends: local-only@1.0.0\n")

	idx := theme.NewIndex()
	_ = idx.Add(theme.IndexEntry{Name: "corp-base", Version: "1.0.0", URL: "corp-base-1.0.0.zip", SHA256: parentHash}, false)
	_ = idx.Add(theme.IndexEntry{Name: "corp", Version: "1.2.0", Extends: "corp-base@1.0.0", URL: "corp-1.2.0.zip", SHA256: childHash}, false)
	_ = idx.Add(theme.IndexEntry{Name: "orphan", Version: "1.0.0", URL: "orphan-1.0.0.zip", SHA256: orphanHash}, false)
	var idxBuf bytes.Buffer
	if err := idx.Write(&idxBuf); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/themes/themes.json":
			_, _ = w.Write(idxBuf.Bytes())
		case "/themes/corp-base-1.0.0.zip":
			_, _ = w.Write(parentZip)
		case "/themes/corp-1.2.0.zip":
			_, _ = w.Write(childZip)
		case "/themes/orphan-1.0.0.zip":
			_, _ = w.Write(orphanZip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	work := t.TempDir()
	in := write(t, work, "doc.adoc", "= Remote Theme\n\nHello remote world.\n")
	cacheDir := t.TempDir()

	// 1. Compile PDF with exact NAME@VERSION in safe mode.
	e, _, errb := env(t)
	e.HTTPClient = srv.Client()
	e.ThemeCacheDir = cacheDir
	pdfOut := filepath.Join(work, "out1.pdf")
	err := compile(e, func(c *Compile) {
		c.Format = "pdf"
		c.Output = pdfOut
		c.ThemeDir = srv.URL + "/themes"
		c.Theme = "corp@1.2.0"
	}, in)
	if err != nil {
		t.Fatalf("compile with exact remote theme: %v", err)
	}
	if b, err := os.ReadFile(pdfOut); err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("expected valid PDF output, err=%v", err)
	}
	if !strings.Contains(errb.String(), "fetched theme corp@1.2.0") {
		t.Errorf("no fetched line on stderr:\n%s", errb)
	}
	errb.Reset()

	// 2. Compile HTML5 with bare NAME (resolves highest release) in server mode.
	htmlOut := filepath.Join(work, "out2.html")
	err = compile(e, func(c *Compile) {
		c.Format = "html5"
		c.Safe = "server"
		c.Output = htmlOut
		c.ThemeDir = srv.URL + "/themes"
		c.Theme = "corp"
	}, in)
	if err != nil {
		t.Fatalf("compile with bare remote theme in server mode: %v", err)
	}
	if !strings.Contains(read(t, htmlOut), "Hello remote world.") {
		t.Fatalf("unexpected HTML output")
	}
	if !strings.Contains(errb.String(), "(cached)") || strings.Contains(errb.String(), "fetched theme") {
		t.Errorf("the second compile should take the pack from the cache:\n%s", errb)
	}

	// 3. Offline mode succeeds from warm cache even after server closes.
	srv.Close()
	offlineOut := filepath.Join(work, "out3.html")
	err = compile(e, func(c *Compile) {
		c.Format = "html5"
		c.Output = offlineOut
		c.ThemeDir = srv.URL + "/themes"
		c.Theme = "corp@1.2.0"
		c.ThemeOffline = true
	}, in)
	if err != nil {
		t.Fatalf("compile offline from warm cache: %v", err)
	}

	// 4. Secure safe mode refuses remote --theme-dir before any fetch or cache read.
	err = compile(e, func(c *Compile) {
		c.Format = "html5"
		c.Safe = "secure"
		c.ThemeDir = srv.URL + "/themes"
		c.Theme = "corp@1.2.0"
		c.ThemeOffline = true
	}, in)
	if err == nil || !strings.Contains(err.Error(), "secure") {
		t.Fatalf("expected secure safe mode refusal, got %v", err)
	}

	// 5. Missing parent in remote index MUST fail even if a local pack exists in work dir.
	localOnlyZip, _ := makePackZip(t, "name: local-only\nversion: 1.0.0\nextends: default\n")
	if err := os.WriteFile(filepath.Join(work, "local-only-1.0.0.zip"), localOnlyZip, 0o600); err != nil {
		t.Fatal(err)
	}
	err = compile(e, func(c *Compile) {
		c.Format = "html5"
		c.ThemeDir = srv.URL + "/themes"
		c.Theme = "orphan@1.0.0"
		c.ThemeOffline = true
	}, in)
	if err == nil {
		t.Fatal("expected failure when remote theme's parent is missing from themes.json")
	}
}
